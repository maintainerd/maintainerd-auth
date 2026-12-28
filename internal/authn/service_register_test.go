package authn

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
	"github.com/maintainerd/maintainerd-auth/internal/platform/valid"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
)

type registrationFlowRepoStub struct {
	flow    *RegistrationFlow
	flowErr error
	// roleIDs are the flow's roles; roles, when set, are the live self-service
	// ones among them (else all of roleIDs), and perms each role's permissions.
	roleIDs         []int64
	roleErr         error
	roles           []shared.RoleRef
	rolesErr        error
	perms           map[int64][]string
	permsErr        error
	gotRoleTenantID int64
	findByNameCalls int
	// gotName/gotClientID/gotTenantID record the last lookup arguments so a
	// test can assert the resolution really is client- AND tenant-scoped.
	gotName     string
	gotClientID int64
	gotTenantID int64
}

func (r *registrationFlowRepoStub) FindByID(_ context.Context, id int64) (*RegistrationFlow, error) {
	return r.flow, r.flowErr
}
func (r *registrationFlowRepoStub) FindByNameAndClientTenant(_ context.Context, name string, clientID, tenantID int64) (*RegistrationFlow, error) {
	r.findByNameCalls++
	r.gotName, r.gotClientID, r.gotTenantID = name, clientID, tenantID
	return r.flow, r.flowErr
}
func (r *registrationFlowRepoStub) FlowRoleIDs(context.Context, int64) ([]int64, error) {
	return r.roleIDs, r.roleErr
}
func (r *registrationFlowRepoStub) ActiveNonSystemRoles(_ context.Context, tenantID int64, roleIDs []int64) ([]shared.RoleRef, error) {
	r.gotRoleTenantID = tenantID
	if r.roles != nil || r.rolesErr != nil {
		return r.roles, r.rolesErr
	}
	refs := make([]shared.RoleRef, len(roleIDs))
	for i, id := range roleIDs {
		refs[i] = shared.RoleRef{RoleID: id, TenantID: tenantID}
	}
	return refs, nil
}
func (r *registrationFlowRepoStub) PermissionNamesByRoleID(_ context.Context, roleID int64) ([]string, error) {
	return r.perms[roleID], r.permsErr
}

// regMocks bundles every mock repo needed by NewRegistrationService.
type regMocks struct {
	client       *mockClientRepo
	user         *mockUserRepo
	userRole     *mockUserRoleRepo
	userToken    *mockUserTokenRepo
	userIdentity *mockUserIdentityRepo
	role         *mockRoleRepo
	invite       *mockInviteRepo
}

// defaultRegPublicMocks returns mocks configured for a successful RegisterPublic.
func defaultRegPublicMocks() *regMocks {
	domain := "example.com"
	identifier := "test-client"
	return &regMocks{
		client: &mockClientRepo{
			findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
				return &Client{
					AllowRegistration: true,
					ClientID:          1,
					TenantID:          1,
					Status:            shared.StatusActive,
					Domain:            &domain,
					Identifier:        &identifier,
					IdentityProvider: &IdentityProvider{
						IdentityProviderID: 2,
						Identifier:         "test-provider",
						TenantID:           1,
						Tenant:             &Tenant{TenantID: 1},
					},
				}, nil
			},
		},
		user: &mockUserRepo{
			findByUsernameFn: func(_ string) (*User, error) { return nil, nil },
			findByEmailFn:    func(_ string) (*User, error) { return nil, nil },
			findByPhoneFn:    func(_ string) (*User, error) { return nil, nil },
			createFn:         func(u *User) (*User, error) { u.UserID = 1; return u, nil },
		},
		userIdentity: &mockUserIdentityRepo{
			createFn: func(ui *UserIdentity) (*UserIdentity, error) { return ui, nil },
		},
		role: &mockRoleRepo{
			findPaginatedFn: func(_ RoleRepositoryGetFilter) (*PaginationResult[Role], error) {
				return &PaginationResult[Role]{Data: []Role{{RoleID: 1}}}, nil
			},
		},
		userRole:  &mockUserRoleRepo{},
		userToken: &mockUserTokenRepo{},
		invite:    &mockInviteRepo{},
	}
}

// ---------------------------------------------------------------------------
// findDefaultRole
// ---------------------------------------------------------------------------

func TestRegisterService_FindDefaultRole(t *testing.T) {
	t.Run("registered role found", func(t *testing.T) {
		svc := &registerService{}
		roleRepo := &mockRoleRepo{
			findByNameAndTenantIDFn: func(name string, tenantID int64) (*Role, error) {
				assert.Equal(t, shared.RoleRegistered, name)
				assert.Equal(t, int64(1), tenantID)
				return &Role{RoleID: 99}, nil
			},
		}
		role, err := svc.findDefaultRole(context.Background(), roleRepo, 1)
		require.NoError(t, err)
		assert.Equal(t, int64(99), role.RoleID)
	})

	t.Run("registered lookup error", func(t *testing.T) {
		svc := &registerService{}
		roleRepo := &mockRoleRepo{
			findByNameAndTenantIDFn: func(_ string, _ int64) (*Role, error) {
				return nil, errors.New("registered lookup error")
			},
		}
		role, err := svc.findDefaultRole(context.Background(), roleRepo, 1)
		require.Error(t, err)
		assert.Nil(t, role)
	})

	t.Run("fallback default role found via FindPaginated", func(t *testing.T) {
		svc := &registerService{}
		roleRepo := &mockRoleRepo{
			findByNameAndTenantIDFn: func(_ string, _ int64) (*Role, error) {
				return nil, nil
			},
			findPaginatedFn: func(_ RoleRepositoryGetFilter) (*PaginationResult[Role], error) {
				return &PaginationResult[Role]{Data: []Role{{RoleID: 42}}}, nil
			},
		}
		role, err := svc.findDefaultRole(context.Background(), roleRepo, 1)
		require.NoError(t, err)
		assert.Equal(t, int64(42), role.RoleID)
	})

	t.Run("fallback FindPaginated error", func(t *testing.T) {
		svc := &registerService{}
		roleRepo := &mockRoleRepo{
			findByNameAndTenantIDFn: func(_ string, _ int64) (*Role, error) {
				return nil, nil
			},
			findPaginatedFn: func(_ RoleRepositoryGetFilter) (*PaginationResult[Role], error) {
				return nil, errors.New("db error")
			},
		}
		role, err := svc.findDefaultRole(context.Background(), roleRepo, 1)
		require.Error(t, err)
		assert.Nil(t, role)
	})

	t.Run("no registration role", func(t *testing.T) {
		svc := &registerService{}
		roleRepo := &mockRoleRepo{
			findByNameAndTenantIDFn: func(_ string, _ int64) (*Role, error) {
				return nil, nil
			},
			findPaginatedFn: func(_ RoleRepositoryGetFilter) (*PaginationResult[Role], error) {
				return &PaginationResult[Role]{Data: []Role{}}, nil
			},
		}
		role, err := svc.findDefaultRole(context.Background(), roleRepo, 1)
		require.Error(t, err)
		assert.Nil(t, role)
		assert.Contains(t, err.Error(), "registered role not found for tenant")
	})
}

func TestEnforceRequiredRegistrationFields(t *testing.T) {
	email := "user@example.com"
	phone := "+12125551234"
	tests := []struct {
		name     string
		required datatypes.JSON
		fullname string
		email    *string
		phone    *string
		wantErr  string
	}{
		{name: "all configured fields present", required: datatypes.JSON([]byte(`["email","fullname","phone"]`)), fullname: "User Name", email: &email, phone: &phone},
		{name: "email missing", required: datatypes.JSON([]byte(`["email"]`)), wantErr: "email is required"},
		{name: "fullname missing", required: datatypes.JSON([]byte(`["fullname"]`)), email: &email, wantErr: "fullname is required"},
		{name: "phone missing", required: datatypes.JSON([]byte(`["phone"]`)), email: &email, wantErr: "phone is required"},
		{name: "invalid json", required: datatypes.JSON([]byte(`{}`)), wantErr: "JSON string array"},
		{name: "unsupported field", required: datatypes.JSON([]byte(`["address"]`)), wantErr: "unsupported"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := enforceRequiredRegistrationFields(&RegistrationFlow{RequiredFields: tc.required}, tc.fullname, tc.email, tc.phone)
			if tc.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.wantErr)
		})
	}
}

func TestAssignRegistrationFlowRoles(t *testing.T) {
	repo := &registrationFlowRepoStub{roleIDs: []int64{10, 20}}
	created := make([]int64, 0, 1)
	userRoles := &mockUserRoleRepo{
		findByUserIDAndRoleIDFn: func(_, roleID int64) (*UserRole, error) {
			assert.Equal(t, int64(20), roleID)
			return nil, nil
		},
		createFn: func(role *UserRole) (*UserRole, error) {
			created = append(created, role.RoleID)
			return role, nil
		},
	}
	svc := &registerService{registrationFlowRoleRepo: repo}
	require.NoError(t, svc.assignRegistrationFlowRoles(context.Background(), userRoles, 7, 10, &RegistrationFlow{RegistrationFlowID: 3}))
	assert.Equal(t, []int64{20}, created)
}

