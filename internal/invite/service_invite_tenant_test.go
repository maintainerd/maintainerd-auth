package invite

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// scopedMissRepo misses on the tenant-scoped lookup and records the tenant it
// was asked for. Every other method is the nil embedded interface, so a
// fallback to an unscoped finder panics and fails the test.
type scopedMissRepo struct {
	stubInviteRepo
	tenants []int64
}

func (s *scopedMissRepo) FindByUUIDAndTenantID(_ context.Context, _ uuid.UUID, tenantID int64, _ ...string) (*Invite, error) {
	s.tenants = append(s.tenants, tenantID)
	return nil, nil
}

// TestInviteService_ScopedMissIsNotFound (TST-013 case 8): an invite of another
// tenant (a miss on the tenant-scoped lookup) answers NotFound on get, resend
// and revoke, with no unscoped lookup and no write.
func TestInviteService_ScopedMissIsNotFound(t *testing.T) {
	const tenantID int64 = 7331
	ops := map[string]func(*inviteService) error{
		"GetByUUID": func(s *inviteService) error {
			_, err := s.GetByUUID(context.Background(), uuid.New(), tenantID)
			return err
		},
		"Resend": func(s *inviteService) error {
			_, err := s.ResendInvite(context.Background(), uuid.New(), tenantID)
			return err
		},
		"Revoke": func(s *inviteService) error { return s.RevokeInvite(context.Background(), uuid.New(), tenantID) },
	}
	for name, op := range ops {
		t.Run(name, func(t *testing.T) {
			repo := &scopedMissRepo{}
			err := op(&inviteService{db: txDB(t), audit: noopAudit(t), inviteRepo: repo})
			require.Error(t, err)
			var nf *apperror.NotFoundError
			assert.ErrorAs(t, err, &nf)
			assert.Equal(t, []int64{tenantID}, repo.tenants)
			assert.False(t, repo.revokeCalled || repo.resetCalled, "nothing is written after a scoped miss")
		})
	}
}
