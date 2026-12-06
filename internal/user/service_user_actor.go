package user

import (
	"context"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// ActorService serves other domains the acting user for their tenant-isolation
// and containment checks (ADR-0005). Every call joins the transaction ctx
// carries (database.RunInTx).
type ActorService interface {
	// FindActor returns nil, nil when no live user has this uuid.
	FindActor(ctx context.Context, userUUID uuid.UUID) (*shared.ActorRef, error)
	// EffectivePermissions is UserRepository.EffectivePermissions.
	EffectivePermissions(ctx context.Context, userID, tenantID int64) ([]shared.PermissionRef, error)
}

type actorService struct {
	repo UserRepository
}

// NewActorService builds the actor service over the user repository.
func NewActorService(repo UserRepository) ActorService {
	return &actorService{repo: repo}
}

func (s *actorService) FindActor(ctx context.Context, userUUID uuid.UUID) (*shared.ActorRef, error) {
	u, err := s.repo.FindByUUID(ctx, userUUID, "UserIdentities")
	if err != nil || u == nil {
		return nil, err
	}
	actor := &shared.ActorRef{UserID: u.UserID, TenantIDs: make([]int64, 0, len(u.UserIdentities))}
	for _, identity := range u.UserIdentities {
		actor.TenantIDs = append(actor.TenantIDs, identity.TenantID)
	}
	return actor, nil
}

func (s *actorService) EffectivePermissions(ctx context.Context, userID, tenantID int64) ([]shared.PermissionRef, error) {
	return s.repo.EffectivePermissions(ctx, userID, tenantID)
}
