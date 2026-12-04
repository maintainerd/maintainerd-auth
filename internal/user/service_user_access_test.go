package user

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateTenantAccess(t *testing.T) {
	tenantID := int64(1)

	t.Run("nil actor returns unauthorized", func(t *testing.T) {
		err := ValidateTenantAccess(nil, &Tenant{TenantID: tenantID})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "actor user not found")
	})

	t.Run("nil target returns not found", func(t *testing.T) {
		err := ValidateTenantAccess(&User{}, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "tenant not found")
	})

	t.Run("actor with no identities returns forbidden", func(t *testing.T) {
		err := ValidateTenantAccess(&User{}, &Tenant{TenantID: tenantID})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "actor user has no identities")
	})

	t.Run("matching tenant ID permits access", func(t *testing.T) {
		actor := &User{
			UserIdentities: []UserIdentity{
				{TenantID: tenantID},
			},
		}
		err := ValidateTenantAccess(actor, &Tenant{TenantID: tenantID})
		require.NoError(t, err)
	})

	t.Run("system tenant denied cross-tenant", func(t *testing.T) {
		// Lockdown: a system-tenant identity no longer grants cross-tenant
		// access. The system override lives only in the tenant package.
		actor := &User{
			UserIdentities: []UserIdentity{
				{TenantID: 99, Tenant: &Tenant{TenantID: 99, IsSystem: true}},
			},
		}
		err := ValidateTenantAccess(actor, &Tenant{TenantID: tenantID})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "tenant access denied")
	})

	t.Run("wrong tenant ID returns forbidden", func(t *testing.T) {
		actor := &User{
			UserIdentities: []UserIdentity{
				{TenantID: 99},
			},
		}
		err := ValidateTenantAccess(actor, &Tenant{TenantID: tenantID})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "tenant access denied")
	})
}

// IDP-005: holding user:update must not let an actor take over an account more
// privileged than their own, nor the tenant owner's.

const (
	guardTenantID int64 = 1
	guardTargetID int64 = 1
	guardActorID  int64 = 2
)

func guardUser(id int64) *User {
	return &User{UserID: id, Username: "u", Email: "u@example.com", TenantID: guardTenantID,
		UserIdentities: []UserIdentity{{TenantID: guardTenantID, Tenant: &Tenant{TenantID: guardTenantID}}}}
}

func TestAssertCanManageUser(t *testing.T) {
	helpdesk := []string{"user:update", "user:read"}
	superAdmin := []string{"user:update", "user:read", "role:assign", "tenant:update"}

	cases := []struct {
		name      string
		actor     int64
		actorHeld []string
		target    []string
		owner     bool
		wantErr   bool
	}{
		{"helpdesk vs super-admin is refused", guardActorID, helpdesk, superAdmin, false, true},
		{"equal privilege is allowed", guardActorID, superAdmin, superAdmin, false, false},
		{"target with no elevated permission is allowed", guardActorID, helpdesk, []string{"account:user:update:self"}, false, false},
		{"non-owner vs owner is refused even with equal permissions", guardActorID, superAdmin, superAdmin, true, true},
		{"owner acting on themselves is allowed", guardTargetID, superAdmin, superAdmin, true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockUserRepo{
				effectivePermissionNamesFn: func(userID, _ int64) ([]string, error) {
					if userID == guardTargetID {
						return tc.target, nil
					}
					return tc.actorHeld, nil
				},
				isTenantOwnerFn: func(userID, tenantID int64) (bool, error) {
					return tc.owner && userID == guardTargetID && tenantID == guardTenantID, nil
				},
			}
			err := assertCanManageUser(context.Background(), repo, guardUser(tc.actor), guardUser(guardTargetID), guardTenantID)
			if !tc.wantErr {
				require.NoError(t, err)
				return
			}
			var forbidden *apperror.ForbiddenError
			require.ErrorAs(t, err, &forbidden)
		})
	}
}

// Every guarded operation refuses a helpdesk actor acting on a super-admin,
// before it changes anything.
func TestUserService_ManageOperationsRefuseMorePrivilegedTarget(t *testing.T) {
	targetUUID, actorUUID := uuid.New(), uuid.New()

	newSvc := func(t *testing.T) (UserService, func()) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(id any, _ ...string) (*User, error) {
			if id == actorUUID {
				return guardUser(guardActorID), nil
			}
			return guardUser(guardTargetID), nil
		}
		ur.effectivePermissionNamesFn = func(userID, _ int64) ([]string, error) {
			if userID == guardTargetID {
				return []string{"user:update", "role:assign"}, nil
			}
			return []string{"user:update"}, nil
		}
		ur.updateByUUIDFn = func(_, _ any) (*User, error) {
			t.Fatal("the target must not be modified")
			return nil, nil
		}
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		return svc, func() {
			// Update runs its checks inside a transaction.
			mock.ExpectBegin()
			mock.ExpectRollback()
		}
	}

	ops := map[string]func(UserService, func()) error{
		"SetPassword": func(s UserService, _ func()) error {
			return s.SetPassword(context.Background(), targetUUID, guardTenantID, "N3w-Passw0rd!x", false, actorUUID)
		},
		"Update": func(s UserService, expectTx func()) error {
			expectTx()
			email := "attacker@example.com"
			_, err := s.Update(context.Background(), targetUUID, guardTenantID, "u", &email, nil, "active", nil, actorUUID)
			return err
		},
		"SetStatus": func(s UserService, _ func()) error {
			_, err := s.SetStatus(context.Background(), targetUUID, guardTenantID, "suspended", actorUUID)
			return err
		},
		"VerifyEmail": func(s UserService, _ func()) error {
			_, err := s.VerifyEmail(context.Background(), targetUUID, guardTenantID, actorUUID)
			return err
		},
		"VerifyPhone": func(s UserService, _ func()) error {
			_, err := s.VerifyPhone(context.Background(), targetUUID, guardTenantID, actorUUID)
			return err
		},
		"AdminLinkIdentity": func(s UserService, _ func()) error {
			_, err := s.AdminLinkIdentity(context.Background(), targetUUID, guardTenantID, uuid.New(), "attacker-sub", actorUUID)
			return err
		},
		"RemoveUserRole": func(s UserService, expectTx func()) error {
			expectTx()
			_, err := s.RemoveUserRole(context.Background(), targetUUID, uuid.New(), guardTenantID, actorUUID)
			return err
		},
		"ForcePasswordChange": func(s UserService, _ func()) error {
			return s.ForcePasswordChange(context.Background(), targetUUID, guardTenantID, true, actorUUID)
		},
	}
	for name, op := range ops {
		t.Run(name, func(t *testing.T) {
			svc, expectTx := newSvc(t)
			err := op(svc, expectTx)
			var forbidden *apperror.ForbiddenError
			require.ErrorAs(t, err, &forbidden)
			assert.Contains(t, err.Error(), "role:assign")
		})
	}
}
