package notifier

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

// EmailConfigServiceDataResult is the service-layer representation of an
// email_config record.
type EmailConfigServiceDataResult struct {
	EmailConfigUUID uuid.UUID
	Provider        string
	Host            string
	Port            int
	Username        string
	PasswordSet     bool // whether one is stored; the value never leaves
	FromAddress     string
	FromName        string
	ReplyTo         string
	Encryption      string
	LogoURL         string
	TestMode        bool
	Status          string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// EmailConfigService defines business operations on the tenant email delivery
// configuration.
type EmailConfigService interface {
	email.ConfigSource
	Get(ctx context.Context, tenantID int64) (*EmailConfigServiceDataResult, error)
	GetStatus(ctx context.Context, tenantID int64) (*ConfigStatusResult, error)
	Update(ctx context.Context, tenantID int64, provider, host string, port int, username, password, fromAddress, fromName, replyTo, encryption, logoURL string, testMode *bool) (*EmailConfigServiceDataResult, error)
}

// ConfigStatusResult is the service-layer "is this channel configured" result.
type ConfigStatusResult struct {
	Configured bool
	Provider   string
	Status     string
}

type emailConfigService struct {
	emailConfigRepo EmailConfigRepository
	tenants         SystemTenantReader
	audit           *auditlog.Recorder
}

// NewEmailConfigService creates a new EmailConfigService. tenants names the system
// tenant whose config backs tenants without their own (nil: no fallback). The audit recorder
// is required: a delivery-credential change must leave an audit row.
func NewEmailConfigService(emailConfigRepo EmailConfigRepository, tenants SystemTenantReader, audit *auditlog.Recorder) (EmailConfigService, error) {
	if audit == nil {
		return nil, errors.New("notifier: email config service needs an audit recorder")
	}
	return &emailConfigService{emailConfigRepo: emailConfigRepo, tenants: tenants, audit: audit}, nil
}

// emailConfigSnapshot is the audited view of an email config: every stored
// field except the encrypted password.
func emailConfigSnapshot(ec *EmailConfig) map[string]any {
	if ec == nil {
		return nil
	}
	r := toEmailConfigServiceDataResult(ec)
	return map[string]any{
		"provider": r.Provider, "host": r.Host, "port": r.Port, "username": r.Username,
		"from_address": r.FromAddress, "from_name": r.FromName, "reply_to": r.ReplyTo,
		"encryption": r.Encryption, "logo_url": r.LogoURL, "test_mode": r.TestMode, "status": r.Status,
	}
}

func toEmailConfigServiceDataResult(ec *EmailConfig) *EmailConfigServiceDataResult {
	encryption := ""
	if ec.Encryption != nil {
		encryption = *ec.Encryption
	}
	return &EmailConfigServiceDataResult{
		EmailConfigUUID: ec.EmailConfigUUID,
		Provider:        ec.Provider,
		Host:            ec.Host,
		Port:            ec.Port,
		Username:        ec.Username,
		PasswordSet:     ec.PasswordEncrypted != "",
		FromAddress:     ec.FromAddress,
		FromName:        ec.FromName,
		ReplyTo:         ec.ReplyTo,
		Encryption:      encryption,
		LogoURL:         ec.LogoURL,
		TestMode:        ec.TestMode,
		Status:          ec.Status,
		CreatedAt:       ec.CreatedAt,
		UpdatedAt:       ec.UpdatedAt,
	}
}

// Get retrieves the email config for a tenant, returning not-found if none
// exists.
func (s *emailConfigService) Get(ctx context.Context, tenantID int64) (*EmailConfigServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "emailConfig.get")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", tenantID))

	config, err := s.emailConfigRepo.FindByTenantID(ctx, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "get email config failed")
		return nil, apperror.NewInternal("email config lookup failed", err)
	}
	if config == nil {
		span.SetStatus(codes.Ok, "")
		return &EmailConfigServiceDataResult{
			Provider: "smtp",
			Status:   shared.StatusActive,
		}, nil
	}
	span.SetStatus(codes.Ok, "")
	return toEmailConfigServiceDataResult(config), nil
}

