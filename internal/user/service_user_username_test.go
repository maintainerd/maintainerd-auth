package user

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// IDP-013: admin and gRPC user create/rename apply the registration username
// rule, so no path can mint a username that is somebody else's email (IDP-051).
func TestUserService_UsernameRule(t *testing.T) {
	t.Run("create refuses somebody else's email as the username", func(t *testing.T) {
		_, err := (&userService{}).Create(context.Background(), "alice@corp.com", ptr.Ptr("eve@corp.com"), nil, "pw", "active", nil, uuid.NewString(), uuid.New())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "the account's own email")
	})

	t.Run("rename to somebody else's email is refused", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		calls := 0
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			calls++
			if calls == 1 {
				return &User{UserID: 1, Username: "old", UserIdentities: []UserIdentity{{TenantID: 1, Tenant: &Tenant{TenantID: 1}}}}, nil
			}
			return userWithAccess(2, 1), nil
		}
		ur.findByUsernameFn = func(string) (*User, error) {
			t.Fatal("the rule runs before the uniqueness lookup")
			return nil, nil
		}
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.Update(context.Background(), uuid.New(), 1, "alice@corp.com", nil, nil, "active", nil, uuid.New())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "the account's own email")
	})
}
