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

// permsUserRepo answers EffectivePermissions and records WithTx.
type permsUserRepo struct {
	user.UserRepository
	names []shared.PermissionRef
	inTx  bool
}

func (r *permsUserRepo) EffectivePermissions(context.Context, int64, int64) ([]shared.PermissionRef, error) {
	return r.names, nil
}

func (r *permsUserRepo) WithTx(*gorm.DB) user.UserRepository {
	return &permsUserRepo{names: r.names, inTx: true}
}

// ARC-005: iam's escalation guard reads the same effective-permissions query as
// the user package, in and out of a transaction.
func TestIAMUserRepo_EffectivePermissionsIsTheUserRepositorys(t *testing.T) {
	users := &permsUserRepo{names: []shared.PermissionRef{{ID: 7, Name: "role:create"}}}
	repo := newIAMUserRepo(&gorm.DB{}, users)

	got, err := repo.EffectivePermissions(context.Background(), 1, 2)
	require.NoError(t, err)
	assert.Equal(t, users.names, got)

	txRepo, ok := repo.WithTx(&gorm.DB{}).(*iamUserRepo)
	require.True(t, ok)
	assert.True(t, txRepo.perms.(*permsUserRepo).inTx, "a transaction must reach the permission query too")
	got, err = txRepo.EffectivePermissions(context.Background(), 1, 2)
	require.NoError(t, err)
	assert.Equal(t, users.names, got)
}
