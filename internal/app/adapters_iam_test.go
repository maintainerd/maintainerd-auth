package app

import (
	"context"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/shared"

	"github.com/maintainerd/maintainerd-auth/internal/user"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// permsUserRepo answers EffectivePermissions.
type permsUserRepo struct {
	user.UserRepository
	names []shared.PermissionRef
}

func (r *permsUserRepo) EffectivePermissions(context.Context, int64, int64) ([]shared.PermissionRef, error) {
	return r.names, nil
}

// ARC-005: iam's escalation guard reads the same effective-permissions query as
// the user package. Inside database.RunInTx both join the transaction ctx
// carries, so there is no WithTx to forward (ADR-0005).
func TestIAMUserRepo_EffectivePermissionsIsTheUserRepositorys(t *testing.T) {
	users := &permsUserRepo{names: []shared.PermissionRef{{ID: 7, Name: "role:create"}}}
	repo := newIAMUserRepo(&gorm.DB{}, users)

	got, err := repo.EffectivePermissions(context.Background(), 1, 2)
	require.NoError(t, err)
	assert.Equal(t, users.names, got)
}
