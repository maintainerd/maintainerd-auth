package notifier

import (
	"context"

	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"github.com/maintainerd/maintainerd-auth/internal/platform/sms"
)

// SystemTenantReader names the system tenant. The tenant service satisfies it.
// Delivery falls back to the system tenant's config when a tenant has none of
// its own.
type SystemTenantReader interface {
	SystemTenantID(ctx context.Context) (int64, error)
}

// ActiveConfig implements email.ConfigSource: the tenant's own active config,
// or nil, nil when it has none.
func (s *emailConfigService) ActiveConfig(ctx context.Context, tenantID int64) (*email.Config, error) {
	c, err := s.emailConfigRepo.FindActiveByTenantID(ctx, tenantID)
	if err != nil || c == nil {
		return nil, err
	}
	return toEmailDeliveryConfig(c), nil
}

// SystemConfig implements email.ConfigSource: the system tenant's active
// config, or nil, nil when there is none (or no system tenant reader).
func (s *emailConfigService) SystemConfig(ctx context.Context) (*email.Config, error) {
	if s.tenants == nil {
		return nil, nil
	}
	id, err := s.tenants.SystemTenantID(ctx)
	if err != nil || id == 0 {
		return nil, err
	}
	return s.ActiveConfig(ctx, id)
}

func toEmailDeliveryConfig(c *EmailConfig) *email.Config {
	cfg := &email.Config{
		TenantID: c.TenantID, Provider: c.Provider, Host: c.Host, Port: c.Port,
		Username: c.Username, PasswordEncrypted: c.PasswordEncrypted,
		FromAddress: c.FromAddress, FromName: c.FromName, ReplyTo: c.ReplyTo,
		LogoURL: c.LogoURL,
	}
	if c.Encryption != nil {
		cfg.Encryption = *c.Encryption
	}
	return cfg
}

// ActiveConfig implements sms.ConfigSource: the tenant's own active config, or
// nil, nil when it has none.
func (s *smsConfigService) ActiveConfig(ctx context.Context, tenantID int64) (*sms.Config, error) {
	c, err := s.smsConfigRepo.FindActiveByTenantID(ctx, tenantID)
	if err != nil || c == nil {
		return nil, err
	}
	return &sms.Config{
		TenantID: c.TenantID, Provider: c.Provider, AccountSID: c.AccountSID,
		AuthTokenEncrypted: c.AuthTokenEncrypted, FromNumber: c.FromNumber,
		SenderID: c.SenderID, Region: c.Region,
		DailySendLimit: c.DailySendLimit,
	}, nil
}

// SystemConfig implements sms.ConfigSource: the system tenant's active config,
// or nil, nil when there is none (or no system tenant reader).
func (s *smsConfigService) SystemConfig(ctx context.Context) (*sms.Config, error) {
	if s.tenants == nil {
		return nil, nil
	}
	id, err := s.tenants.SystemTenantID(ctx)
	if err != nil || id == 0 {
		return nil, err
	}
	return s.ActiveConfig(ctx, id)
}
