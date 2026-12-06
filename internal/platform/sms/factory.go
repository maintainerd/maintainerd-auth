package sms

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/maintainerd/maintainerd-auth/internal/platform/logging"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"gorm.io/gorm"
)

func NewProviderFromDB(ctx context.Context, db *gorm.DB, tenantID int64) (Provider, error) {
	var cfg struct {
		TenantID           int64
		Provider           string
		AccountSID         string
		AuthTokenEncrypted string
		FromNumber         string
		Status             string
		DailySendLimit     int
	}

	err := db.WithContext(ctx).
		Table("sms_config").
		Select("tenant_id, provider, account_sid, auth_token_encrypted, from_number, status, daily_send_limit").
		Where("tenant_id = ? AND status = ? AND deleted_at IS NULL", tenantID, shared.StatusActive).
		First(&cfg).Error

	if err != nil {
		if err != gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("sms: lookup config for tenant %d: %w", tenantID, err)
		}
		err = db.WithContext(ctx).
			Table("sms_config sc").
			Select("sc.tenant_id, sc.provider, sc.account_sid, sc.auth_token_encrypted, sc.from_number, sc.status, sc.daily_send_limit").
			Joins("JOIN tenants t ON sc.tenant_id = t.tenant_id").
			Where("t.is_system = true AND sc.status = ? AND sc.deleted_at IS NULL", shared.StatusActive).
			First(&cfg).Error
		if err != nil {
			return nil, fmt.Errorf("sms: no active sms_config for tenant %d or system tenant", tenantID)
		}
	}

	token := cfg.AuthTokenEncrypted
	if token != "" {
		// DecryptAtRest, not DecryptString. notifier.SMSConfigService stores this with
		// EncryptAtRest, which wraps the ciphertext in a "k1:<key-id>:" envelope
		// so a rotated key can still decrypt its own rows. DecryptString expects
		// bare base64, so it choked on the envelope's ':' — every send failed with
		// "invalid base64: illegal base64 data at input byte 2", and no mail or
		// SMS could ever go out.
		decrypted, decErr := crypto.DecryptAtRest(token, crypto.AtRestContext(crypto.PurposeSMSAuthToken, cfg.TenantID))
		if decErr != nil {
			return nil, fmt.Errorf("sms: decrypt auth token: %w", decErr)
		}
		token = decrypted
	}

	p, err := NewProvider(ctx, ProviderConfig{
		Provider:    cfg.Provider,
		TwilioSID:   cfg.AccountSID,
		TwilioToken: token,
		TwilioFrom:  cfg.FromNumber,
	})
	if err != nil {
		return nil, err
	}
	// Every SMS path (login, MFA, phone verification) builds its provider here,
	// so the paying config's daily_send_limit is enforced in one place (PLT-003).
	return &budgetedProvider{
		Provider: p,
		scope:    fmt.Sprintf("tenant:%d", cfg.TenantID),
		limit:    cfg.DailySendLimit,
	}, nil
}

// budgetedProvider books each send against the daily budget of the sms_config
// that pays for it; a tenant without its own config shares the system budget.
type budgetedProvider struct {
	Provider
	scope string
	limit int
}

func (b *budgetedProvider) Send(ctx context.Context, to, body string) error {
	if err := security.CheckAndRecordSMSDailyBudget(ctx, b.scope, b.limit); err != nil {
		return err
	}
	// The deployment-wide ceiling bounds the bill when many tenants (or a
	// tenant with no limit) are pumped at once.
	if err := security.CheckAndRecordSMSDailyBudget(ctx, "global", config.SMSGlobalDailyLimit); err != nil {
		return err
	}
	return b.Provider.Send(ctx, to, body)
}

func NewProvider(ctx context.Context, cfg ProviderConfig) (Provider, error) {
	switch cfg.Provider {
	case "twilio":
		return newTwilioProvider(cfg), nil
	case "sns":
		return newSNSProvider(ctx, cfg)
	case "vonage":
		return newVonageProvider(cfg), nil
	case "log", "":
		// The log provider would write OTP messages to the logs, and "" (no
		// config) fell through to it, so it is development-only (PLT-006).
		if config.AppEnv != "development" {
			return nil, fmt.Errorf("sms: no usable provider configured (%q is development-only)", cfg.Provider)
		}
		return &logProvider{}, nil
	default:
		return nil, fmt.Errorf("sms: unknown provider %q", cfg.Provider)
	}
}

type logProvider struct{}

func (logProvider) Send(_ context.Context, to, body string) error {
	// The body carries the OTP: echoed only with MAINTAINERD_DEV_LOG_OTP=true.
	slog.Info("SMS (log provider)", "to", logging.Sanitize(to), "body", logging.Sanitize(security.RedactedOTP(body)), "length", len(body))
	return nil
}
