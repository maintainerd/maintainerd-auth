package user

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/cache"
)

// PLT-043: user rows hold the value before and after an update or status change,
// in the same flat snake_case shape the role rows use, not a dump of the service
// result (Email, UserUUID, LoginCount, a nested Tenant).
func TestUserService_AuditRowsHoldBeforeAndAfter(t *testing.T) {
	uid, updaterUUID, tenantID := uuid.New(), uuid.New(), int64(1)

	build := func(t *testing.T, stored *User, refetched *User) (UserService, *captureAuditLogger, sqlmock.Sqlmock) {
		t.Helper()
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		calls := 0
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			calls++
			switch calls {
			case 1:
				return stored, nil
			case 2:
				return userWithAccess(2, 1), nil
			}
			return refetched, nil
		}
		ur.updateByUUIDFn = func(_ any, _ any) (*User, error) { return refetched, nil }
		db, mock := newMockGormDB(t)
		rec, logs := testAudit(t)
		svc := mustUserService(UserServiceDeps{DB: db, UserRepo: ur, UserIdentityRepo: ui, UserRoleRepo: urr, RoleRepo: rr, Tenants: tr, Providers: idp, ClientRepo: cr, CacheInvalidator: cache.NopInvalidator{}, Audit: rec})
		mock.ExpectBegin()
		return svc, logs, mock
	}
	stored := func() *User {
		return &User{UserID: 1, UserUUID: uid, Username: "ann", Email: "ann@t.com", Phone: "", Status: "active",
			UserIdentities: []UserIdentity{{TenantID: 1, Tenant: &Tenant{TenantID: 1}}}}
	}

	t.Run("user.update records the stored values and the new ones", func(t *testing.T) {
		after := &User{UserUUID: uid, Username: "ann2", Email: "ann@t.com", Status: "active"}
		svc, logs, mock := build(t, stored(), after)
		expectCredentialRevocation(mock) // a rename evicts the user's credentials
		mock.ExpectCommit()
		_, err := svc.Update(context.Background(), uid, tenantID, "ann2", nil, nil, "active", nil, updaterUUID)
		require.NoError(t, err)
		require.Len(t, logs.entries, 1)
		assert.Equal(t, "user.update", logs.entries[0].Action)
		assert.JSONEq(t, `{
			"before":{"username":"ann","email":"ann@t.com","phone":"","status":"active","is_email_verified":false,"is_phone_verified":false},
			"after":{"username":"ann2","email":"ann@t.com","phone":"","status":"active","is_email_verified":false,"is_phone_verified":false}
		}`, logs.entries[0].Changes)
		assert.NotContains(t, logs.entries[0].Changes, "Email")
		assert.NotContains(t, logs.entries[0].Changes, "Tenant")
	})

	t.Run("user.set_status records the previous status", func(t *testing.T) {
		svc, logs, mock := build(t, stored(), &User{UserUUID: uid, Status: "active"})
		mock.ExpectCommit()
		_, err := svc.SetStatus(context.Background(), uid, tenantID, "active", updaterUUID)
		require.NoError(t, err)
		require.Len(t, logs.entries, 1)
		assert.Equal(t, "user.set_status", logs.entries[0].Action)
		assert.JSONEq(t, `{"before":{"status":"active"},"after":{"status":"active"}}`, logs.entries[0].Changes)
	})
}

func TestUserAuditSnapshots(t *testing.T) {
	assert.Nil(t, userAuditSnapshot(nil))
	assert.Nil(t, userModelAuditSnapshot(nil))
	got := userAuditSnapshot(&UserServiceDataResult{Username: "u", Email: "e@t.com", Phone: "+1", Status: "active", IsEmailVerified: true})
	assert.Equal(t, map[string]any{
		"username": "u", "email": "e@t.com", "phone": "+1", "status": "active",
		"is_email_verified": true, "is_phone_verified": false,
	}, got)
	assert.Equal(t, got, userModelAuditSnapshot(&User{Username: "u", Email: "e@t.com", Phone: "+1", Status: "active", IsEmailVerified: true}))
}
