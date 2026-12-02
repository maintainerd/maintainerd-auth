package user

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// DAT-009: the user-context cache serves username/email/phone (and
// /oauth/userinfo returns them), so a self-service change must drop it.
func TestAccountService_ChangeUsername_InvalidatesUserContext(t *testing.T) {
	hashed, err := security.HashPassword(context.Background(), []byte("correctpass"))
	require.NoError(t, err)
	pass := string(hashed)
	svc := newAccountSvc(
		&mockUserRepo{
			findByIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: 42, UserUUID: uuid.New(), TenantID: 1, Password: &pass}, nil
			},
		},
		&mockUserIdentityRepo{
			findByUserIDFn: func(int64) ([]UserIdentity, error) {
				return []UserIdentity{{Sub: "sub-a"}, {Sub: "sub-b"}, {Sub: "sub-a"}}, nil
			},
		},
	)
	inv := &recordingInvalidator{}
	svc.SetCacheInvalidator(inv)

	require.NoError(t, svc.ChangeUsername(context.Background(), 42, "new-name", "correctpass"))
	assert.Equal(t, []string{"sub-a", "sub-b"}, inv.subs)
}
