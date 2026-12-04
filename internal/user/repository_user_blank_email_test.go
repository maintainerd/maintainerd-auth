package user

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A blank email means "no email" and must never resolve to some other
// email-less user of the tenant (DAT-007). No query may run.
func TestUserRepository_FindByEmailAndTenantID_BlankEmail(t *testing.T) {
	db, mock := newMockGormDB(t)
	u, err := NewUserRepository(db).FindByEmailAndTenantID(context.Background(), "", 1)
	require.NoError(t, err)
	assert.Nil(t, u)
	assert.NoError(t, mock.ExpectationsWereMet())
}