// GetStatus reports whether email delivery is configured well enough to send:
// a record exists, is active, has a sender address, and has the SMTP host.
func (s *emailConfigService) GetStatus(ctx context.Context, tenantID int64) (*ConfigStatusResult, error) {
	ctx, span := tracer.Start(ctx, "emailConfig.getStatus")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", tenantID))

	config, err := s.emailConfigRepo.FindByTenantID(ctx, tenantID)
	if err != nil {
		span.RecordError(err)
		return nil, apperror.NewInternal("email config lookup failed", err)
	}
	if config == nil {
		return &ConfigStatusResult{Configured: false}, nil
	}

	configured := config.Status == shared.StatusActive &&
		config.Provider != "" &&
		config.FromAddress != "" &&
		config.Host != ""

	return &ConfigStatusResult{
		Configured: configured,
		Provider:   config.Provider,
		Status:     config.Status,
	}, nil
}

// Update upserts the email config for a tenant. The password field is only
// written when a non-empty value is provided (preserves existing on blank).
func (s *emailConfigService) Update(ctx context.Context, tenantID int64, provider, host string, port int, username, password, fromAddress, fromName, replyTo, encryption, logoURL string, testMode *bool) (*EmailConfigServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "emailConfig.update")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", tenantID))

	config, err := s.emailConfigRepo.FindByTenantID(ctx, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "find email config for update failed")
		return nil, apperror.NewInternal("email config lookup failed", err)
	}

	before := emailConfigSnapshot(config)
	if config == nil {
		config = &EmailConfig{TenantID: tenantID, Status: shared.StatusActive}
	}

	previousProvider := config.Provider
	config.Provider = provider
	config.Host = host
	config.Port = port
	config.Username = username
	config.FromAddress = fromAddress
	config.FromName = fromName
	config.ReplyTo = replyTo
	// Persist NULL rather than an empty string so the encryption CHECK
	// constraint (tls/ssl/none) isn't violated when no value is supplied.
	if encryption != "" {
		config.Encryption = &encryption
	} else {
		config.Encryption = nil
	}
	config.LogoURL = logoURL

	if password != "" {
		enc, encErr := crypto.EncryptAtRest(password, crypto.AtRestContext(crypto.PurposeEmailPassword, config.TenantID))
		if encErr != nil {
			span.RecordError(encErr)
			span.SetStatus(codes.Error, "encrypt email password failed")
			return nil, apperror.NewInternal("credential encryption failed", encErr)
		}
		config.PasswordEncrypted = enc
	} else if previousProvider != "" && previousProvider != provider {
		// Provider switched without a new secret: the stored password belongs to
		// the previous provider, so clear it rather than silently carrying it over.
		config.PasswordEncrypted = ""
	}
	if testMode != nil {
		config.TestMode = *testMode
	}

	var updated *EmailConfig
	err = s.audit.InTx(ctx, func(ctx context.Context) error {
		var err error
		if updated, err = s.emailConfigRepo.CreateOrUpdate(ctx, config); err != nil {
			return err
		}
		after := emailConfigSnapshot(updated)
		after["password_changed"] = password != ""
		s.audit.Record(ctx, auditlog.Event{
			TenantID: tenantID, Action: "email_config.update", ResourceType: "email_config",
			ResourceID: updated.EmailConfigUUID.String(), ResourceUUID: &updated.EmailConfigUUID,
			Change: auditlog.Change{Before: before, After: after},
		})
		return nil
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "update email config failed")
		return nil, apperror.NewInternal("email config save failed", err)
	}

	span.SetStatus(codes.Ok, "")
	return toEmailConfigServiceDataResult(updated), nil
}
