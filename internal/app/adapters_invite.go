package app

import (
	"context"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/invite"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"gorm.io/gorm"
)

type inviteClientRepo struct {
	*database.BaseRepository[invite.Client]
}

func newInviteClientRepo(db *gorm.DB) invite.ClientRepository {
	return &inviteClientRepo{database.NewBaseRepository[invite.Client](db, "client_uuid", "client_id")}
}

func (r *inviteClientRepo) WithTx(tx *gorm.DB) invite.ClientRepository {
	return &inviteClientRepo{r.BaseRepository.WithTx(tx)}
}

func (r *inviteClientRepo) FindSystem(ctx context.Context) (*invite.Client, error) {
	var c invite.Client
	err := r.DB().Where("is_system = ?", true).First(&c).Error
	if err != nil {
		return nil, firstOrNil(err)
	}
	return &c, nil
}

// FindSystemIdentityByTenantID returns the tenant's active system identity
// client (auth-identity) — the public-surface client an invite link targets.
func (r *inviteClientRepo) FindSystemIdentityByTenantID(ctx context.Context, tenantID int64) (*invite.Client, error) {
	var c invite.Client
	err := r.DB().
		Where("tenant_id = ? AND is_system = ? AND status = ? AND name = ?",
			tenantID, true, shared.StatusActive, shared.SystemClientNameAuthIdentity).
		First(&c).Error
	if err != nil {
		return nil, firstOrNil(err)
	}
	return &c, nil
}

type inviteRegistrationFlowRepo struct {
	*database.BaseRepository[invite.RegistrationFlow]
}

func newInviteRegistrationFlowRepo(db *gorm.DB) invite.RegistrationFlowRepository {
	return &inviteRegistrationFlowRepo{database.NewBaseRepository[invite.RegistrationFlow](db, "registration_flow_uuid", "registration_flow_id")}
}

func (r *inviteRegistrationFlowRepo) WithTx(tx *gorm.DB) invite.RegistrationFlowRepository {
	return &inviteRegistrationFlowRepo{r.BaseRepository.WithTx(tx)}
}

func (r *inviteRegistrationFlowRepo) FindByUUIDAndTenantID(ctx context.Context, id uuid.UUID, tenantID int64, preloads ...string) (*invite.RegistrationFlow, error) {
	var flow invite.RegistrationFlow
	query := r.DB().Where("registration_flow_uuid = ? AND tenant_id = ?", id, tenantID)
	for _, p := range preloads {
		query = query.Preload(p)
	}
	err := query.First(&flow).Error
	if err != nil {
		return nil, firstOrNil(err)
	}
	return &flow, nil
}
