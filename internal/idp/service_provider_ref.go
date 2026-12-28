package idp

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"gorm.io/gorm"
)

// IdentifierExists implements IdentityProviderService.
func (s *identityProviderService) IdentifierExists(ctx context.Context, identifier string) (bool, error) {
	p, err := s.idpRepo.FindByIdentifier(ctx, identifier)
	return p != nil, err
}

// DefaultProviderID implements IdentityProviderService.
func (s *identityProviderService) DefaultProviderID(ctx context.Context, tenantID int64) (int64, error) {
	p, err := s.idpRepo.FindDefaultByTenantID(ctx, tenantID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return p.IdentityProviderID, nil
}

// ProviderLabel implements IdentityProviderService.
func (s *identityProviderService) ProviderLabel(ctx context.Context, tenantID, id int64) (uuid.UUID, string, error) {
	p, err := s.idpRepo.FindByID(ctx, id)
	if err != nil || p == nil || p.TenantID != tenantID {
		return uuid.Nil, "", err
	}
	return p.IdentityProviderUUID, p.Name, nil
}

// ProviderInTenant implements IdentityProviderService.
func (s *identityProviderService) ProviderInTenant(ctx context.Context, providerUUID uuid.UUID, tenantID int64) (int64, string, error) {
	p, err := s.idpRepo.FindByUUIDSafe(ctx, providerUUID)
	if err != nil || p == nil || p.TenantID != tenantID {
		return 0, "", err
	}
	return p.IdentityProviderID, p.Name, nil
}

// BuiltInProviderID implements IdentityProviderService.
func (s *identityProviderService) BuiltInProviderID(ctx context.Context, tenantID int64) (int64, error) {
	// uq_identity_providers_tenant_system allows one live system provider per tenant.
	p, err := s.idpRepo.FindSystemByTenantID(ctx, tenantID)
	if err != nil || p == nil || p.Provider != shared.IDPProviderMaintainerd || p.Status != shared.StatusActive {
		return 0, err
	}
	return p.IdentityProviderID, nil
}

// ProviderDisplayName implements IdentityProviderService.
func (s *identityProviderService) ProviderDisplayName(ctx context.Context, tenantID, id int64) (string, error) {
	p, err := s.idpRepo.FindByID(ctx, id)
	if err != nil || p == nil || p.TenantID != tenantID {
		return "", err
	}
	return p.DisplayName, nil
}

// ProviderIsSystem implements IdentityProviderService.
func (s *identityProviderService) ProviderIsSystem(ctx context.Context, tenantID, id int64) (bool, bool, error) {
	p, err := s.idpRepo.FindByID(ctx, id)
	if err != nil || p == nil || p.TenantID != tenantID {
		return false, false, err
	}
	return p.IsSystem, true, nil
}
