package notifier

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/sms"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

// defaultDailySendLimit applies until the tenant sets its own; 0 is no limit.
const defaultDailySendLimit = 1000

// SMSConfigServiceDataResult is the service-layer representation of an
// sms_config record.
type SMSConfigServiceDataResult struct {
	SMSConfigUUID  uuid.UUID
	Provider       string
	AccountSID     string
	FromNumber     string
	SenderID       string
	Region         string
	TestMode       bool
	DailySendLimit int
	Status         string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// SMSConfigInput is one save of the SMS settings. An empty AuthToken keeps the
// stored one; a nil DailySendLimit or TestMode keeps the stored value.
type SMSConfigInput struct {
	Provider, AccountSID, AuthToken, FromNumber, SenderID, Region string

	DailySendLimit *int
	TestMode       *bool
}

// SMSConfigService defines business operations on the tenant SMS delivery
// configuration.
type SMSConfigService interface {
	sms.ConfigSource
	Get(ctx context.Context, tenantID int64) (*SMSConfigServiceDataResult, error)
	GetStatus(ctx context.Context, tenantID int64) (*ConfigStatusResult, error)
	Update(ctx context.Context, tenantID int64, in SMSConfigInput) (*SMSConfigServiceDataResult, error)
}

type smsConfigService struct {
	smsConfigRepo SMSConfigRepository
	tenants       SystemTenantReader
	audit         *auditlog.Recorder
}

// NewSMSConfigService creates a new SMSConfigService. tenants names the system
// tenant whose config backs tenants without their own (nil: no fallback). The audit recorder is
// required: a delivery-credential change must leave an audit row.
func NewSMSConfigService(smsConfigRepo SMSConfigRepository, tenants SystemTenantReader, audit *auditlog.Recorder) (SMSConfigService, error) {
	if audit == nil {
		return nil, errors.New("notifier: sms config service needs an audit recorder")
	}
	return &smsConfigService{smsConfigRepo: smsConfigRepo, tenants: tenants, audit: audit}, nil
}

// smsConfigSnapshot is the audited view of an SMS config: every stored field
// except the encrypted auth token.
func smsConfigSnapshot(sc *SMSConfig) map[string]any {
	if sc == nil {
		return nil
	}
	return map[string]any{
		"provider": sc.Provider, "account_sid": sc.AccountSID, "from_number": sc.FromNumber,
		"sender_id": sc.SenderID, "region": sc.Region, "test_mode": sc.TestMode, "daily_send_limit": sc.DailySendLimit,
		"status": sc.Status,
	}
}

func toSMSConfigServiceDataResult(sc *SMSConfig) *SMSConfigServiceDataResult {
	return &SMSConfigServiceDataResult{
		SMSConfigUUID:  sc.SMSConfigUUID,
		Provider:       sc.Provider,
		AccountSID:     sc.AccountSID,
		FromNumber:     sc.FromNumber,
		SenderID:       sc.SenderID,
		Region:         sc.Region,
		TestMode:       sc.TestMode,
		DailySendLimit: sc.DailySendLimit,
		Status:         sc.Status,
		CreatedAt:      sc.CreatedAt,
		UpdatedAt:      sc.UpdatedAt,
	}
}

// Get retrieves the SMS config for a tenant, returning not-found if none
// exists.
func (s *smsConfigService) Get(ctx context.Context, tenantID int64) (*SMSConfigServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "smsConfig.get")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", tenantID))

	config, err := s.smsConfigRepo.FindByTenantID(ctx, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "get sms config failed")
		return nil, apperror.NewInternal("sms config lookup failed", err)
	}
	if config == nil {
		span.SetStatus(codes.Ok, "")
		return &SMSConfigServiceDataResult{
			DailySendLimit: defaultDailySendLimit,
			Status:         shared.StatusActive,
		}, nil
	}
	span.SetStatus(codes.Ok, "")
	return toSMSConfigServiceDataResult(config), nil
}

// GetStatus reports whether SMS delivery is configured well enough to send:
// a record exists, is active, and has a provider, a sender (from number or
// sender id) and credentials, or for SNS a region: it needs no sender, and its
// credentials can be the server's own.
func (s *smsConfigService) GetStatus(ctx context.Context, tenantID int64) (*ConfigStatusResult, error) {
	ctx, span := tracer.Start(ctx, "smsConfig.getStatus")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", tenantID))

	config, err := s.smsConfigRepo.FindByTenantID(ctx, tenantID)
	if err != nil {
		span.RecordError(err)
		return nil, apperror.NewInternal("sms config lookup failed", err)
	}
	if config == nil {
		return &ConfigStatusResult{Configured: false}, nil
	}

	sender := config.FromNumber != "" || config.SenderID != ""
	configured := config.Status == shared.StatusActive &&
		config.Provider != "" &&
		(sender && config.AuthTokenEncrypted != "" || config.Provider == providerSNS && config.Region != "")

	return &ConfigStatusResult{
		Configured: configured,
		Provider:   config.Provider,
		Status:     config.Status,
	}, nil
}

