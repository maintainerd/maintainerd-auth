package idp

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

// IDP-029: a Mode B token whose azp names some other party is refused before
// any lookup, whether or not its aud is allowed.
func TestResolvePrincipal_RefusesForeignAZP(t *testing.T) {
	stubOIDCClaims(t, map[string]interface{}{"sub": "s", "aud": []any{"api://orders", "other-app"}, "azp": "other-app"})
	gdb, _ := newMockGormDB(t) // no expectations: any query fails the test via the returned error
	svc := &federationService{db: gdb}
	idp := activeOIDCProvider("idp-1")

	_, err := svc.ResolvePrincipal(context.Background(), "tok", idp, func(aud string) bool { return aud == "api://orders" })
	require.ErrorContains(t, err, "azp")
}