// The redeem-time grant cap keeps the flow's live self-service roles of the
// flow's tenant and drops one that carries a management-plane permission.
func TestGrantableRoleIDs(t *testing.T) {
	flow := &RegistrationFlow{RegistrationFlowID: 3, TenantID: 1}
	t.Run("drops an elevated role", func(t *testing.T) {
		repo := &registrationFlowRepoStub{
			roleIDs: []int64{7, 8, 9},
			roles:   []shared.RoleRef{{RoleID: 7, Name: "member"}, {RoleID: 8, Name: "admin"}},
			perms:   map[int64][]string{7: {"account:profile:self"}, 8: {"user:delete"}},
		}
		ids, err := (&registerService{registrationFlowRoleRepo: repo}).grantableRoleIDs(context.Background(), flow)
		require.NoError(t, err)
		assert.Equal(t, []int64{7}, ids)
		assert.Equal(t, int64(1), repo.gotRoleTenantID)
	})
	for name, repo := range map[string]*registrationFlowRepoStub{
		"flow roles":  {roleErr: assert.AnError},
		"roles":       {roleIDs: []int64{7}, rolesErr: assert.AnError},
		"permissions": {roleIDs: []int64{7}, permsErr: assert.AnError},
	} {
		t.Run(name+" error", func(t *testing.T) {
			_, err := (&registerService{registrationFlowRoleRepo: repo}).grantableRoleIDs(context.Background(), flow)
			require.ErrorIs(t, err, assert.AnError)
		})
	}
}

// lockedRateLimiterReg starts a miniredis instance, pre-sets the lock key
// for the given identifier, and returns a cleanup function.
func lockedRateLimiterReg(t *testing.T, identifier string) func() {
	t.Helper()
	mr, err := miniredis.Run()
	require.NoError(t, err)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	security.InitRateLimiter(rdb)
	require.NoError(t, mr.Set("rl:lock:"+identifier, "1"))
	return func() {
		security.InitRateLimiter(nil)
		_ = rdb.Close()
		mr.Close()
	}
}

// ---------------------------------------------------------------------------
// RegisterPublic – rate limit
// ---------------------------------------------------------------------------

func TestRegisterPublic_RateLimited(t *testing.T) {
	cid := "c"
	cleanup := lockedRateLimiterReg(t, identifierThrottleKey(1, "register", "ratelimited-user"))
	defer cleanup()

	gormDB, mock := newMockGormDB(t)
	_ = mock
	m := defaultRegPublicMocks()
	svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
		m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
	ctx := tenancy.With(context.Background(), &tenancy.Scope{TenantID: 1})
	resp, err := svc.RegisterPublic(ctx, "ratelimited-user", "F", "vault-crimson-ledger-92", nil, nil, &cid, nil, "")
	require.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "locked")

	// MTN-015: the same username through another tenant's client is not locked.
	other := tenancy.With(context.Background(), &tenancy.Scope{TenantID: 2})
	_, err = svc.RegisterPublic(other, "ratelimited-user", "F", "vault-crimson-ledger-92", nil, nil, &cid, nil, "")
	assert.NotContains(t, fmt.Sprint(err), "locked")
}

// ---------------------------------------------------------------------------
// Register – rate limit
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// RegisterPublic
// ---------------------------------------------------------------------------

