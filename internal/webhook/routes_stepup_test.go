package webhook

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
	"github.com/maintainerd/maintainerd-auth/internal/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// IAM-027 (owner decision): changing where tenant events are delivered — a new
// endpoint, a URL edit, or its subscriptions — needs a fresh acr=2 step-up, like
// a client redirect-URI edit.
func TestWebhookDestinationRoutesRequireStepUp(t *testing.T) {
	const issuer = "https://auth.webhook-stepup.test"
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	prevPriv, prevPub, prevHost := config.JWTPrivateKey, config.JWTPublicKey, config.AppPublicHostname
	// Only the configured issuer is accepted (TOK-013), so the test's issuer is it.
	config.AppPublicHostname = issuer
	config.JWTPrivateKey = pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(priv)})
	config.JWTPublicKey = pem.EncodeToMemory(&pem.Block{Type: "RSA PUBLIC KEY", Bytes: x509.MarshalPKCS1PublicKey(&priv.PublicKey)})
	require.NoError(t, jwt.InitJWTKeys())
	jwt.SetAcceptedIssuers([]string{issuer})
	t.Cleanup(func() {
		jwt.ResetAcceptedIssuers()
		jwt.ResetJWTKeys()
		config.JWTPrivateKey, config.JWTPublicKey, config.AppPublicHostname = prevPriv, prevPub, prevHost
	})

	token, err := jwt.GenerateAccessTokenWithOptions(uuid.NewString(), "openid", issuer, issuer, "console", "provider-1",
		&jwt.AccessTokenOptions{ACR: jwt.ACRLevel1, AuthTime: time.Now()})
	require.NoError(t, err)

	perms := []authctx.AuthPermission{}
	for i, name := range []string{"webhook-endpoint:read", "webhook-endpoint:create", "webhook-endpoint:update"} {
		perms = append(perms, authctx.AuthPermission{PermissionID: int64(i + 1), PermissionUUID: uuid.New(), Name: name})
	}
	auth := &authctx.AuthContext{
		User:   &authctx.AuthUser{UserID: 1, UserUUID: uuid.New(), Roles: []authctx.AuthRole{{RoleID: 1, RoleUUID: uuid.New(), Name: "admin", Permissions: perms}}},
		Tenant: &authctx.AuthTenant{TenantID: 1, TenantUUID: uuid.New(), Name: "acme"},
	}

	router := chi.NewRouter()
	WebhookEndpointRoute(router, NewWebhookEndpointHandler(&mockWebhookEndpointService{}), nil, nil, nil, nil, nil, nil)

	id := uuid.NewString()
	for _, tc := range []struct{ method, path string }{
		{http.MethodPost, "/webhook-endpoints/"},
		{http.MethodPut, "/webhook-endpoints/" + id},
		{http.MethodPost, "/webhook-endpoints/" + id + "/subscriptions"},
		{http.MethodDelete, "/webhook-endpoints/" + id + "/subscriptions"},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader("{}"))
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			req = middleware.WithAuthContext(req, auth)
			rr := httptest.NewRecorder()
			router.ServeHTTP(rr, req)
			assert.Equal(t, http.StatusForbidden, rr.Code, rr.Body.String())
			assert.Contains(t, rr.Body.String(), "step_up_required")
		})
	}
}
