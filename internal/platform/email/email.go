package email

import "context"

type SendEmailParams struct {
	// TenantID scopes which tenant's email_config is used. It comes from the
	// request context (set by the auth middleware). A zero value falls back to
	// the system tenant's config.
	TenantID  int64
	To        string
	From      string
	Subject   string
	BodyHTML  string
	BodyPlain string
}

// SendEmail sends an email using the provider built from the mailer's config
// source. When the mailer is nil it falls back to a no-op — useful for tests
// that don't need real delivery. The entire flow is swappable in tests by
// overriding SendEmail.
var SendEmail = sendEmail

func sendEmail(ctx context.Context, m *Mailer, params SendEmailParams) error {
	if m == nil {
		return nil
	}
	provider, err := NewProviderFromConfig(ctx, m, params.TenantID)
	if err != nil {
		return err
	}
	return provider.Send(ctx, SendParams{
		To:        params.To,
		From:      params.From,
		Subject:   params.Subject,
		BodyHTML:  params.BodyHTML,
		BodyPlain: params.BodyPlain,
	})
}

// GetLogoURL returns the tenant's email logo, falling back to the system
// tenant's when the tenant has not set one.
//
// The tenant was hardcoded to 0 here, which matches no real tenant — so every
// outgoing email rendered with an empty logo regardless of what the tenant had
// configured.
func GetLogoURL(ctx context.Context, m *Mailer, tenantID int64) string {
	if m == nil || m.config == nil {
		return ""
	}
	if cfg, _ := m.config.ActiveConfig(ctx, tenantID); cfg != nil && cfg.LogoURL != "" {
		return cfg.LogoURL
	}
	if cfg, _ := m.config.SystemConfig(ctx); cfg != nil {
		return cfg.LogoURL
	}
	return ""
}
