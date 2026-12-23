package email

import (
	"context"
	"errors"
)

// Config is one tenant's stored SMTP delivery configuration, as the owning
// notifier domain hands it over. PasswordEncrypted is still the at-rest
// ciphertext: decrypting it is this package's job.
type Config struct {
	TenantID          int64
	Provider          string
	Host              string
	Port              int
	Username          string
	PasswordEncrypted string
	FromAddress       string
	FromName          string
	Encryption        string
	ReplyTo           string
	LogoURL           string
}

// ConfigSource reads the active delivery configuration. The composition root
// supplies the notifier domain's service; this package never reads the
// email_config table itself.
type ConfigSource interface {
	// ActiveConfig returns the tenant's own active config, or nil, nil when it
	// has none.
	ActiveConfig(ctx context.Context, tenantID int64) (*Config, error)
	// SystemConfig returns the system tenant's active config, or nil, nil when
	// there is none. It is the fallback for a tenant without its own.
	SystemConfig(ctx context.Context) (*Config, error)
}

// StoredTemplate is the source of one email template.
type StoredTemplate struct {
	Subject   string
	BodyHTML  string
	BodyPlain *string
}

// ErrTemplateNotFound is returned when the tenant has no active template of
// that name.
var ErrTemplateNotFound = errors.New("email: template not found")

// ErrNotConfigured is returned (wrapped, errors.Is) when neither the tenant nor
// the system tenant has an active email delivery configuration, so nothing can
// be sent. It is the operator's to fix, not a server fault (TEN-030).
var ErrNotConfigured = errors.New("email: delivery is not configured")

// CheckConfigured reports ErrNotConfigured when mail for tenantID could not be
// sent for want of a delivery configuration, before a caller creates anything
// that depends on the mail. A nil Mailer is "no delivery" by design (SendEmail
// does nothing) and is not an error here either.
func CheckConfigured(ctx context.Context, m *Mailer, tenantID int64) error {
	if m == nil {
		return nil
	}
	if m.config == nil {
		return ErrNotConfigured
	}
	cfg, err := m.config.ActiveConfig(ctx, tenantID)
	if err != nil {
		return err
	}
	if cfg != nil {
		return nil
	}
	cfg, err = m.config.SystemConfig(ctx)
	if err != nil {
		return err
	}
	if cfg == nil {
		return ErrNotConfigured
	}
	return nil
}

// TemplateSource reads a tenant's active template. The composition root
// supplies the branding domain's service.
type TemplateSource interface {
	// ActiveTemplate returns the tenant's active template of that name, or nil,
	// nil when there is none.
	ActiveTemplate(ctx context.Context, tenantID int64, name string) (*StoredTemplate, error)
}

// Mailer is what every sender holds: where the delivery config and the
// templates come from, plus the optional template cache. A nil *Mailer is
// valid and means "no delivery": SendEmail does nothing and RenderTemplate
// reports an error, as a nil database did.
type Mailer struct {
	config    ConfigSource
	templates TemplateSource
	cache     *TemplateCache
}

// NewMailer wires the two sources. cache may be nil (templates are read from
// the source every time).
func NewMailer(config ConfigSource, templates TemplateSource, cache *TemplateCache) *Mailer {
	return &Mailer{config: config, templates: templates, cache: cache}
}
