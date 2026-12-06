package authn

import (
	"context"
	"testing"

	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubRoleReader []shared.RoleRef

func (s stubRoleReader) FindRoles(context.Context, int64) ([]shared.RoleRef, error) { return s, nil }

// TOK-022: with `roles` in the tenant's access-token claims, a first-party
// access token carries the user's role names; without it, it does not.
func TestGenerateTokenSet_RolesAccessClaim(t *testing.T) {
	initTestJWTKeysService(t)
	user := buildActiveUser(t, "Password123!")
	client := buildActiveClient()
	roles := stubRoleReader{{Name: "admin"}, {Name: "editor"}}

	claimsOf := func(claims []string) jwtlib.MapClaims {
		authCtx := tokenAuthContextWithPolicy(nil, "", "", secpolicy.EffectiveSessionPolicy{}, secpolicy.EffectiveTokenPolicy{AdditionalAccessTokenClaims: claims})
		authCtx.Roles = roles
		at, _, _, err := generateTokenSetWithAuthContext(context.Background(), jwt.Minter{}, "sub-1", user, client, authCtx)
		require.NoError(t, err)
		mc := jwtlib.MapClaims{}
		_, _, err = jwtlib.NewParser().ParseUnverified(at, mc)
		require.NoError(t, err)
		return mc
	}

	assert.Equal(t, []any{"admin", "editor"}, claimsOf([]string{"roles"})["roles"])
	assert.NotContains(t, claimsOf([]string{"tenant_id"}), "roles")
}
