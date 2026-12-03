//go:build integration

package integration_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"fmt"
	"net/http"
	"os"
	"testing"
	"time"

	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// TestAuthChain_ProtectedManagementRoute drives the real internal router's
// JWT → user-context → permission chain on GET /api/v1/clients, with a seeded
// admin and real Redis/Postgres behind it (TST-011 cases 5–6: no token, garbage, foreign key, expired, ID token, revoked session, denylisted jti, unknown subject → 401; missing permission → 403). It replaces the
// former stub-handler chain test.
func TestAuthChain_ProtectedManagementRoute(t *testing.T) {
	admin, err := env.Bootstrap(context.Background())
	require.NoError(t, err)
	session, err := env.Login(admin.ConsoleClientID, admin.Username, admin.Password)
	require.NoError(t, err)
	route := env.Internal.URL + "/api/v1/clients"

	get := func(token string) int {
		t.Helper()
		status, _, err := harness.Do(http.MethodGet, route, token, nil)
		require.NoError(t, err)
		return status
	}

	t.Run("seeded admin with client:read gets 200", func(t *testing.T) {
		assert.Equal(t, http.StatusOK, get(session))
	})
	t.Run("no token gets 401", func(t *testing.T) {
		assert.Equal(t, http.StatusUnauthorized, get(""))
	})
	t.Run("garbage token gets 401", func(t *testing.T) {
		assert.Equal(t, http.StatusUnauthorized, get("not.a.jwt"))
	})
	t.Run("same claims signed by another key get 401", func(t *testing.T) {
		claims, err := jwt.ValidateAccessTokenWithContext(context.Background(), session)
		require.NoError(t, err)
		key, err := rsa.GenerateKey(rand.Reader, 2048)
		require.NoError(t, err)
		forged, err := jwtlib.NewWithClaims(jwtlib.SigningMethodRS256, jwtlib.MapClaims(claims)).SignedString(key)
		require.NoError(t, err)
		assert.Equal(t, http.StatusUnauthorized, get(forged))
	})
	t.Run("denylisted jti gets 401", func(t *testing.T) {
		// A separate login so the shared session stays usable.
		tok, err := env.Login(admin.ConsoleClientID, admin.Username, admin.Password)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, get(tok))
		claims, err := jwt.ValidateAccessTokenWithContext(context.Background(), tok)
		require.NoError(t, err)
		jti, _ := claims["jti"].(string)
		require.NoError(t, env.App.Cache.DenyJTI(context.Background(), jti, time.Hour))
		assert.Equal(t, http.StatusUnauthorized, get(tok))
	})
	// resign re-signs the session's own claims with the deployment's real key
	// after edit, keeping its header (kid, typ), so only the edit differs.
	resign := func(t *testing.T, edit func(jwtlib.MapClaims)) string {
		t.Helper()
		parsed, _, err := jwtlib.NewParser().ParseUnverified(session, jwtlib.MapClaims{})
		require.NoError(t, err)
		claims := parsed.Claims.(jwtlib.MapClaims)
		edit(claims)
		tok := jwtlib.NewWithClaims(jwtlib.SigningMethodRS256, claims)
		tok.Header = parsed.Header
		key, err := jwtlib.ParseRSAPrivateKeyFromPEM([]byte(os.Getenv("JWT_PRIVATE_KEY")))
		require.NoError(t, err)
		out, err := tok.SignedString(key)
		require.NoError(t, err)
		return out
	}
	t.Run("the re-signed session itself is accepted (baseline)", func(t *testing.T) {
		assert.Equal(t, http.StatusOK, get(resign(t, func(jwtlib.MapClaims) {})))
	})
	t.Run("expired token gets 401", func(t *testing.T) {
		assert.Equal(t, http.StatusUnauthorized, get(resign(t, func(c jwtlib.MapClaims) {
			c["exp"] = time.Now().Add(-2 * time.Minute).Unix()
		})))
	})
	t.Run("ID token as bearer gets 401", func(t *testing.T) {
		claims, err := jwt.ValidateAccessTokenWithContext(context.Background(), session)
		require.NoError(t, err)
		s := func(k string) string { v, _ := claims[k].(string); return v }
		idTok, err := jwt.GenerateIDTokenWithContext(context.Background(), s("sub"), s("iss"), s("client_id"), s("provider_id"), nil, "n", nil)
		require.NoError(t, err)
		assert.Equal(t, http.StatusUnauthorized, get(idTok))
	})
	t.Run("revoked session gets 401", func(t *testing.T) {
		tok, err := env.Login(admin.ConsoleClientID, admin.Username, admin.Password)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, get(tok))
		claims, err := jwt.ValidateAccessTokenWithContext(context.Background(), tok)
		require.NoError(t, err)
		require.NoError(t, env.DB.Exec(`UPDATE user_sessions SET revoked_at = now(), revoked_reason = 'admin_revoke' WHERE user_session_uuid = ?`, claims["sid"]).Error)
		assert.Equal(t, http.StatusUnauthorized, get(tok))
	})
	t.Run("signed-in user without client:read gets 403", func(t *testing.T) {
		_, op := operator(t)
		name := fmt.Sprintf("noperm-%d", time.Now().UnixNano()%1_000_000)
		_, pass := createUser(t, op, name)
		tok, err := env.Login(admin.ConsoleClientID, name, pass)
		require.NoError(t, err)
		assert.Equal(t, http.StatusForbidden, get(tok))
	})
	t.Run("token for an unknown subject gets 401", func(t *testing.T) {
		claims, err := jwt.ValidateAccessTokenWithContext(context.Background(), session)
		require.NoError(t, err)
		s := func(k string) string { v, _ := claims[k].(string); return v }
		ghost, err := jwt.GenerateAccessToken("ghost-subject", s("scope"), s("iss"), s("aud"), s("client_id"), s("provider_id"))
		require.NoError(t, err)
		assert.Equal(t, http.StatusUnauthorized, get(ghost))
	})
}
