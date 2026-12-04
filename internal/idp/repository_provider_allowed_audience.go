package idp

import (
	"context"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
)

type IdentityProviderAllowedAudienceRepository interface {
	WithTx(tx *gorm.DB) IdentityProviderAllowedAudienceRepository
	FindByProviderID(ctx context.Context, idpID int64) ([]IdentityProviderAllowedAudience, error)
	ReplaceForProvider(ctx context.Context, tenantID, idpID int64, audiences []string) error
}

type identityProviderAllowedAudienceRepository struct {
	db *gorm.DB
}

func NewIdentityProviderAllowedAudienceRepository(db *gorm.DB) IdentityProviderAllowedAudienceRepository {
	return &identityProviderAllowedAudienceRepository{db: db}
}

func (r *identityProviderAllowedAudienceRepository) WithTx(tx *gorm.DB) IdentityProviderAllowedAudienceRepository {
	return &identityProviderAllowedAudienceRepository{db: tx}
}

func (r *identityProviderAllowedAudienceRepository) FindByProviderID(ctx context.Context, idpID int64) ([]IdentityProviderAllowedAudience, error) {
	var audiences []IdentityProviderAllowedAudience
	err := r.db.WithContext(ctx).
		Where("identity_provider_id = ? AND deleted_at IS NULL", idpID).
		Find(&audiences).Error
	return audiences, err
}

func (r *identityProviderAllowedAudienceRepository) ReplaceForProvider(ctx context.Context, tenantID, idpID int64, audiences []string) error {
	if err := r.db.WithContext(ctx).Unscoped().
		Where("identity_provider_id = ?", idpID).
		Delete(&IdentityProviderAllowedAudience{}).Error; err != nil {
		return err
	}

	rows := make([]IdentityProviderAllowedAudience, 0, len(audiences))
	seen := make(map[string]struct{}, len(audiences))
	for _, a := range audiences {
		a = strings.TrimSpace(a)
		if a == "" {
			continue
		}
		if _, ok := seen[a]; ok {
			continue
		}
		seen[a] = struct{}{}
		rows = append(rows, IdentityProviderAllowedAudience{
			TenantID:           tenantID,
			IdentityProviderID: idpID,
			Audience:           a,
		})
	}
	if len(rows) == 0 {
		return nil
	}
	// The (issuer, audience) pair selects the tenant of a federated token, so
	// across all tenants only one live provider may allow it (MTN-014).
	// shortcut: no DB constraint (the issuer lives on the parent row), so two
	// concurrent writes can both pass; the resolver then refuses the pair as
	// ambiguous (401), never picks a tenant. Add a trigger if that matters.
	auds := make([]string, len(rows))
	for i, row := range rows {
		auds[i] = row.Audience
	}
	var taken []string
	if err := r.db.WithContext(ctx).Raw(`SELECT a.audience FROM identity_provider_allowed_audiences a
		JOIN identity_providers p ON p.identity_provider_id = a.identity_provider_id AND p.deleted_at IS NULL
		JOIN identity_providers me ON me.identity_provider_id = ? AND me.issuer = p.issuer
		WHERE a.identity_provider_id <> ? AND a.deleted_at IS NULL AND a.audience IN ?
		LIMIT 1`, idpID, idpID, auds).Scan(&taken).Error; err != nil {
		return err
	}
	if len(taken) > 0 {
		return apperror.NewConflict(fmt.Sprintf("audience %q is already allowed for this issuer by another identity provider", taken[0]))
	}
	return r.db.WithContext(ctx).Create(&rows).Error
}