func TestRegisterService_RegisterPublic(t *testing.T) {
	cid, pid := "c", "p"
	t.Run("self-registration disabled is forbidden", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		m := defaultRegPublicMocks()
		secRepo := registrationPolicyRepo(`{"self_registration_enabled":false}`)
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, secRepo, nil, nil, jwt.Minter{})
		resp, err := svc.RegisterPublic(context.Background(), "u", "F", "vault-crimson-ledger-92", nil, nil, &cid, nil, "")
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "self-registration is disabled for this tenant")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("client not found", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		m := defaultRegPublicMocks()
		m.client.findByClientIDAndIdentityProviderFn = func(_, _ string) (*Client, error) {
			return nil, nil
		}
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
		resp, err := svc.RegisterPublic(context.Background(), "u", "F", "vault-crimson-ledger-92", nil, nil, &cid, nil, "")
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "invalid or inactive auth client")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("client repo error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		m := defaultRegPublicMocks()
		m.client.findByClientIDAndIdentityProviderFn = func(_, _ string) (*Client, error) {
			return nil, errors.New("db error")
		}
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
		resp, err := svc.RegisterPublic(context.Background(), "u", "F", "vault-crimson-ledger-92", nil, nil, &cid, nil, "")
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("identity provider lookup error", func(t *testing.T) {
		// The old identity provider lookup no longer exists as a separate step.
		// resolveClient derives tenant from the preloaded IdentityProvider.
		// Here we test a client with no IdentityProvider → tenant unresolved.
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		m := defaultRegPublicMocks()
		domain := "example.com"
		identifier := "test-client"
		m.client.findByClientIDAndIdentityProviderFn = func(_, _ string) (*Client, error) {
			return &Client{
				AllowRegistration: true,
				ClientID:          1,
				Status:            shared.StatusActive,
				Domain:            &domain,
				Identifier:        &identifier,
			}, nil
		}
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
		resp, err := svc.RegisterPublic(context.Background(), "u", "F", "vault-crimson-ledger-92", nil, nil, &cid, nil, "")
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "auth client tenant could not be resolved")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("identity provider nil", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		m := defaultRegPublicMocks()
		m.client.findByClientIDAndIdentityProviderFn = func(_, _ string) (*Client, error) {
			return nil, nil
		}
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
		resp, err := svc.RegisterPublic(context.Background(), "u", "F", "vault-crimson-ledger-92", nil, nil, &cid, nil, "")
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "invalid or inactive auth client")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("duplicate username", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		m := defaultRegPublicMocks()
		m.user.findByUsernameFn = func(_ string) (*User, error) {
			return &User{UserID: 99}, nil
		}
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
		resp, err := svc.RegisterPublic(context.Background(), "u", "F", "vault-crimson-ledger-92", nil, nil, &cid, nil, "")
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "username already taken")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	// AUN-027: an address that has an account is answered like a new sign-up
	// (nothing created, the same verification-required answer) and its owner is
	// mailed instead of the caller being told 409.
	t.Run("existing email answers like a new sign-up and mails the owner", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		m := defaultRegPublicMocks()
		m.user.findByEmailFn = func(_ string) (*User, error) {
			return &User{UserID: 99, TenantID: 1, Email: "dup@test.com"}, nil
		}
		created := 0
		m.user.createFn = func(u *User) (*User, error) { created++; return u, nil }

		origDispatch := forgotPasswordDispatch
		forgotPasswordDispatch = func(fn func()) { fn() }
		origSend := email.SendEmail
		var sentTo, subject string
		email.SendEmail = func(_ context.Context, _ *email.Mailer, p email.SendEmailParams) error {
			sentTo, subject = p.To, p.Subject
			return nil
		}
		t.Cleanup(func() { forgotPasswordDispatch = origDispatch; email.SendEmail = origSend })

		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
		addr := "dup@test.com"
		resp, err := svc.RegisterPublic(context.Background(), "", "F", "vault-crimson-ledger-92", &addr, nil, &cid, nil, "")
		require.NoError(t, err)
		require.NotNil(t, resp)
		assert.True(t, resp.EmailVerificationRequired)
		assert.Empty(t, resp.AccessToken)
		assert.Zero(t, created, "no account is created for an address that has one")
		assert.Equal(t, "dup@test.com", sentTo)
		assert.Equal(t, existingAccountSubject, subject)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("existing email still checks the password policy like a new one", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		m := defaultRegPublicMocks()
		m.user.findByEmailFn = func(_ string) (*User, error) { return &User{UserID: 99, Email: "dup@test.com"}, nil }
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
		addr := "dup@test.com"
		resp, err := svc.RegisterPublic(context.Background(), "", "F", "short", &addr, nil, &cid, nil, "")
		require.Error(t, err, "a weak password is refused for a known address exactly as for a new one")
		assert.Nil(t, resp)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	// AUN-023: the form sends no username; the server derives one from the email.
	t.Run("username is derived from the email and made unique", func(t *testing.T) {
		initTestJWTKeysService(t)
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		m := defaultRegPublicMocks()
		taken := map[string]bool{"alice": true}
		m.user.findByUsernameFn = func(u string) (*User, error) {
			if taken[u] {
				return &User{UserID: 5}, nil
			}
			return nil, nil
		}
		var got string
		m.user.createFn = func(u *User) (*User, error) { got = u.Username; u.UserID = 1; u.UserUUID = uuid.New(); return u, nil }
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, registrationPolicyRepo(`{"require_email_verification":false}`), nil, nil, jwt.Minter{})
		addr := "Alice@e2e.test"
		resp, err := svc.RegisterPublic(context.Background(), "", "", "vault-crimson-ledger-92", &addr, nil, &cid, nil, "")
		require.NoError(t, err)
		require.NotNil(t, resp)
		assert.Regexp(t, `^alice_[0-9a-f]{6}$`, got, "alice is taken: a suffix keeps it unique")
		assert.NoError(t, valid.UsernameCharset(got))
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("no username and no email is a validation error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		m := defaultRegPublicMocks()
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
		resp, err := svc.RegisterPublic(context.Background(), "", "F", "vault-crimson-ledger-92", nil, nil, &cid, nil, "")
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "username or email is required")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("an email as the username is never reported as taken (AUN-027)", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		m := defaultRegPublicMocks()
		m.user.findByUsernameFn = func(string) (*User, error) { return &User{UserID: 9}, nil }
		m.user.findByEmailFn = func(string) (*User, error) { return nil, errors.New("reached the email check") }
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
		addr := "x@e2e.test"
		_, err := svc.RegisterPublic(context.Background(), addr, "F", "vault-crimson-ledger-92", &addr, nil, &cid, nil, "")
		require.ErrorContains(t, err, "reached the email check")
	})

	t.Run("username lookup failure while deriving", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		m := defaultRegPublicMocks()
		m.user.findByUsernameFn = func(string) (*User, error) { return nil, errors.New("db down") }
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
		addr := "x@e2e.test"
		_, err := svc.RegisterPublic(context.Background(), "", "F", "vault-crimson-ledger-92", &addr, nil, &cid, nil, "")
		require.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("every derived username taken gives up with a conflict", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		m := defaultRegPublicMocks()
		m.user.findByUsernameFn = func(string) (*User, error) { return &User{UserID: 5}, nil }
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
		addr := "x@e2e.test"
		_, err := svc.RegisterPublic(context.Background(), "", "F", "vault-crimson-ledger-92", &addr, nil, &cid, nil, "")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "could not allocate a username")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("duplicate phone", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		m := defaultRegPublicMocks()
		m.user.findByPhoneFn = func(_ string) (*User, error) {
			return &User{UserID: 99}, nil
		}
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
		phone := "+1234567890"
		resp, err := svc.RegisterPublic(context.Background(), "u", "F", "vault-crimson-ledger-92", nil, &phone, &cid, nil, "")
		require.Error(t, err)
		assert.Nil(t, resp)
		// H8: public path returns a generic message (no PII-field disclosure).
		assert.Contains(t, err.Error(), "registration could not be completed")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("password policy validation error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		m := defaultRegPublicMocks()
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
		resp, err := svc.RegisterPublic(context.Background(), "u", "F", "weak", nil, nil, &cid, nil, "")
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "password must be at least")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("user create error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		m := defaultRegPublicMocks()
		m.user.createFn = func(_ *User) (*User, error) {
			return nil, errors.New("create error")
		}
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
		resp, err := svc.RegisterPublic(context.Background(), "u", "F", "vault-crimson-ledger-92", nil, nil, &cid, nil, "")
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("user identity create error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		m := defaultRegPublicMocks()
		m.userIdentity.createFn = func(_ *UserIdentity) (*UserIdentity, error) {
			return nil, errors.New("identity create error")
		}
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
		resp, err := svc.RegisterPublic(context.Background(), "u", "F", "vault-crimson-ledger-92", nil, nil, &cid, nil, "")
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("find default role error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		m := defaultRegPublicMocks()
		m.role.findPaginatedFn = func(_ RoleRepositoryGetFilter) (*PaginationResult[Role], error) {
			return nil, errors.New("role error")
		}
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
		resp, err := svc.RegisterPublic(context.Background(), "u", "F", "vault-crimson-ledger-92", nil, nil, &cid, nil, "")
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("user role create error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		m := defaultRegPublicMocks()
		m.userRole.createFn = func(_ *UserRole) (*UserRole, error) {
			return nil, errors.New("role assign error")
		}
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
		resp, err := svc.RegisterPublic(context.Background(), "u", "F", "vault-crimson-ledger-92", nil, nil, &cid, nil, "")
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("true success with token response", func(t *testing.T) {
		initTestJWTKeysService(t)

		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		m := defaultRegPublicMocks()
		m.user.createFn = func(u *User) (*User, error) { u.UserID = 1; u.UserUUID = uuid.New(); return u, nil }
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
		resp, err := svc.RegisterPublic(context.Background(), "u", "Full Name", "vault-crimson-ledger-92", nil, nil, &cid, nil, "")
		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.NotEmpty(t, resp.AccessToken)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("success with email and phone", func(t *testing.T) {
		initTestJWTKeysService(t)

		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		m := defaultRegPublicMocks()
		var capturedEmail, capturedPhone string
		m.user.createFn = func(u *User) (*User, error) {
			u.UserID = 1
			u.UserUUID = uuid.New()
			capturedEmail = u.Email
			capturedPhone = u.Phone
			return u, nil
		}
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, registrationPolicyRepo(`{"require_email_verification":false}`), nil, nil, jwt.Minter{})
		email := "test@example.com"
		phone := "+1234567890"
		resp, err := svc.RegisterPublic(context.Background(), "u", "Full Name", "vault-crimson-ledger-92", &email, &phone, &cid, nil, "")
		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.NotEmpty(t, resp.AccessToken)
		assert.Equal(t, email, capturedEmail)
		assert.Equal(t, phone, capturedPhone)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("explicit client assigns registered role from client tenant", func(t *testing.T) {
		initTestJWTKeysService(t)

		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		m := defaultRegPublicMocks()
		const tenantID int64 = 42
		const registeredRoleID int64 = 420
		domain := "tenant.example.com"
		identifier := "tenant-client"
		m.client.findByClientIDAndIdentityProviderFn = func(clientID, providerID string) (*Client, error) {
			assert.Equal(t, cid, clientID)
			return &Client{
				AllowRegistration: true,
				ClientID:          99,
				TenantID:          tenantID,
				Status:            shared.StatusActive,
				Domain:            &domain,
				Identifier:        &identifier,
				IdentityProvider: &IdentityProvider{
					IdentityProviderID: 7,
					Identifier:         pid,
					TenantID:           tenantID,
					Tenant:             &Tenant{TenantID: tenantID},
				},
			}, nil
		}
		m.user.createFn = func(u *User) (*User, error) {
			u.UserID = 1001
			u.UserUUID = uuid.New()
			return u, nil
		}
		m.userIdentity.createFn = func(ui *UserIdentity) (*UserIdentity, error) {
			assert.Equal(t, tenantID, ui.TenantID)
			// Identities are keyed on the identity provider, not the client.
			assert.Equal(t, int64(7), ui.IdentityProviderID)
			return ui, nil
		}
		m.role.findByNameAndTenantIDFn = func(name string, gotTenantID int64) (*Role, error) {
			assert.Equal(t, shared.RoleRegistered, name)
			assert.Equal(t, tenantID, gotTenantID)
			return &Role{RoleID: registeredRoleID, TenantID: gotTenantID, Name: name}, nil
		}
		m.userRole.createFn = func(ur *UserRole) (*UserRole, error) {
			assert.Equal(t, int64(1001), ur.UserID)
			assert.Equal(t, registeredRoleID, ur.RoleID)
			return ur, nil
		}
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})

		resp, err := svc.RegisterPublic(context.Background(), "tenant-user", "Tenant User", "vault-crimson-ledger-92", nil, nil, &cid, nil, "")
		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.NotEmpty(t, resp.AccessToken)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// ---------------------------------------------------------------------------
// Register (internal)
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// RegisterInvitePublic
// ---------------------------------------------------------------------------

func TestRegisterService_RegisterInvitePublic(t *testing.T) {
	validInvite := func() *Invite {
		future := time.Now().Add(time.Hour)
		return &Invite{
			InviteUUID:   uuid.New(),
			TenantID:     1,
			InvitedEmail: "invite@test.com",
			Status:       shared.StatusPending,
			ExpiresAt:    &future,
		}
	}

	t.Run("client repo error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		m := defaultRegPublicMocks()
		m.client.findByClientIDAndIdentityProviderFn = func(_, _ string) (*Client, error) {
			return nil, errors.New("db error")
		}
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
		resp, err := svc.RegisterInvitePublic(context.Background(), "u", "vault-crimson-ledger-92", "c", "", "token")
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("invite tenant must match client tenant", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		m := defaultRegPublicMocks()
		m.invite.findByTokenFn = func(string) (*Invite, error) {
			invite := validInvite()
			invite.TenantID = 99
			return invite, nil
		}
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
		resp, err := svc.RegisterInvitePublic(context.Background(), "u", "vault-crimson-ledger-92", "c", "", "token")
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "does not belong")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("client nil or inactive", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		m := defaultRegPublicMocks()
		m.client.findByClientIDAndIdentityProviderFn = func(_, _ string) (*Client, error) {
			return nil, nil
		}
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
		resp, err := svc.RegisterInvitePublic(context.Background(), "u", "vault-crimson-ledger-92", "c", "", "token")
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "invalid or inactive auth client")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("identity provider lookup error", func(t *testing.T) {
		// The old identity provider lookup is no longer a separate code path.
		// resolveClient derives the tenant from the client's preloaded
		// IdentityProvider.  The test now verifies that a client without
		// an identity provider fails with a tenant resolution error.
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		m := defaultRegPublicMocks()
		m.client.findByClientIDAndIdentityProviderFn = func(_, _ string) (*Client, error) {
			domain := "example.com"
			return &Client{
				AllowRegistration: true,
				ClientID:          1,
				Status:            shared.StatusActive,
				Domain:            &domain,
			}, nil
		}
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
		resp, err := svc.RegisterInvitePublic(context.Background(), "u", "vault-crimson-ledger-92", "c", "", "token")
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "auth client tenant could not be resolved")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("identity provider not found", func(t *testing.T) {
		// Same as above: tenant is now derived from the resolved client.
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		m := defaultRegPublicMocks()
		m.client.findByClientIDAndIdentityProviderFn = func(_, _ string) (*Client, error) {
			return nil, nil
		}
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
		resp, err := svc.RegisterInvitePublic(context.Background(), "u", "vault-crimson-ledger-92", "c", "", "token")
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "invalid or inactive auth client")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("invite FindByToken error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		m := defaultRegPublicMocks()
		m.invite.findByTokenFn = func(_ string) (*Invite, error) {
			return nil, errors.New("db error")
		}
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
		resp, err := svc.RegisterInvitePublic(context.Background(), "u", "vault-crimson-ledger-92", "c", "", "token")
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "invalid invite token")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("invite nil", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		m := defaultRegPublicMocks()
		m.invite.findByTokenFn = func(_ string) (*Invite, error) {
			return nil, nil
		}
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
		resp, err := svc.RegisterInvitePublic(context.Background(), "u", "vault-crimson-ledger-92", "c", "", "token")
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "invite not found")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("invite not pending", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		m := defaultRegPublicMocks()
		m.invite.findByTokenFn = func(_ string) (*Invite, error) {
			return &Invite{Status: "accepted"}, nil
		}
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
		resp, err := svc.RegisterInvitePublic(context.Background(), "u", "vault-crimson-ledger-92", "c", "", "token")
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "invite has already been used or is no longer valid")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("invite expired", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		m := defaultRegPublicMocks()
		past := time.Now().Add(-time.Hour)
		m.invite.findByTokenFn = func(_ string) (*Invite, error) {
			return &Invite{Status: shared.StatusPending, ExpiresAt: &past}, nil
		}
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
		resp, err := svc.RegisterInvitePublic(context.Background(), "u", "vault-crimson-ledger-92", "c", "", "token")
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "invite has expired")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("username lookup error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		m := defaultRegPublicMocks()
		m.invite.findByTokenFn = func(_ string) (*Invite, error) { return validInvite(), nil }
		m.user.findByUsernameFn = func(_ string) (*User, error) {
			return nil, errors.New("db error")
		}
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
		resp, err := svc.RegisterInvitePublic(context.Background(), "u", "vault-crimson-ledger-92", "c", "", "token")
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("username already taken", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		m := defaultRegPublicMocks()
		m.invite.findByTokenFn = func(_ string) (*Invite, error) { return validInvite(), nil }
		m.user.findByUsernameFn = func(_ string) (*User, error) {
			return &User{UserID: 99}, nil
		}
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
		resp, err := svc.RegisterInvitePublic(context.Background(), "u", "vault-crimson-ledger-92", "c", "", "token")
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "username already taken")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("email lookup error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		m := defaultRegPublicMocks()
		m.invite.findByTokenFn = func(_ string) (*Invite, error) { return validInvite(), nil }
		m.user.findByEmailFn = func(_ string) (*User, error) {
			return nil, errors.New("db error")
		}
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
		resp, err := svc.RegisterInvitePublic(context.Background(), "u", "vault-crimson-ledger-92", "c", "", "token")
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("invited email already registered", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		m := defaultRegPublicMocks()
		m.invite.findByTokenFn = func(_ string) (*Invite, error) { return validInvite(), nil }
		m.user.findByEmailFn = func(_ string) (*User, error) {
			return &User{UserID: 99}, nil
		}
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
		resp, err := svc.RegisterInvitePublic(context.Background(), "u", "vault-crimson-ledger-92", "c", "", "token")
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "invited email already registered")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("user create error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		m := defaultRegPublicMocks()
		m.invite.findByTokenFn = func(_ string) (*Invite, error) { return validInvite(), nil }
		m.user.createFn = func(_ *User) (*User, error) {
			return nil, errors.New("create error")
		}
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
		resp, err := svc.RegisterInvitePublic(context.Background(), "u", "vault-crimson-ledger-92", "c", "", "token")
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("user identity create error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		m := defaultRegPublicMocks()
		m.invite.findByTokenFn = func(_ string) (*Invite, error) { return validInvite(), nil }
		m.userIdentity.createFn = func(_ *UserIdentity) (*UserIdentity, error) {
			return nil, errors.New("identity error")
		}
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
		resp, err := svc.RegisterInvitePublic(context.Background(), "u", "vault-crimson-ledger-92", "c", "", "token")
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
	t.Run("findDefaultRole error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		m := defaultRegPublicMocks()
		m.invite.findByTokenFn = func(_ string) (*Invite, error) { return validInvite(), nil }
		m.role.findPaginatedFn = func(_ RoleRepositoryGetFilter) (*PaginationResult[Role], error) {
			return nil, errors.New("role error")
		}
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
		resp, err := svc.RegisterInvitePublic(context.Background(), "u", "vault-crimson-ledger-92", "c", "", "token")
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("default user role create error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		m := defaultRegPublicMocks()
		m.invite.findByTokenFn = func(_ string) (*Invite, error) { return validInvite(), nil }
		m.userRole.createFn = func(_ *UserRole) (*UserRole, error) {
			return nil, errors.New("role assign error")
		}
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
		resp, err := svc.RegisterInvitePublic(context.Background(), "u", "vault-crimson-ledger-92", "c", "", "token")
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("MarkAsUsed error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		m := defaultRegPublicMocks()
		m.invite.findByTokenFn = func(_ string) (*Invite, error) { return validInvite(), nil }
		m.invite.markAsUsedFn = func(_ uuid.UUID) error {
			return errors.New("mark error")
		}
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
		resp, err := svc.RegisterInvitePublic(context.Background(), "u", "vault-crimson-ledger-92", "c", "", "token")
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("generateTokenResponse error", func(t *testing.T) {
		jwt.ResetJWTKeys()
		defer initTestJWTKeysService(t)

		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectExec("INSERT INTO user_mfa_emails").WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectCommit()
		m := defaultRegPublicMocks()
		m.invite.findByTokenFn = func(_ string) (*Invite, error) { return validInvite(), nil }
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
		resp, err := svc.RegisterInvitePublic(context.Background(), "u", "vault-crimson-ledger-92", "c", "", "token")
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("tx commits", func(t *testing.T) {
		initTestJWTKeysService(t)
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectExec("INSERT INTO user_mfa_emails").WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectCommit()
		m := defaultRegPublicMocks()
		m.invite.findByTokenFn = func(_ string) (*Invite, error) { return validInvite(), nil }
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
		resp, err := svc.RegisterInvitePublic(context.Background(), "u", "vault-crimson-ledger-92", "c", "", "token")
		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.NotEmpty(t, resp.AccessToken)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	// AUN-023: the invitation form sends no username (the email is the invite's);
	// the server derives one, and a username with "@" is a validation answer,
	// never a database check violation answered as 500.
	t.Run("username is derived from the invited email", func(t *testing.T) {
		initTestJWTKeysService(t)
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectExec("INSERT INTO user_mfa_emails").WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectCommit()
		m := defaultRegPublicMocks()
		m.invite.findByTokenFn = func(_ string) (*Invite, error) { return validInvite(), nil }
		var got string
		m.user.createFn = func(u *User) (*User, error) { got = u.Username; u.UserID = 1; u.UserUUID = uuid.New(); return u, nil }
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
		resp, err := svc.RegisterInvitePublic(context.Background(), "", "vault-crimson-ledger-92", "c", "", "token")
		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, "invite", got)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("derived username lookup failure", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		m := defaultRegPublicMocks()
		m.invite.findByTokenFn = func(_ string) (*Invite, error) { return validInvite(), nil }
		m.user.findByUsernameFn = func(string) (*User, error) { return nil, errors.New("db down") }
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
		_, err := svc.RegisterInvitePublic(context.Background(), "", "vault-crimson-ledger-92", "c", "", "token")
		require.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("somebody else's email as the username is a validation error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		m := defaultRegPublicMocks()
		m.invite.findByTokenFn = func(_ string) (*Invite, error) { return validInvite(), nil }
		created := 0
		m.user.createFn = func(u *User) (*User, error) { created++; return u, nil }
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
		_, err := svc.RegisterInvitePublic(context.Background(), "other@test.com", "vault-crimson-ledger-92", "c", "", "token")
		var valErr *apperror.ValidationError
		require.ErrorAs(t, err, &valErr, "must not surface as an internal error")
		assert.Zero(t, created)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	// MTN-006: a membership invite makes the new tenant-local account a member
	// of the invite's tenant in the registration transaction; a failed join
	// rolls the account back.
	t.Run("membership invite joins the tenant", func(t *testing.T) {
		initTestJWTKeysService(t)
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectExec("INSERT INTO user_mfa_emails").WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectCommit()
		m := defaultRegPublicMocks()
		owner := shared.TenantRoleOwner
		m.invite.findByTokenFn = func(_ string) (*Invite, error) {
			i := validInvite()
			i.MemberRole = &owner
			return i, nil
		}
		joiner := &recordingJoiner{}
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{}, WithTenantMembershipJoiner(joiner))
		_, err := svc.RegisterInvitePublic(context.Background(), "u", "vault-crimson-ledger-92", "c", "", "token")
		require.NoError(t, err)
		assert.Equal(t, []string{"1:owner"}, joiner.joined)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	// AUN-034: a factor the tenant forbids is never enrolled for the invited
	// account; one that cannot be stored rolls the account back.
	t.Run("a tenant without email codes gets no email factor", func(t *testing.T) {
		initTestJWTKeysService(t)
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		m := defaultRegPublicMocks()
		m.invite.findByTokenFn = func(_ string) (*Invite, error) { return validInvite(), nil }
		settings := &mockSecuritySettingRepo{findDefaultByTenantIDFn: func(int64) (*secpolicy.SecuritySetting, error) {
			return &secpolicy.SecuritySetting{MFAConfig: datatypes.JSON(`{"allow_email_otp":false,"allowed_methods":["totp","webauthn"]}`)}, nil
		}}
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, settings, nil, nil, jwt.Minter{})
		_, err := svc.RegisterInvitePublic(context.Background(), "u", "vault-crimson-ledger-92", "c", "", "token")
		require.NoError(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("an email factor that cannot be stored rolls back", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectExec("INSERT INTO user_mfa_emails").WillReturnError(errors.New("db down"))
		mock.ExpectRollback()
		m := defaultRegPublicMocks()
		m.invite.findByTokenFn = func(_ string) (*Invite, error) { return validInvite(), nil }
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
		_, err := svc.RegisterInvitePublic(context.Background(), "u", "vault-crimson-ledger-92", "c", "", "token")
		require.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("membership join error rolls back", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		m := defaultRegPublicMocks()
		member := shared.TenantRoleMember
		m.invite.findByTokenFn = func(_ string) (*Invite, error) {
			i := validInvite()
			i.MemberRole = &member
			return i, nil
		}
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{}, WithTenantMembershipJoiner(&recordingJoiner{err: errors.New("owner exists")}))
		_, err := svc.RegisterInvitePublic(context.Background(), "u", "vault-crimson-ledger-92", "c", "", "token")
		require.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

type recordingJoiner struct {
	joined []string
	err    error
}

func (r *recordingJoiner) JoinByInvite(_ context.Context, tenantID, _ int64, role string) error {
	r.joined = append(r.joined, fmt.Sprintf("%d:%s", tenantID, role))
	return r.err
}

// ---------------------------------------------------------------------------
// TestRegisterInvitePublic_PasswordPolicyValidationTight
// ---------------------------------------------------------------------------

func TestRegisterInvitePublic_PasswordPolicyValidationTight(t *testing.T) {
	validInvite := func() *Invite {
		future := time.Now().Add(time.Hour)
		return &Invite{
			InviteUUID:   uuid.New(),
			TenantID:     1,
			InvitedEmail: "invite@test.com",
			Status:       shared.StatusPending,
			ExpiresAt:    &future,
		}
	}

	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectRollback()
	m := defaultRegPublicMocks()
	m.invite.findByTokenFn = func(_ string) (*Invite, error) { return validInvite(), nil }
	svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
		m.userIdentity, m.role, m.invite, nil, nil, nil, jwt.Minter{})
	resp, err := svc.RegisterInvitePublic(context.Background(), "u", "weak", "c", "", "token")
	require.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "password must be at least")
	assert.NoError(t, mock.ExpectationsWereMet())
}

// ---------------------------------------------------------------------------
// generateTokenResponse (tested directly)
// ---------------------------------------------------------------------------
// generateTokenResponse (tested directly)
// ---------------------------------------------------------------------------

func TestRegisterService_GenerateTokenResponse(t *testing.T) {
	domain := "example.com"
	identifier := "test-client"
	client := &Client{
		AllowRegistration: true,
		ClientID:          1,
		TenantID:          1,
		Domain:            &domain,
		Identifier:        &identifier,
		IdentityProvider: &IdentityProvider{
			IdentityProviderID: 2,
			Identifier:         "test-provider",
		},
	}

	t.Run("GenerateAccessToken error", func(t *testing.T) {
		jwt.ResetJWTKeys()
		defer initTestJWTKeysService(t)

		svc := &registerService{minter: jwt.Minter{}}
		resp, err := svc.generateTokenResponse(context.Background(), "sub", &User{}, client)
		require.Error(t, err)
		assert.Nil(t, resp)
	})

	t.Run("success", func(t *testing.T) {
		initTestJWTKeysService(t)

		svc := &registerService{minter: jwt.Minter{}}
		resp, err := svc.generateTokenResponse(context.Background(), "sub", &User{
			Email:           "test@example.com",
			IsEmailVerified: true,
			Phone:           "+1234567890",
			IsPhoneVerified: true,
		}, client)
		require.NoError(t, err)
		require.NotNil(t, resp)
		assert.NotEmpty(t, resp.AccessToken)
		assert.NotEmpty(t, resp.IDToken)
		assert.NotEmpty(t, resp.RefreshToken)
		assert.Equal(t, "Bearer", resp.TokenType)
		assert.Equal(t, int64(900), resp.ExpiresIn)
	})

}

// ---------------------------------------------------------------------------
// registrationFlowByName
//
// This is the highest-privilege unauthenticated path in the service: the flow it
// resolves decides which roles a brand-new user is granted. Every rejection
// branch gets its own sub-test.
// ---------------------------------------------------------------------------

func TestRegisterService_RegistrationFlowByIdentifier(t *testing.T) {
	const (
		clientID = int64(1)
		tenantID = int64(7)
	)

	activeFlow := func() *RegistrationFlow {
		return &RegistrationFlow{
			RegistrationFlowID: 3,
			TenantID:           tenantID,
			ClientID:           clientID,
			Status:             shared.StatusActive,
		}
	}

	t.Run("empty identifier resolves to no flow", func(t *testing.T) {
		repo := &registrationFlowRepoStub{flow: activeFlow()}
		svc := &registerService{registrationFlowRoleRepo: repo}
		flow, err := svc.registrationFlowByName(context.Background(), clientID, tenantID, "")
		require.NoError(t, err)
		assert.Nil(t, flow)
		assert.Zero(t, repo.findByNameCalls, "no lookup for an absent selector")
	})

	t.Run("whitespace-only identifier resolves to no flow", func(t *testing.T) {
		repo := &registrationFlowRepoStub{flow: activeFlow()}
		svc := &registerService{registrationFlowRoleRepo: repo}
		flow, err := svc.registrationFlowByName(context.Background(), clientID, tenantID, "   ")
		require.NoError(t, err)
		assert.Nil(t, flow)
		assert.Zero(t, repo.findByNameCalls)
	})

	t.Run("missing repository is an internal error", func(t *testing.T) {
		svc := &registerService{}
		flow, err := svc.registrationFlowByName(context.Background(), clientID, tenantID, "partner-signup-abcd")
		require.Error(t, err)
		assert.Nil(t, flow)
		assert.Contains(t, err.Error(), "registration flow repository is unavailable")
	})

	t.Run("lookup is scoped by identifier, client and tenant", func(t *testing.T) {
		repo := &registrationFlowRepoStub{flow: activeFlow()}
		svc := &registerService{registrationFlowRoleRepo: repo}
		flow, err := svc.registrationFlowByName(context.Background(), clientID, tenantID, "  partner-signup-abcd  ")
		require.NoError(t, err)
		require.NotNil(t, flow)
		assert.Equal(t, "partner-signup-abcd", repo.gotName, "the selector is trimmed")
		assert.Equal(t, clientID, repo.gotClientID)
		assert.Equal(t, tenantID, repo.gotTenantID)
	})

	t.Run("repository error is an internal error", func(t *testing.T) {
		repo := &registrationFlowRepoStub{flowErr: errors.New("db error")}
		svc := &registerService{registrationFlowRoleRepo: repo}
		flow, err := svc.registrationFlowByName(context.Background(), clientID, tenantID, "partner-signup-abcd")
		require.Error(t, err)
		assert.Nil(t, flow)
		assert.Contains(t, err.Error(), "failed to load registration flow")
	})

	t.Run("unknown identifier is not found", func(t *testing.T) {
		repo := &registrationFlowRepoStub{flow: nil}
		svc := &registerService{registrationFlowRoleRepo: repo}
		flow, err := svc.registrationFlowByName(context.Background(), clientID, tenantID, "nope")
		require.Error(t, err)
		assert.Nil(t, flow)
		assert.Contains(t, err.Error(), "registration flow not found for this client")
	})

	// Belt and braces: even if a repository ever returned a cross-tenant row, the
	// service re-checks the tenant before trusting the flow's role grants.
	t.Run("cross-tenant flow is not found", func(t *testing.T) {
		f := activeFlow()
		f.TenantID = 999
		repo := &registrationFlowRepoStub{flow: f}
		svc := &registerService{registrationFlowRoleRepo: repo}
		flow, err := svc.registrationFlowByName(context.Background(), clientID, tenantID, "partner-signup-abcd")
		require.Error(t, err)
		assert.Nil(t, flow)
		assert.Contains(t, err.Error(), "registration flow not found for this client")
	})

	// System flows (e.g. owner onboarding, which grants super-admin) are
	// invite-only by construction: an invite binds its flow by internal id, so a
	// self-service link must never redeem one. Reported as not-found so the
	// endpoint does not confirm that a system flow exists.
	t.Run("system flow is not found (invite-only)", func(t *testing.T) {
		f := activeFlow()
		f.IsSystem = true
		repo := &registrationFlowRepoStub{flow: f}
		svc := &registerService{registrationFlowRoleRepo: repo}
		flow, err := svc.registrationFlowByName(context.Background(), clientID, tenantID, "owner-onboarding-abcd")
		require.Error(t, err)
		assert.Nil(t, flow)
		assert.Contains(t, err.Error(), "registration flow not found for this client")
		assert.NotContains(t, err.Error(), "inactive", "must not disclose why")
	})

	// A system flow that is ALSO inactive still reports not-found, never
	// "inactive" — the system check runs first on purpose.
	t.Run("inactive system flow still reports not found", func(t *testing.T) {
		f := activeFlow()
		f.IsSystem = true
		f.Status = shared.StatusInactive
		repo := &registrationFlowRepoStub{flow: f}
		svc := &registerService{registrationFlowRoleRepo: repo}
		flow, err := svc.registrationFlowByName(context.Background(), clientID, tenantID, "owner-onboarding-abcd")
		require.Error(t, err)
		assert.Nil(t, flow)
		assert.Contains(t, err.Error(), "registration flow not found for this client")
	})

	// Status is the operator's kill switch for a published link, so "exists but
	// disabled" must be indistinguishable from "unknown" — otherwise whoever holds
	// a leaked link can poll until the switch is lifted, and flow names (which are
	// deliberately guessable) become enumerable.
	t.Run("inactive flow is reported as not found, not as forbidden", func(t *testing.T) {
		f := activeFlow()
		f.Status = shared.StatusInactive
		repo := &registrationFlowRepoStub{flow: f}
		svc := &registerService{registrationFlowRoleRepo: repo}
		flow, err := svc.registrationFlowByName(context.Background(), clientID, tenantID, "partner-signup-abcd")
		require.Error(t, err)
		assert.Nil(t, flow)
		assert.Contains(t, err.Error(), "registration flow not found for this client")
		assert.NotContains(t, err.Error(), "inactive", "must not disclose that the flow exists")
	})

	t.Run("active tenant-owned non-system flow resolves", func(t *testing.T) {
		f := activeFlow()
		f.VerificationRequired = true
		f.RequiredFields = datatypes.JSON([]byte(`["email"]`))
		repo := &registrationFlowRepoStub{flow: f}
		svc := &registerService{registrationFlowRoleRepo: repo}
		flow, err := svc.registrationFlowByName(context.Background(), clientID, tenantID, "partner-signup-abcd")
		require.NoError(t, err)
		require.NotNil(t, flow)
		assert.Equal(t, int64(3), flow.RegistrationFlowID)
		assert.True(t, flow.VerificationRequired)
		assert.Equal(t, 1, repo.findByNameCalls)
	})
}

// validateInviteRegistrationFlow is the invite counterpart: it binds by internal
// id, so system flows ARE allowed here — that asymmetry is the whole point of
// making system flows invite-only.
func TestRegisterService_ValidateInviteRegistrationFlow(t *testing.T) {
	invite := func() *Invite {
		flowID := int64(3)
		return &Invite{TenantID: 7, RegistrationFlowID: &flowID}
	}

	t.Run("invite without a flow resolves to none", func(t *testing.T) {
		svc := &registerService{registrationFlowRoleRepo: &registrationFlowRepoStub{}}
		flow, err := svc.validateInviteRegistrationFlow(context.Background(), &Invite{TenantID: 7})
		require.NoError(t, err)
		assert.Nil(t, flow)
	})

	t.Run("nil invite resolves to none", func(t *testing.T) {
		svc := &registerService{registrationFlowRoleRepo: &registrationFlowRepoStub{}}
		flow, err := svc.validateInviteRegistrationFlow(context.Background(), nil)
		require.NoError(t, err)
		assert.Nil(t, flow)
	})

	t.Run("missing repository is an internal error", func(t *testing.T) {
		svc := &registerService{}
		_, err := svc.validateInviteRegistrationFlow(context.Background(), invite())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "registration flow repository is unavailable")
	})

	t.Run("repository error is an internal error", func(t *testing.T) {
		svc := &registerService{registrationFlowRoleRepo: &registrationFlowRepoStub{flowErr: errors.New("db")}}
		_, err := svc.validateInviteRegistrationFlow(context.Background(), invite())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to load invite registration flow")
	})

	t.Run("unknown flow is unauthorized", func(t *testing.T) {
		svc := &registerService{registrationFlowRoleRepo: &registrationFlowRepoStub{flow: nil}}
		_, err := svc.validateInviteRegistrationFlow(context.Background(), invite())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invite registration flow is invalid")
	})

	t.Run("cross-tenant flow is unauthorized", func(t *testing.T) {
		svc := &registerService{registrationFlowRoleRepo: &registrationFlowRepoStub{
			flow: &RegistrationFlow{RegistrationFlowID: 3, TenantID: 999, Status: shared.StatusActive},
		}}
		_, err := svc.validateInviteRegistrationFlow(context.Background(), invite())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invite registration flow is invalid")
	})

	t.Run("inactive flow is unauthorized", func(t *testing.T) {
		svc := &registerService{registrationFlowRoleRepo: &registrationFlowRepoStub{
			flow: &RegistrationFlow{RegistrationFlowID: 3, TenantID: 7, Status: shared.StatusInactive},
		}}
		_, err := svc.validateInviteRegistrationFlow(context.Background(), invite())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invite registration flow is inactive")
	})

	t.Run("system flow is accepted on the invite path", func(t *testing.T) {
		svc := &registerService{registrationFlowRoleRepo: &registrationFlowRepoStub{
			flow: &RegistrationFlow{RegistrationFlowID: 3, TenantID: 7, Status: shared.StatusActive, IsSystem: true},
		}}
		flow, err := svc.validateInviteRegistrationFlow(context.Background(), invite())
		require.NoError(t, err)
		require.NotNil(t, flow)
		assert.True(t, flow.IsSystem)
	})
}

// assignRegistrationFlowRoles grants the flow's extra roles on top of the
// tenant default. The default is skipped (already granted), roles the user
// already holds are skipped (idempotent), and any repository failure aborts.
func TestAssignRegistrationFlowRoles_Branches(t *testing.T) {
	flow := &RegistrationFlow{RegistrationFlowID: 3}

	t.Run("nil flow is a no-op", func(t *testing.T) {
		repo := &registrationFlowRepoStub{roleIDs: []int64{20}}
		svc := &registerService{registrationFlowRoleRepo: repo}
		created := 0
		userRoles := &mockUserRoleRepo{
			createFn: func(r *UserRole) (*UserRole, error) { created++; return r, nil },
		}
		require.NoError(t, svc.assignRegistrationFlowRoles(context.Background(), userRoles, 7, 10, nil))
		assert.Zero(t, created)
	})

	t.Run("missing repository is a no-op", func(t *testing.T) {
		svc := &registerService{}
		created := 0
		userRoles := &mockUserRoleRepo{
			createFn: func(r *UserRole) (*UserRole, error) { created++; return r, nil },
		}
		require.NoError(t, svc.assignRegistrationFlowRoles(context.Background(), userRoles, 7, 10, flow))
		assert.Zero(t, created)
	})

	t.Run("role id lookup error aborts", func(t *testing.T) {
		repo := &registrationFlowRepoStub{roleErr: errors.New("role ids err")}
		svc := &registerService{registrationFlowRoleRepo: repo}
		err := svc.assignRegistrationFlowRoles(context.Background(), &mockUserRoleRepo{}, 7, 10, flow)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "role ids err")
	})

	t.Run("existing-grant lookup error aborts", func(t *testing.T) {
		repo := &registrationFlowRepoStub{roleIDs: []int64{20}}
		svc := &registerService{registrationFlowRoleRepo: repo}
		created := 0
		userRoles := &mockUserRoleRepo{
			findByUserIDAndRoleIDFn: func(int64, int64) (*UserRole, error) { return nil, errors.New("lookup err") },
			createFn:                func(r *UserRole) (*UserRole, error) { created++; return r, nil },
		}
		err := svc.assignRegistrationFlowRoles(context.Background(), userRoles, 7, 10, flow)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "lookup err")
		assert.Zero(t, created)
	})

	t.Run("role the user already holds is not granted twice", func(t *testing.T) {
		repo := &registrationFlowRepoStub{roleIDs: []int64{20}}
		svc := &registerService{registrationFlowRoleRepo: repo}
		created := 0
		userRoles := &mockUserRoleRepo{
			findByUserIDAndRoleIDFn: func(userID, roleID int64) (*UserRole, error) {
				return &UserRole{UserID: userID, RoleID: roleID}, nil
			},
			createFn: func(r *UserRole) (*UserRole, error) { created++; return r, nil },
		}
		require.NoError(t, svc.assignRegistrationFlowRoles(context.Background(), userRoles, 7, 10, flow))
		assert.Zero(t, created)
	})

	t.Run("grant creation error aborts", func(t *testing.T) {
		repo := &registrationFlowRepoStub{roleIDs: []int64{20}}
		svc := &registerService{registrationFlowRoleRepo: repo}
		userRoles := &mockUserRoleRepo{
			findByUserIDAndRoleIDFn: func(int64, int64) (*UserRole, error) { return nil, nil },
			createFn:                func(*UserRole) (*UserRole, error) { return nil, errors.New("grant err") },
		}
		err := svc.assignRegistrationFlowRoles(context.Background(), userRoles, 7, 10, flow)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "grant err")
	})

	t.Run("the tenant default role is skipped", func(t *testing.T) {
		repo := &registrationFlowRepoStub{roleIDs: []int64{10}}
		svc := &registerService{registrationFlowRoleRepo: repo}
		lookups, created := 0, 0
		userRoles := &mockUserRoleRepo{
			findByUserIDAndRoleIDFn: func(int64, int64) (*UserRole, error) { lookups++; return nil, nil },
			createFn:                func(r *UserRole) (*UserRole, error) { created++; return r, nil },
		}
		require.NoError(t, svc.assignRegistrationFlowRoles(context.Background(), userRoles, 7, 10, flow))
		assert.Zero(t, lookups, "the default role is never re-examined")
		assert.Zero(t, created)
	})
}

func TestParseRequiredRegistrationFields(t *testing.T) {
	t.Run("empty json yields no fields", func(t *testing.T) {
		fields, err := parseRequiredRegistrationFields(nil)
		require.NoError(t, err)
		assert.Nil(t, fields)
	})

	t.Run("empty array yields no fields", func(t *testing.T) {
		fields, err := parseRequiredRegistrationFields(datatypes.JSON([]byte(`[]`)))
		require.NoError(t, err)
		assert.Empty(t, fields)
	})

	t.Run("string array is parsed", func(t *testing.T) {
		fields, err := parseRequiredRegistrationFields(datatypes.JSON([]byte(`["email","phone"]`)))
		require.NoError(t, err)
		assert.Equal(t, []string{"email", "phone"}, fields)
	})

	t.Run("non-array json is a validation error", func(t *testing.T) {
		_, err := parseRequiredRegistrationFields(datatypes.JSON([]byte(`{"email":true}`)))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "required_fields must be a JSON string array")
	})
}

// enforceRegistrationAbuseControls — the signup CAPTCHA gate.
//
// CAPTCHA is deferred and has no client-side half (no first-party signup form
// sends a captcha_token), yet tenants carry a persisted captcha_on_signup=true
// that lowering the seeded default does not clear — migrations are create-only,
// so nothing backfills those rows. These pin both halves of the contract: a
// deployment with no CAPTCHA provider must keep registering users, and a
// deployment that HAS one must reject anything short of an explicit provider
// pass. Previously nothing was asserted here at all and the "keeps registering
// users" half held only by accident, through security.VerifyCaptcha's silent
// no-op when CAPTCHA_SECRET is unset.
func TestEnforceRegistrationAbuseControls_Captcha(t *testing.T) {
	// Rate limiting is a separate control; zero keeps these on the captcha branch.
	captchaPolicy := func() *secpolicy.RegistrationPolicy {
		return &secpolicy.RegistrationPolicy{CaptchaOnSignup: true, RegistrationRateLimitPerIPPerHour: 0}
	}

	t.Run("policy on but no provider configured lets registration through", func(t *testing.T) {
		restore := captchaProviderConfigured
		captchaProviderConfigured = func() bool { return false }
		t.Cleanup(func() { captchaProviderConfigured = restore })

		require.NoError(t, enforceRegistrationAbuseControls(context.Background(), 1, captchaPolicy()))
	})

	// The "no provider" decision must be taken HERE, not inside the shared
	// verifier. security.VerifyCaptcha still returns nil for an unset
	// CAPTCHA_SECRET, and that fail-open is scheduled for removal; if this path
	// leaned on it, the removal would turn every signup on a CAPTCHA-flagged
	// tenant into a rejection. Asserting the verifier is never invoked makes the
	// independence structural rather than incidental.
	t.Run("no provider configured never reaches the shared verifier", func(t *testing.T) {
		restoreConfigured := captchaProviderConfigured
		captchaProviderConfigured = func() bool { return false }
		t.Cleanup(func() { captchaProviderConfigured = restoreConfigured })

		verifierCalled := false
		restoreVerify := secVerifyCaptcha
		secVerifyCaptcha = func(context.Context, string, string) error {
			verifierCalled = true
			return nil
		}
		t.Cleanup(func() { secVerifyCaptcha = restoreVerify })

		require.NoError(t, enforceRegistrationAbuseControls(context.Background(), 1, captchaPolicy()))
		assert.False(t, verifierCalled, "captchaProviderConfigured must be the only place the 'no provider' decision is taken")
	})

	// A verifier that denies must deny even if it denies by returning a bare
	// error: the branch translates every verifier failure into a rejection, so a
	// stricter security.VerifyCaptcha (one that errors instead of no-opping)
	// cannot accidentally become a pass here.
	t.Run("provider configured propagates a verifier denial as a rejection", func(t *testing.T) {
		restoreConfigured := captchaProviderConfigured
		captchaProviderConfigured = func() bool { return true }
		t.Cleanup(func() { captchaProviderConfigured = restoreConfigured })

		restoreVerify := secVerifyCaptcha
		secVerifyCaptcha = func(context.Context, string, string) error {
			return errors.New("captcha provider is not configured")
		}
		t.Cleanup(func() { secVerifyCaptcha = restoreVerify })

		err := enforceRegistrationAbuseControls(context.Background(), 1, captchaPolicy())

		require.Error(t, err)
		assert.Contains(t, err.Error(), "captcha verification failed")
	})

	// The token the signup handler put on the context is what gets verified —
	// without this the gate could "pass" by always verifying an empty token.
	t.Run("provider configured forwards the request token and client IP", func(t *testing.T) {
		restoreConfigured := captchaProviderConfigured
		captchaProviderConfigured = func() bool { return true }
		t.Cleanup(func() { captchaProviderConfigured = restoreConfigured })

		var gotToken string
		restoreVerify := secVerifyCaptcha
		secVerifyCaptcha = func(_ context.Context, token, _ string) error {
			gotToken = token
			return nil
		}
		t.Cleanup(func() { secVerifyCaptcha = restoreVerify })

		ctx := contextWithRegistrationCaptchaToken(context.Background(), "token-from-widget")
		require.NoError(t, enforceRegistrationAbuseControls(ctx, 1, captchaPolicy()))
		assert.Equal(t, "token-from-widget", gotToken)
	})

	t.Run("provider configured rejects a request carrying no captcha token", func(t *testing.T) {
		// A missing token must be decided locally, before the provider is dialled:
		// an absent token is unverifiable by definition, and asking the provider
		// about it would make the rejection depend on the provider being
		// reachable. Pointing CAPTCHA_VERIFY_URL at a server that fails the test
		// on contact pins that, and also keeps the test hermetic — with the URL
		// unset a regression here would reach the real provider from CI.
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			t.Error("the captcha provider must not be contacted for a request that carries no token")
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer srv.Close()
		t.Setenv("CAPTCHA_SECRET", "test-secret")
		t.Setenv("CAPTCHA_VERIFY_URL", srv.URL)

		err := enforceRegistrationAbuseControls(context.Background(), 1, captchaPolicy())

		require.Error(t, err)
		assert.Contains(t, err.Error(), "captcha verification failed")
	})

	t.Run("provider configured accepts a token the provider passes", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"success":true}`))
		}))
		defer srv.Close()
		t.Setenv("CAPTCHA_SECRET", "test-secret")
		t.Setenv("CAPTCHA_VERIFY_URL", srv.URL)

		ctx := contextWithRegistrationCaptchaToken(context.Background(), "token-from-widget")

		require.NoError(t, enforceRegistrationAbuseControls(ctx, 1, captchaPolicy()))
	})

	// An unreachable or erroring provider is not a pass: with CAPTCHA switched on
	// for real, "we could not check" must deny.
	t.Run("provider error rejects", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer srv.Close()
		t.Setenv("CAPTCHA_SECRET", "test-secret")
		t.Setenv("CAPTCHA_VERIFY_URL", srv.URL)

		ctx := contextWithRegistrationCaptchaToken(context.Background(), "token-from-widget")
		err := enforceRegistrationAbuseControls(ctx, 1, captchaPolicy())

		require.Error(t, err)
		assert.Contains(t, err.Error(), "captcha verification failed")
	})

	t.Run("provider rejection rejects", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"success":false,"error-codes":["invalid-input-response"]}`))
		}))
		defer srv.Close()
		t.Setenv("CAPTCHA_SECRET", "test-secret")
		t.Setenv("CAPTCHA_VERIFY_URL", srv.URL)

		ctx := contextWithRegistrationCaptchaToken(context.Background(), "stale-token")
		err := enforceRegistrationAbuseControls(ctx, 1, captchaPolicy())

		require.Error(t, err)
		assert.Contains(t, err.Error(), "captcha verification failed")
	})

	t.Run("captcha_on_signup off skips the check even with a provider configured", func(t *testing.T) {
		t.Setenv("CAPTCHA_SECRET", "test-secret")
		policy := captchaPolicy()
		policy.CaptchaOnSignup = false

		require.NoError(t, enforceRegistrationAbuseControls(context.Background(), 1, policy))
	})
}

// The same gate seen from the tenant's persisted security setting rather than a
// hand-built policy struct, because that is where the operational hazard lives:
// captcha_on_signup is seeded true, migrations are create-only so nothing
// backfills existing rows, and no first-party signup form emits a captcha_token.
// The moment a deployment sets CAPTCHA_SECRET, every tenant still carrying the
// persisted true loses 100% of self-service registration. That outcome is
// CORRECT — a policy that says "prove you are human" must not be satisfiable by
// sending nothing — so this pins it as intended behaviour rather than treating
// it as a bug to be softened. The escape hatch is the flag itself, which the
// second case pins: turning captcha_on_signup off restores registration. The
// unit-level cases above drive enforceRegistrationAbuseControls directly and so
// cannot catch a regression that stops the persisted tenant value from reaching
// the gate at all.
func TestRegisterPublic_CaptchaOnSignupFromTenantSetting(t *testing.T) {
	cid := "c"

	t.Run("persisted captcha_on_signup true with a provider configured rejects a tokenless signup", func(t *testing.T) {
		// Contacting the provider would be wrong (there is no token to verify) and
		// would make the test reach the network, so a hit here is a failure.
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			t.Error("the captcha provider must not be contacted for a signup that carries no token")
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer srv.Close()
		t.Setenv("CAPTCHA_SECRET", "test-secret")
		t.Setenv("CAPTCHA_VERIFY_URL", srv.URL)

		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		m := defaultRegPublicMocks()
		// A user must never be created by a request the gate rejects.
		m.user.createFn = func(*User) (*User, error) {
			t.Error("registration must not create a user after the captcha gate rejects")
			return nil, errors.New("unreachable")
		}
		secRepo := registrationPolicyRepo(`{"captcha_on_signup":true}`)
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, secRepo, nil, nil, jwt.Minter{})

		resp, err := svc.RegisterPublic(context.Background(), "u", "F", "vault-crimson-ledger-92", nil, nil, &cid, nil, "")

		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "captcha verification failed")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	// Clearing the tenant flag is the only supported way out of the state above,
	// so it has to actually work end to end — reaching the duplicate-username
	// check proves the request travelled past the captcha gate rather than being
	// rejected by it, even though a provider is configured and no token was sent.
	t.Run("persisted captcha_on_signup false lets a tokenless signup past the gate", func(t *testing.T) {
		t.Setenv("CAPTCHA_SECRET", "test-secret")

		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		m := defaultRegPublicMocks()
		m.user.findByUsernameFn = func(string) (*User, error) { return &User{UserID: 99}, nil }
		secRepo := registrationPolicyRepo(`{"captcha_on_signup":false}`)
		svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
			m.userIdentity, m.role, m.invite, secRepo, nil, nil, jwt.Minter{})

		resp, err := svc.RegisterPublic(context.Background(), "u", "F", "vault-crimson-ledger-92", nil, nil, &cid, nil, "")

		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "username already taken")
		assert.NotContains(t, err.Error(), "captcha")
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// Not enforcing a tenant's CAPTCHA policy is only defensible while the operator
// can see it happening, so the warning is the load-bearing half of that
// trade-off. It used to be a single process-wide sync.Once: the first affected
// tenant consumed it and every other tenant's unenforced policy was then silent
// for the life of the process. Deduplication is now per tenant.
func TestWarnCaptchaUnenforceable_OncePerTenant(t *testing.T) {
	var logged bytes.Buffer
	restore := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, &slog.HandlerOptions{Level: slog.LevelWarn})))
	t.Cleanup(func() { slog.SetDefault(restore) })

	// Tenant IDs unique to this test: the dedupe map is process-wide, so reusing
	// an ID another test already warned for would silently pass.
	const tenantA, tenantB int64 = 90001, 90002
	t.Cleanup(func() {
		warnedCaptchaUnenforceableTenants.Delete(tenantA)
		warnedCaptchaUnenforceableTenants.Delete(tenantB)
	})

	warnCaptchaUnenforceable(context.Background(), tenantA)
	warnCaptchaUnenforceable(context.Background(), tenantA)
	warnCaptchaUnenforceable(context.Background(), tenantB)

	assert.Equal(t, 1, strings.Count(logged.String(), "tenant_id=90001"))
	assert.Equal(t, 1, strings.Count(logged.String(), "tenant_id=90002"))
}

// AUN-007: when the policy leaves the new account pending (email verification
// required), registration issues no tokens and no session.
func TestRegisterService_RegisterPublic_PendingAccountGetsNoTokens(t *testing.T) {
	initTestJWTKeysService(t)
	cid := "c"
	email := "new@example.com"

	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectCommit()
	m := defaultRegPublicMocks()
	var status string
	m.user.createFn = func(u *User) (*User, error) {
		u.UserID, u.UserUUID, status = 1, uuid.New(), u.Status
		return u, nil
	}
	secRepo := registrationPolicyRepo(`{"require_email_verification":true}`)
	svc := NewRegistrationService(gormDB, m.client, nil, m.user, m.userRole, m.userToken,
		m.userIdentity, m.role, m.invite, secRepo, nil, nil, jwt.Minter{})
	resp, err := svc.RegisterPublic(context.Background(), "u", "Full Name", "vault-crimson-ledger-92", &email, nil, &cid, nil, "")
	require.NoError(t, err)
	assert.Equal(t, "pending", status)
	assert.True(t, resp.EmailVerificationRequired)
	assert.Empty(t, resp.AccessToken)
	assert.Empty(t, resp.IDToken)
	assert.Empty(t, resp.RefreshToken)
	assert.Nil(t, resp.SessionID)
	assert.NoError(t, mock.ExpectationsWereMet())
}

// TestRegisterService_HostedSessionClient: an invitation to a registration flow
// names the flow's (usually third-party) client, but the session the invitee is
// given belongs to the hosted login, whose token can read the account (C-INV-60).
func TestRegisterService_HostedSessionClient(t *testing.T) {
	tenant := &Tenant{TenantID: 7, Name: "acme"}
	app := &Client{ClientID: 1, TenantID: 7, Name: "rp", Status: shared.StatusActive, Tenant: tenant}
	hosted := &Client{ClientID: 2, TenantID: 7, Name: shared.SystemClientNameAuthIdentity, IsSystem: true, Status: shared.StatusActive, Tenant: tenant}
	lookup := func(found *Client, err error) ClientRepository {
		return &mockClientRepo{findSystemByTenantIdentifierNameFn: func(tenantName, name string) (*Client, error) {
			assert.Equal(t, "acme", tenantName)
			assert.Equal(t, shared.SystemClientNameAuthIdentity, name)
			return found, err
		}}
	}

	assert.Same(t, hosted, hostedSessionClient(context.Background(), lookup(hosted, nil), app), "an app's client is replaced by the hosted login")
	assert.Same(t, hosted, hostedSessionClient(context.Background(), nil, hosted), "the hosted login stays, with no lookup")
	assert.Same(t, app, hostedSessionClient(context.Background(), lookup(nil, nil), app), "no hosted client: the named one")
	assert.Same(t, app, hostedSessionClient(context.Background(), lookup(nil, errors.New("db down")), app), "a failed lookup keeps the named client")
	other := *hosted
	other.TenantID = 8
	assert.Same(t, app, hostedSessionClient(context.Background(), lookup(&other, nil), app), "another tenant's client is never used")
	inactive := *hosted
	inactive.Status = shared.StatusInactive
	assert.Same(t, app, hostedSessionClient(context.Background(), lookup(&inactive, nil), app), "an inactive hosted client is not used")
	noTenant := &Client{ClientID: 3, TenantID: 7, Status: shared.StatusActive}
	assert.Same(t, noTenant, hostedSessionClient(context.Background(), nil, noTenant), "a client whose tenant is unknown stays")
	assert.Nil(t, hostedSessionClient(context.Background(), nil, nil))
}
