package app

import (
	"context"
	"errors"

	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"gorm.io/gorm"
)

// tenantGateResolver backs the public pre-auth tenant gates (IP restriction,
// maintenance, status). It resolves the tenant a request authenticates against
// from its client_id, and the request host's tenant from its slug, each in one
// query, and keeps "not found" (ok=false) apart from a lookup failure (err),
// which the gates fail closed on. Mirrors oauthDPoPRequirementResolver.
type tenantGateResolver struct {
	db *gorm.DB
}

func newTenantGateResolver(db *gorm.DB) *tenantGateResolver {
	return &tenantGateResolver{db: db}
}

// ResolveTenantBySlug resolves a tenant subdomain slug. The bare system host has
// an empty slug and resolves to nothing here; the system tenant is still gated
// through its clients.
func (a *tenantGateResolver) ResolveTenantBySlug(ctx context.Context, slug string) (middleware.GateTenant, bool, error) {
	if slug == "" {
		return middleware.GateTenant{}, false, nil
	}
	var row struct {
		TenantID int64
		Status   string
	}
	err := a.db.WithContext(ctx).Table("tenants").
		Select("tenant_id, status").
		Where("name = ? AND deleted_at IS NULL", slug).
		Take(&row).Error
	return gateResult(middleware.GateTenant{ID: row.TenantID, Status: row.Status}, err)
}

// ResolveTenantByClientID resolves the tenant that owns a client identifier.
// Console marks the tenant's seeded admin-console client, the operator path the
// maintenance gate leaves open (the status gate does not, MTN-003).
func (a *tenantGateResolver) ResolveTenantByClientID(ctx context.Context, clientID string) (middleware.GateTenant, bool, error) {
	var row struct {
		TenantID int64
		Status   string
		IsSystem bool
		Name     string
	}
	err := a.db.WithContext(ctx).Table("clients").
		Select("clients.tenant_id, tenants.status, clients.is_system, clients.name").
		Joins("JOIN tenants ON tenants.tenant_id = clients.tenant_id AND tenants.deleted_at IS NULL").
		Where("clients.identifier = ? AND clients.deleted_at IS NULL", clientID).
		Take(&row).Error
	return gateResult(middleware.GateTenant{
		ID:      row.TenantID,
		Status:  row.Status,
		Console: row.IsSystem && row.Name == shared.SystemClientNameAuthConsole,
	}, err)
}

// TenantStatusByID reads a live tenant's status for the post-auth check on
// session-less credentials (middleware.TokenTenantActive, MTN-003).
func (a *tenantGateResolver) TenantStatusByID(ctx context.Context, tenantID int64) (string, bool, error) {
	var row struct{ Status string }
	err := a.db.WithContext(ctx).Table("tenants").
		Select("status").
		Where("tenant_id = ? AND deleted_at IS NULL", tenantID).
		Take(&row).Error
	t, ok, err := gateResult(middleware.GateTenant{Status: row.Status}, err)
	return t.Status, ok, err
}

func gateResult(t middleware.GateTenant, err error) (middleware.GateTenant, bool, error) {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return middleware.GateTenant{}, false, nil
	}
	if err != nil {
		return middleware.GateTenant{}, false, err
	}
	return t, true, nil
}
