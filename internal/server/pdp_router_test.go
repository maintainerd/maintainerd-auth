package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/client"
	"github.com/maintainerd/maintainerd-auth/internal/iam"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// consoleOnlyClientService treats "console" as the only management client.
type consoleOnlyClientService struct{ client.ClientService }

func (consoleOnlyClientService) IsManagementClient(_ context.Context, id string) bool {
	return id == "console"
}

type pdpStubAuthz struct{}

func (pdpStubAuthz) PolicyBundle(context.Context, iam.ServiceIdentity) (*iam.PolicyBundle, string, error) {
	return &iam.PolicyBundle{}, `"v1"`, nil
}

func (pdpStubAuthz) Authorize(context.Context, iam.AuthzRequest) iam.Decision {
	return iam.Decision{Allowed: true, Reason: "matched allow"}
}

// IAM-007: the REST PDP is the service-facing surface. It must admit a service's
// own client_credentials token, which the management-client guard on the rest of
// /api/v1 refuses.
func TestInternalRouterPDPAdmitsServiceTokens(t *testing.T) {
	initServerTestJWTKeys(t)
	tenantUUID := uuid.New()
	shared.SetTenantRefResolver(staticServerTenantRef{id: 3, id2uuid: tenantUUID})
	t.Cleanup(func() { shared.SetTenantRefResolver(nil) })

	application := &Application{ClientService: consoleOnlyClientService{}, AuthorizationService: pdpStubAuthz{}}
	router := buildInternalRouter(initHandlers(application), application)

	mint := func(t *testing.T, aud, clientID string, opts *jwt.AccessTokenOptions) string {
		t.Helper()
		if opts == nil {
			opts = &jwt.AccessTokenOptions{}
		}
		opts.ExtraClaims = map[string]any{"tenant_id": tenantUUID.String()}
		token, err := jwt.GenerateAccessTokenWithOptions("orders", "", "https://auth.example.com", aud, clientID, "provider-1", opts)
		require.NoError(t, err)
		return token
	}
	serve := func(method, path, token, ifNoneMatch string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(`{"action":"orders:read","resource":"orders"}`))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		if ifNoneMatch != "" {
			req.Header.Set("If-None-Match", ifNoneMatch)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	service := &jwt.AccessTokenOptions{Service: "orders", SubjectType: "service"}

	t.Run("service token fetches the bundle", func(t *testing.T) {
		rec := serve(http.MethodGet, "/api/v1/services/me/policy-bundle", mint(t, "orders-client", "orders-client", service), "")
		assert.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Equal(t, `"v1"`, rec.Header().Get("ETag"))
	})

	t.Run("matching If-None-Match is 304", func(t *testing.T) {
		rec := serve(http.MethodGet, "/api/v1/services/me/policy-bundle", mint(t, "orders-client", "orders-client", service), `"v1"`)
		assert.Equal(t, http.StatusNotModified, rec.Code)
	})

	t.Run("service token gets a decision", func(t *testing.T) {
		rec := serve(http.MethodPost, "/api/v1/authorize", mint(t, "orders-client", "orders-client", service), "")
		assert.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	})

	t.Run("token issued for another API is refused", func(t *testing.T) {
		token := mint(t, "storage-api", "orders-client", &jwt.AccessTokenOptions{Service: "orders", SubjectType: "service"})
		assert.Equal(t, http.StatusUnauthorized, serve(http.MethodGet, "/api/v1/services/me/policy-bundle", token, "").Code)
		assert.Equal(t, http.StatusUnauthorized, serve(http.MethodPost, "/api/v1/authorize", token, "").Code)
	})

	t.Run("console user token has no principal", func(t *testing.T) {
		rec := serve(http.MethodPost, "/api/v1/authorize", mint(t, "console", "console", nil), "")
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Contains(t, rec.Body.String(), "no principal")
	})

	t.Run("service CRUD stays behind the management guard", func(t *testing.T) {
		rec := serve(http.MethodGet, "/api/v1/services", mint(t, "orders-client", "orders-client", service), "")
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Contains(t, rec.Body.String(), "management API")
	})
}
