package idp

import (
	"context"
	"errors"

	"github.com/google/uuid"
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
