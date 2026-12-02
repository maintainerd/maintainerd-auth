package app

import (
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/user"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// permsUserRepo answers EffectivePermissionNames and records WithTx.
type permsUserRepo struct {
	user.UserRepository
	names []string
	inTx  bool
}

func (r *permsUserRepo) EffectivePermissionNames(int64, int64) ([]string, error) {
	return r.names, nil
}

func (r *permsUserRepo) WithTx(*gorm.DB) user.UserRepository {
	return &permsUserRepo{names: r.names, inTx: true}
}

// ARC-005: iam's escalation guard reads the same effective-permissions query as
// the user package, in and out of a transaction.
func TestIAMUserRepo_EffectivePermissionNamesIsTheUserRepositorys(t *testing.T) {
	users := &permsUserRepo{names: []string{"role:create"}}
	repo := newIAMUserRepo(&gorm.DB{}, users)

	got, err := repo.EffectivePermissionNames(1, 2)
	require.NoError(t, err)
	assert.Equal(t, []string{"role:create"}, got)

	txRepo, ok := repo.WithTx(&gorm.DB{}).(*iamUserRepo)
	require.True(t, ok)
	assert.True(t, txRepo.perms.(*permsUserRepo).inTx, "a transaction must reach the permission query too")
	got, err = txRepo.EffectivePermissionNames(1, 2)
	require.NoError(t, err)
	assert.Equal(t, []string{"role:create"}, got)
}
