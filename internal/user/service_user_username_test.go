package user

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// IDP-013: admin and gRPC user create/rename apply the registration username
// rule, so no path can mint an email-shaped username that captures that
// address's login. An unchanged legacy name does not block other edits.
func TestUserService_UsernameRule(t *testing.T) {
	t.Run("create refuses an email-shaped username", func(t *testing.T) {
		_, err := (&userService{}).Create(context.Background(), "alice@corp.com", nil, nil, "pw", "active", nil, uuid.NewString(), uuid.New())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "username may only contain")
	})

	t.Run("rename to an email-shaped username is refused", func(t *testing.T) {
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
		assert.Contains(t, err.Error(), "username may only contain")
	})
}
