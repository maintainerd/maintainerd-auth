package idp

import (
	"context"
	"database/sql/driver"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

var usernameRule = regexp.MustCompile(`^[a-z0-9._-]{3,50}$`)

// IDP-013: the upstream controls the display name, so a JIT username must obey
// the registration rule — above all no `@`, which would capture someone's
// email login.
func TestDeriveUsername_FollowsTheUsernameRule(t *testing.T) {
	cases := []struct {
		name, displayName, email, want string
	}{
		{"an @-name cannot impersonate an email", "Alice@Corp.com", "x@attacker.com", "alicecorp.com"},
		{"spaces become underscores", "John Smith", "", "john_smith"},
		{"over-long names are cut to 50", strings.Repeat("a", 300), "", strings.Repeat("a", 50)},
		{"bidi and zero-width characters are dropped", "\u202eevil\u200bname", "", "evilname"},
		{"a name with nothing usable falls back to the email", "李小龍", "bruce@example.com", "bruce"},
		{"nothing usable at all is a random handle", "", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := deriveUsername(IdentityMetadata{Name: tc.displayName}, tc.email)
			assert.Regexp(t, usernameRule, got)
			if tc.want != "" {
				assert.Equal(t, tc.want, got)
			}
		})
	}
}

func TestAvailableUsername(t *testing.T) {
	t.Run("a taken name gets a suffix, within 50 chars", func(t *testing.T) {
		base := strings.Repeat("j", 50)
		repo := &mockUserRepo{findByUsernameFn: func(u string, tid int64) (*User, error) {
			assert.Equal(t, int64(4), tid)
			if u == base {
				return &User{UserID: 1}, nil
			}
			return nil, nil
		}}
		got, err := availableUsername(context.Background(), repo, base, 4)
		require.NoError(t, err)
		assert.NotEqual(t, base, got)
		assert.Regexp(t, usernameRule, got)
	})

	t.Run("lookup failure is an internal error", func(t *testing.T) {
		repo := &mockUserRepo{findByUsernameFn: func(string, int64) (*User, error) { return nil, errors.New("db down") }}
		_, err := availableUsername(context.Background(), repo, "john", 4)
		var ierr *apperror.InternalError
		require.ErrorAs(t, err, &ierr)
	})
}

// IDP-013 (re-audit): two "John Smith"s must both be provisioned.
func TestFederationServiceProvisionUser_SameDisplayNameIsProvisioned(t *testing.T) {
	gormDB, _ := newMockGormDB(t)
	var created *User
	svc := &federationService{
		userRepo: &mockUserRepo{
			findByUsernameFn: func(u string, _ int64) (*User, error) {
				if u == "john_smith" {
					return &User{UserID: 1, Username: "john_smith"}, nil
				}
				return nil, nil
			},
			createFn: func(u *User) (*User, error) {
				u.UserID = 2
				created = u
				return u, nil
			},
		},
		userIdentityRepo: &mockFederationUserIdentityRepo{
			findByUserIDAndIDPIDFn: func(int64, int64) (*UserIdentity, error) { return &UserIdentity{Sub: "builtin"}, nil },
		},
		idpRepo:  &mockIdentityProviderRepo{findSystemByTenantIDFn: systemIDPStub},
		roleRepo: &mockRoleRepo{},
	}
	svc.db = gormDB
	_, isNew, err := svc.provisionUser(context.Background(), &IdentityProvider{
		IdentityProviderID: 10, TenantID: 20, Provider: "github", AllowJITProvisioning: true,
	}, "ext-2", "", IdentityMetadata{Name: "John Smith"}, int64Ptr(10))
	require.NoError(t, err)
	assert.True(t, isNew)
	require.NotNil(t, created)
	assert.NotEqual(t, "john_smith", created.Username)
	assert.True(t, strings.HasPrefix(created.Username, "john_smith_"))
}

// IDP-013 (re-audit): an emailless upstream user that loses an insert race must
// never be routed to whichever account happens to hold the email ”.
func TestFederationServiceProvisionUser_EmaillessDuplicateNeverLooksUpEmptyEmail(t *testing.T) {
	gormDB, _ := newMockGormDB(t)
	svc := &federationService{
		userRepo: &mockUserRepo{
			findByEmailAndTenantIDFn: func(email string, _ int64) (*User, error) {
				t.Fatalf("looked up email %q for an emailless upstream user", email)
				return &User{UserID: 99}, nil
			},
			createFn: func(*User) (*User, error) { return nil, gorm.ErrDuplicatedKey },
		},
		userIdentityRepo: &mockFederationUserIdentityRepo{},
	}
	svc.db = gormDB
	_, _, err := svc.provisionUser(context.Background(), &IdentityProvider{
		IdentityProviderID: 10, TenantID: 20, Provider: "github", AllowJITProvisioning: true,
	}, "ext-3", "", IdentityMetadata{Name: "Bob"}, int64Ptr(10))
	var conflict *apperror.ConflictError
	require.ErrorAs(t, err, &conflict)
	var collision *errEmailCollision
	assert.False(t, errors.As(err, &collision))
}

// IDP-013 (re-audit): uq_users_tenant_email exempts only NULL, so an empty
// upstream email must be inserted as NULL, not ”.
func TestIDPUser_EmptyEmailIsInsertedAsNULL(t *testing.T) {
	gormDB, _ := newMockGormDB(t)
	res := gormDB.Session(&gorm.Session{DryRun: true, SkipDefaultTransaction: true}).Create(&User{
		UserUUID: uuid.New(), TenantID: 1, Username: "bob", Status: "active", Metadata: datatypes.JSON("{}"),
	})
	require.NoError(t, res.Error)
	stmt := res.Statement
	require.Contains(t, stmt.SQL.String(), "INSERT INTO")
	columns, _, _ := strings.Cut(stmt.SQL.String(), "VALUES")
	// The nullempty serializer binds "" as NULL; '' would collide on
	// uq_users_tenant_email and is rejected by chk_users_email_not_blank (DAT-007).
	cols := strings.Split(strings.Trim(strings.TrimSpace(strings.TrimPrefix(columns, `INSERT INTO "users" `)), "()"), ",")
	for i, c := range cols {
		if c == `"email"` || c == `"phone"` {
			valuer, ok := stmt.Vars[i].(driver.Valuer)
			require.True(t, ok, c)
			v, err := valuer.Value()
			require.NoError(t, err)
			assert.Nil(t, v, c)
		}
	}
}
