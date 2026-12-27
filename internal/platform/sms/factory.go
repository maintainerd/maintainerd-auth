package sms

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/maintainerd/maintainerd-auth/internal/platform/logging"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
)

// NewProviderFromConfig reads the tenant's active sms config through the
// messenger's source, decrypts the stored auth token, and returns a Provider
// that enforces the config's daily budget. When the tenant has no active
// config, it falls back to the system tenant's.
func NewProviderFromConfig(ctx context.Context, m *Messenger, tenantID int64) (Provider, error) {
	if m == nil || m.config == nil {
		return nil, fmt.Errorf("sms: no config source for tenant %d", tenantID)
	}
	cfg, err := m.config.ActiveConfig(ctx, tenantID)
	if err != nil {
		return nil, fmt.Errorf("sms: lookup config for tenant %d: %w", tenantID, err)
	}
	if cfg == nil {
		cfg, err = m.config.SystemConfig(ctx)
		if err != nil || cfg == nil {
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

	p, err := NewProvider(ctx, providerConfig(cfg, token))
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

// providerConfig puts the stored fields where the chosen provider looks for
// them. Only Twilio's used to be filled in, so Vonage sent without its key and
// SNS from whatever region and account the server had (PLT-065).
func providerConfig(cfg *Config, token string) ProviderConfig {
	pc := ProviderConfig{Provider: cfg.Provider}
	switch cfg.Provider {
	case "twilio":
		pc.TwilioSID, pc.TwilioToken, pc.TwilioFrom = cfg.AccountSID, token, cfg.FromNumber
	case "sns":
		pc.SNSRegion, pc.SNSAccessKey, pc.SNSSecretKey, pc.SNSSenderID = cfg.Region, cfg.AccountSID, token, cfg.SenderID
	case "vonage":
		pc.VonageAPIKey, pc.VonageAPISecret, pc.VonageFrom = cfg.AccountSID, token, cfg.SenderID
		if pc.VonageFrom == "" {
			pc.VonageFrom = strings.TrimPrefix(cfg.FromNumber, "+")
		}
	}
	return pc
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
		if config.AppEnv != config.EnvDevelopment {
			return nil, fmt.Errorf("sms: no usable provider configured (%q is development-only)", cfg.Provider)
		}
		return &logProvider{}, nil
	default:
		return nil, fmt.Errorf("sms: unknown provider %q", cfg.Provider)
	}
}

type logProvider struct{}

func (logProvider) Send(ctx context.Context, to, body string) error {
	// The text carries the OTP: echoed only with MAINTAINERD_DEV_LOG_OTP=true.
	// Not under "body", which the log handler always redacts.
	slog.InfoContext(ctx, "SMS (log provider)", "to", logging.Sanitize(to), "sms_text", logging.Sanitize(security.RedactedOTP(body)), "length", len(body))
	return nil
}
