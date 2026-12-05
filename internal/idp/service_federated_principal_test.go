package idp

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// TestResolveFederatedPrincipal_Refusals (TST-004 cases 16-19): the Mode-B
// bearer path turns a foreign ID token into a local principal. Each refusal is
// a 401/409 with no user or identity row written.
func TestResolveFederatedPrincipal_Refusals(t *testing.T) {
	allowApp := func(aud string) bool { return aud == "app" }
	type writes struct{ users, identities int }

	run := func(t *testing.T, claims map[string]any, idp *IdentityProvider, audAllowed func(string) bool, existingEmail bool) (*FederatedPrincipal, writes, error) {
		t.Helper()
		stubOIDCClaims(t, claims)
		gdb, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		var w writes
		svc := &federationService{
			db: gdb,
			userIdentityRepo: &mockFederationUserIdentityRepo{
				findByIDPAndSubFn: func(int64, int64, string) (*UserIdentity, error) { return nil, nil },
				createFn:          func(u *UserIdentity) (*UserIdentity, error) { w.identities++; return u, nil },
			},
			userRepo: &mockUserRepo{
				findByEmailAndTenantIDFn: func(string, int64) (*User, error) {
					if existingEmail {
						return &User{UserID: 99, TenantID: idp.TenantID}, nil
					}
					return nil, nil
				},
				createFn: func(u *User) (*User, error) { w.users++; return u, nil },
			},
		}
		p, err := svc.ResolveFederatedPrincipal(context.Background(), "raw", idp, audAllowed)
		return p, w, err
	}
	unauthorized := func(t *testing.T, err error, msg string) {
		t.Helper()
		var u *apperror.UnauthorizedError
		require.ErrorAs(t, err, &u)
		assert.Contains(t, err.Error(), msg)
	}

	t.Run("case 16: no audience allow-list fails closed", func(t *testing.T) {
		p, w, err := run(t, map[string]any{"sub": "ext-1", "aud": "anything"}, activeOIDCProvider("idp-1"), nil, false)
		assert.Nil(t, p)
		unauthorized(t, err, "invalid token audience")
		assert.Equal(t, writes{}, w)
	})
	t.Run("audience outside the allow-list", func(t *testing.T) {
		p, _, err := run(t, map[string]any{"sub": "ext-1", "aud": []any{"other", ""}}, activeOIDCProvider("idp-1"), allowApp, false)
		assert.Nil(t, p)
		unauthorized(t, err, "invalid token audience")
	})
	t.Run("azp of another client", func(t *testing.T) {
		p, _, err := run(t, map[string]any{"sub": "ext-1", "aud": "app", "azp": "attacker-client"}, activeOIDCProvider("idp-1"), allowApp, false)
		assert.Nil(t, p)
		unauthorized(t, err, "invalid token azp")
	})
	t.Run("case 17: a Cognito access token is not an ID token", func(t *testing.T) {
		p, _, err := run(t, map[string]any{"sub": "ext-1", "aud": "app", "token_use": "access"}, activeOIDCProvider("idp-1"), allowApp, false)
		assert.Nil(t, p)
		unauthorized(t, err, "token_use must be 'id'")
	})
	t.Run("case 18: JIT disabled refuses a new subject", func(t *testing.T) {
		idp := activeOIDCProvider("idp-1")
		idp.AllowJITProvisioning = false
		p, w, err := run(t, map[string]any{"sub": "brand-new", "aud": "app"}, idp, allowApp, false)
		assert.Nil(t, p)
		unauthorized(t, err, "JIT provisioning is disabled")
		assert.Equal(t, writes{}, w, "no user or identity row")
	})
	for name, providerType := range map[string]string{"verified (enterprise)": shared.IDPTypeEnterprise, "unverified (social)": "social"} {
		t.Run("case 19: email collision is surfaced, never merged, "+name, func(t *testing.T) {
			idp := activeOIDCProvider("idp-1")
			idp.AllowJITProvisioning = true
			idp.ProviderType = providerType
			p, w, err := run(t, map[string]any{"sub": "ext-2", "aud": "app", "email": "victim@example.com"}, idp, allowApp, true)
			assert.Nil(t, p)
			var c *apperror.ConflictError
			require.ErrorAs(t, err, &c)
			assert.Equal(t, writes{}, w, "the external identity is not attached to the existing user")
		})
	}
}
