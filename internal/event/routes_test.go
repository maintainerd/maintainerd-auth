package event

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
)

// D10 (ARC-020 row 13): event routes are gated by their own event-route:*
// permissions, not the webhook ones. Event types stay readable with either,
// since both pages pick from them.
func TestConfigRoute_EventRoutesUseEventRoutePermissions(t *testing.T) {
	const issuer = "https://auth.event-route-perms.test"
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	prevPriv, prevPub, prevHost := config.JWTPrivateKey, config.JWTPublicKey, config.AppPublicHostname
	config.AppPublicHostname = issuer
	config.JWTPrivateKey = pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(priv)})
	config.JWTPublicKey = pem.EncodeToMemory(&pem.Block{Type: "RSA PUBLIC KEY", Bytes: x509.MarshalPKCS1PublicKey(&priv.PublicKey)})
	require.NoError(t, jwt.InitJWTKeys())
	t.Cleanup(func() {
		jwt.ResetJWTKeys()
		config.JWTPrivateKey, config.JWTPublicKey, config.AppPublicHostname = prevPriv, prevPub, prevHost
	})
	token, err := jwt.GenerateAccessTokenWithOptions(uuid.NewString(), "openid", issuer, issuer, "console", "provider-1",
		&jwt.AccessTokenOptions{ACR: jwt.ACRLevel1, AuthTime: time.Now()})
	require.NoError(t, err)

	authWith := func(names ...string) *authctx.AuthContext {
		perms := make([]authctx.AuthPermission, len(names))
		for i, name := range names {
			perms[i] = authctx.AuthPermission{PermissionID: int64(i + 1), PermissionUUID: uuid.New(), Name: name}
		}
		return &authctx.AuthContext{
			User: &authctx.AuthUser{UserID: 1, UserUUID: uuid.New(), Roles: []authctx.AuthRole{{RoleID: 1, RoleUUID: uuid.New(), Name: "admin", Permissions: perms}}},
		}
	}
	webhookAdmin := authWith("webhook-endpoint:read", "webhook-endpoint:create", "webhook-endpoint:update", "webhook-endpoint:delete")
	routeAdmin := authWith("event-route:read", "event-route:create", "event-route:update", "event-route:delete")

	router := chi.NewRouter()
	ConfigRoute(router, NewConfigHandler(nil, nil), NewManagementHandler(nil), nil, nil)
	call := func(auth *authctx.AuthContext, method, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader("{}"))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, middleware.WithAuthContext(req, auth))
		return rr
	}

	id := uuid.NewString()
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/event-routes/"},
		{http.MethodGet, "/event-routes/" + id},
		{http.MethodPost, "/event-routes/"},
		{http.MethodPut, "/event-routes/" + id},
		{http.MethodDelete, "/event-routes/" + id},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			denied := call(webhookAdmin, tc.method, tc.path)
			assert.Equal(t, http.StatusForbidden, denied.Code)
			assert.Contains(t, denied.Body.String(), "Insufficient permissions", "webhook permissions no longer reach event routes")

			allowed := call(routeAdmin, tc.method, tc.path)
			assert.NotContains(t, allowed.Body.String(), "Insufficient permissions", "event-route permissions pass the gate")
		})
	}

	t.Run("event types are readable with either permission", func(t *testing.T) {
		for _, auth := range []*authctx.AuthContext{webhookAdmin, routeAdmin} {
			assert.NotContains(t, call(auth, http.MethodGet, "/event-types/").Body.String(), "Insufficient permissions")
		}
		assert.Contains(t, call(authWith("user:read"), http.MethodGet, "/event-types/").Body.String(), "Insufficient permissions")
	})
}
