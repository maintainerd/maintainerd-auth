package sms

import (
	"context"
	"errors"
)

// Config is one tenant's stored SMS delivery configuration, as the owning
// notifier domain hands it over. AuthTokenEncrypted is still the at-rest
// ciphertext: decrypting it is this package's job.
type Config struct {
	TenantID           int64
	Provider           string
	AccountSID         string
	AuthTokenEncrypted string
	FromNumber         string
	SenderID           string
	Region             string
	DailySendLimit     int
}

// ConfigSource reads the active delivery configuration. The composition root
// supplies the notifier domain's service; this package never reads the
// sms_config table itself.
type ConfigSource interface {
	// ActiveConfig returns the tenant's own active config, or nil, nil when it
	// has none.
	ActiveConfig(ctx context.Context, tenantID int64) (*Config, error)
	// SystemConfig returns the system tenant's active config, or nil, nil when
	// there is none. It is the fallback for a tenant without its own.
	SystemConfig(ctx context.Context) (*Config, error)
}

// ErrTemplateNotFound is returned when the tenant has no active template of
// that name.
var ErrTemplateNotFound = errors.New("sms: template not found")

// TemplateSource reads a tenant's active template message. The composition
// root supplies the branding domain's service.
type TemplateSource interface {
	// ActiveTemplate returns the message of the tenant's active template of that
	// name, and whether there is one.
	ActiveTemplate(ctx context.Context, tenantID int64, name string) (message string, found bool, err error)
}

// Messenger is what every SMS sender holds: where the delivery config and the
// templates come from, plus the optional template cache. A nil *Messenger is
// valid and means "no delivery": RenderTemplate reports an error.
type Messenger struct {
	config    ConfigSource
	templates TemplateSource
	cache     *TemplateCache
}

// NewMessenger wires the two sources. cache may be nil (templates are read
// from the source every time).
func NewMessenger(config ConfigSource, templates TemplateSource, cache *TemplateCache) *Messenger {
	return &Messenger{config: config, templates: templates, cache: cache}
}
