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
	TestMode       bool
	DailySendLimit int
	Status         string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// SMSConfigService defines business operations on the tenant SMS delivery
// configuration.
type SMSConfigService interface {
	sms.ConfigSource
	Get(ctx context.Context, tenantID int64) (*SMSConfigServiceDataResult, error)
	GetStatus(ctx context.Context, tenantID int64) (*ConfigStatusResult, error)
	Update(ctx context.Context, tenantID int64, provider, accountSID, authToken, fromNumber, senderID string, dailySendLimit *int, testMode *bool) (*SMSConfigServiceDataResult, error)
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
		"sender_id": sc.SenderID, "test_mode": sc.TestMode, "daily_send_limit": sc.DailySendLimit,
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
// a record exists, is active, has a provider, a sender (from number or sender
// id), and credentials.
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

	configured := config.Status == shared.StatusActive &&
		config.Provider != "" &&
		(config.FromNumber != "" || config.SenderID != "") &&
		config.AuthTokenEncrypted != ""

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
func (s *smsConfigService) Update(ctx context.Context, tenantID int64, provider, accountSID, authToken, fromNumber, senderID string, dailySendLimit *int, testMode *bool) (*SMSConfigServiceDataResult, error) {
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
	// that cannot send (PLT-047). "log" (development) needs no secret.
	previousProvider := config.Provider
	if authToken == "" && previousProvider != "" && previousProvider != provider && provider != "log" && config.AuthTokenEncrypted != "" {
		return nil, apperror.NewValidation("auth_token is required when the provider changes: the stored token belongs to " + previousProvider)
	}
	config.Provider = provider
	config.AccountSID = accountSID
	config.FromNumber = fromNumber
	config.SenderID = senderID
	if dailySendLimit != nil {
		config.DailySendLimit = *dailySendLimit
	}

	if authToken != "" {
		enc, encErr := crypto.EncryptAtRest(authToken, crypto.AtRestContext(crypto.PurposeSMSAuthToken, config.TenantID))
		if encErr != nil {
			span.RecordError(encErr)
			span.SetStatus(codes.Error, "encrypt sms auth token failed")
			return nil, apperror.NewInternal("credential encryption failed", encErr)
		}
		config.AuthTokenEncrypted = enc
	} else if previousProvider != "" && previousProvider != provider {
		// Switched to a provider that takes no secret ("log"): drop the old one.
		config.AuthTokenEncrypted = ""
	}
	if testMode != nil {
		config.TestMode = *testMode
	}

	updated, err := s.save(ctx, config, before, authToken != "")
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "update sms config failed")
		return nil, apperror.NewInternal("sms config save failed", err)
	}

	span.SetStatus(codes.Ok, "")
	return toSMSConfigServiceDataResult(updated), nil
}