// save writes the config and its audit row in one transaction.
func (s *smsConfigService) save(ctx context.Context, config *SMSConfig, before map[string]any, tokenChanged bool) (*SMSConfig, error) {
	var updated *SMSConfig
	err := s.audit.InTx(ctx, func(ctx context.Context) error {
		var err error
		if updated, err = s.smsConfigRepo.CreateOrUpdate(ctx, config); err != nil {
			return err
		}
		after := smsConfigSnapshot(updated)
		after["auth_token_changed"] = tokenChanged
		s.audit.Record(ctx, auditlog.Event{
			TenantID: config.TenantID, Action: "sms_config.update", ResourceType: "sms_config",
			ResourceID: updated.SMSConfigUUID.String(), ResourceUUID: &updated.SMSConfigUUID,
			Change: auditlog.Change{Before: before, After: after},
		})
		return nil
	})
	return updated, err
}

// Update upserts the SMS config for a tenant. The auth token is only written
// when a non-empty value is provided (preserves existing on blank).
func (s *smsConfigService) Update(ctx context.Context, tenantID int64, in SMSConfigInput) (*SMSConfigServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "smsConfig.update")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", tenantID))

	config, err := s.smsConfigRepo.FindByTenantID(ctx, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "find sms config for update failed")
		return nil, apperror.NewInternal("sms config lookup failed", err)
	}

	before := smsConfigSnapshot(config)
	if config == nil {
		config = &SMSConfig{TenantID: tenantID, Status: shared.StatusActive, DailySendLimit: defaultDailySendLimit}
	}

	// A stored token belongs to the provider it was saved for. A switch to another
	// provider has to bring that provider's own secret: carrying the old one over
	// pairs a Twilio secret with Vonage, and clearing it silently leaves a config
	// that cannot send (PLT-047).
	previousProvider := config.Provider
	if in.AuthToken == "" && previousProvider != "" && previousProvider != in.Provider && needsSMSSecret(in) && config.AuthTokenEncrypted != "" {
		return nil, apperror.NewValidation("auth_token is required when the provider changes: the stored token belongs to " + previousProvider)
	}
	if missing := missingSMSSecret(in, config.AuthTokenEncrypted != ""); missing != "" {
		return nil, apperror.NewValidation(missing)
	}
	config.Provider = in.Provider
	config.AccountSID = in.AccountSID
	config.FromNumber = in.FromNumber
	config.SenderID = in.SenderID
	config.Region = in.Region
	if in.DailySendLimit != nil {
		config.DailySendLimit = *in.DailySendLimit
	}

	if in.AuthToken != "" {
		enc, encErr := crypto.EncryptAtRest(in.AuthToken, crypto.AtRestContext(crypto.PurposeSMSAuthToken, config.TenantID))
		if encErr != nil {
			span.RecordError(encErr)
			span.SetStatus(codes.Error, "encrypt sms auth token failed")
			return nil, apperror.NewInternal("credential encryption failed", encErr)
		}
		config.AuthTokenEncrypted = enc
	} else if !needsSMSSecret(in) {
		// The old secret belongs to nothing any more.
		config.AuthTokenEncrypted = ""
	}
	if in.TestMode != nil {
		config.TestMode = *in.TestMode
	}

	updated, err := s.save(ctx, config, before, in.AuthToken != "")
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "update sms config failed")
		return nil, apperror.NewInternal("sms config save failed", err)
	}

	span.SetStatus(codes.Ok, "")
	return toSMSConfigServiceDataResult(updated), nil
}

// needsSMSSecret reports whether in cannot send without a secret. "log" writes to
// the log, and SNS without an access key uses the server's own AWS credentials,
// such as an instance role.
func needsSMSSecret(in SMSConfigInput) bool {
	return in.Provider != "log" && (in.Provider != providerSNS || in.AccountSID != "")
}

// missingSMSSecret says what is missing when in would leave a configuration
// that cannot authenticate (PLT-065).
func missingSMSSecret(in SMSConfigInput, stored bool) string {
	switch {
	case in.Provider == providerSNS && in.AccountSID == "" && in.AuthToken != "":
		return "account_sid is required with a secret access key"
	case needsSMSSecret(in) && in.AuthToken == "" && !stored:
		return "auth_token is required"
	}
	return ""
}
