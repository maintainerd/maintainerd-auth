package email

import (
	"context"
	"fmt"

	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
)

// NewProviderFromConfig reads the tenant's active email config through the
// mailer's source, decrypts the stored password, and returns an SMTP Provider.
// When the tenant has no active config, it falls back to the system tenant's.
func NewProviderFromConfig(ctx context.Context, m *Mailer, tenantID int64) (Provider, error) {
	if m == nil || m.config == nil {
		return nil, fmt.Errorf("email: no config source for tenant %d", tenantID)
	}
	cfg, err := m.config.ActiveConfig(ctx, tenantID)
	if err != nil {
		return nil, fmt.Errorf("email: lookup config for tenant %d: %w", tenantID, err)
	}
	if cfg == nil {
		cfg, err = m.config.SystemConfig(ctx)
		if err != nil || cfg == nil {
			return nil, fmt.Errorf("email: no active email_config for tenant %d or system tenant", tenantID)
		}
	}

	password := cfg.PasswordEncrypted
	if password != "" {
		// DecryptAtRest, not DecryptString. notifier.EmailConfigService stores this with
		// EncryptAtRest, which wraps the ciphertext in a "k1:<key-id>:" envelope
		// so a rotated key can still decrypt its own rows. DecryptString expects
		// bare base64, so it choked on the envelope's ':' — every send failed with
		// "invalid base64: illegal base64 data at input byte 2", and no mail or
		// SMS could ever go out.
		decrypted, decErr := crypto.DecryptAtRest(password, crypto.AtRestContext(crypto.PurposeEmailPassword, cfg.TenantID))
		if decErr != nil {
			return nil, fmt.Errorf("email: decrypt password: %w", decErr)
		}
		password = decrypted
	}

	pc := ProviderConfig{
		Provider:    cfg.Provider,
		FromAddress: cfg.FromAddress,
		FromName:    cfg.FromName,
		Host:        cfg.Host,
		Port:        cfg.Port,
		Username:    cfg.Username,
		Password:    password,
		Encryption:  cfg.Encryption,
		ReplyTo:     cfg.ReplyTo,
	}
	return NewProvider(ctx, pc)
}

// NewProvider returns the SMTP Provider. maintainerd delivers email over SMTP
// only; any provider (SES, Mailgun, SendGrid, …) is used via its SMTP relay. An
// empty provider is treated as smtp for backward compatibility.
func NewProvider(_ context.Context, cfg ProviderConfig) (Provider, error) {
	switch cfg.Provider {
	case "smtp", "":
		return newSMTPProvider(cfg), nil
	default:
		return nil, fmt.Errorf("email: unsupported provider %q (only smtp is supported)", cfg.Provider)
	}
}
