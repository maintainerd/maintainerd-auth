package setup

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// restSetupMutations is every REST endpoint that can take ownership of a fresh
// instance. GetSetupStatus is deliberately absent: it reads booleans and creates
// nothing.
func restSetupMutations(h *SetupHandler) map[string]func(http.ResponseWriter, *http.Request) {
	return map[string]func(http.ResponseWriter, *http.Request){
		"create_tenant":            h.CreateTenant,
		"create_admin":             h.CreateAdmin,
		"register-control-service": h.RegisterControlService,
		"complete":                 h.CompleteSetup,
	}
}

// The credential closes the gRPC door; this closes the unauthenticated REST one
// on the same instance. Without it, core's single-use credential is beside the
// point — anyone who can reach port 8081 first still creates the system tenant
// and the first admin.
func TestSetupHandler_RefusesTheRESTWizardOnAnOrchestratedInstance(t *testing.T) {
	withControlPlaneEnabled(t, true)
	withConfiguredCredential(t, "issued-by-core")

	served := false
	h := NewSetupHandler(&mockSetupService{
		createTenantFn: func(CreateTenantRequestDTO) (*CreateTenantResponseDTO, error) {
			served = true
			return &CreateTenantResponseDTO{}, nil
		},
		completeSetupFn: func() (*CompleteSetupResponseDTO, error) {
			served = true
			return &CompleteSetupResponseDTO{}, nil
		},
	})

	for name, handle := range restSetupMutations(h) {
		t.Run(name, func(t *testing.T) {
			w := httptest.NewRecorder()
			handle(w, setupRequest(t, map[string]any{"name": "core", "display_name": "Core"}))

			assert.Equal(t, http.StatusForbidden, w.Code)
			assert.Contains(t, w.Body.String(), "orchestrator")
		})
	}
	assert.False(t, served, "no orchestrated REST setup call may reach the service")
}

// Standalone is the default deployment and must be untouched: no credential
// means the wizard is the only way in.
func TestSetupHandler_KeepsTheRESTWizardOpenForStandalone(t *testing.T) {
	withControlPlaneEnabled(t, false)
	withConfiguredCredential(t, "")

	h := NewSetupHandler(&mockSetupService{})
	w := httptest.NewRecorder()
	h.CreateTenant(w, setupRequest(t, map[string]any{"name": "acme", "display_name": "Acme"}))

	require.NotEqual(t, http.StatusForbidden, w.Code, "a standalone deployment must still be able to bootstrap")
}

// A credential with no control plane means there is no gRPC listener, so the
// REST wizard stays the bootstrap path, but every mutation must present the
// credential (D13). Production and development alike: the token is the gate.
func TestSetupHandler_RequiresTheSetupTokenWhenOneIsConfigured(t *testing.T) {
	for _, env := range []string{"production", "development"} {
		t.Run(env, func(t *testing.T) {
			withAppEnv(t, env)
			withControlPlaneEnabled(t, false)
			withConfiguredCredential(t, "issued-by-operator")

			served := false
			h := NewSetupHandler(&mockSetupService{
				createTenantFn: func(CreateTenantRequestDTO) (*CreateTenantResponseDTO, error) {
					served = true
					return &CreateTenantResponseDTO{}, nil
				},
				createAdminFn: func(CreateAdminRequestDTO) (*CreateAdminResponseDTO, error) {
					served = true
					return &CreateAdminResponseDTO{}, nil
				},
				completeSetupFn: func() (*CompleteSetupResponseDTO, error) {
					served = true
					return &CompleteSetupResponseDTO{}, nil
				},
			})
			for name, handle := range restSetupMutations(h) {
				for _, token := range []string{"", "issued-by-someone-else", "issued-by-operato"} {
					w := httptest.NewRecorder()
					r := setupRequest(t, map[string]any{"name": "acme", "display_name": "Acme"})
					r.RemoteAddr = "127.0.0.1:5000" // loopback is no substitute for the token
					if token != "" {
						r.Header.Set(SetupTokenHeader, token)
					}
					handle(w, r)
					assert.Equal(t, http.StatusUnauthorized, w.Code, "%s with token %q", name, token)
					assert.Contains(t, w.Body.String(), SetupTokenHeader)
				}
			}
			require.False(t, served, "no setup call without the token may reach the service")

			w := httptest.NewRecorder()
			r := setupRequest(t, map[string]any{"name": "acme", "display_name": "Acme"})
			r.Header.Set(SetupTokenHeader, " issued-by-operator ")
			h.CreateTenant(w, r)
			assert.Equal(t, http.StatusCreated, w.Code, w.Body.String())
			assert.True(t, served)
		})
	}
}

// With no credential, production accepts setup only from a direct loopback peer:
// X-Forwarded-For is never consulted, and a relayed request counts as remote.
func TestSetupHandler_ProductionWithoutATokenAcceptsOnlyLoopback(t *testing.T) {
	withAppEnv(t, "production")
	withControlPlaneEnabled(t, false)
	withConfiguredCredential(t, "")

	cases := []struct {
		name    string
		remote  string
		headers map[string]string
		allowed bool
	}{
		{"IPv4 loopback", "127.0.0.1:5000", nil, true},
		{"IPv6 loopback", "[::1]:5000", nil, true},
		{"public peer", "203.0.113.7:5000", nil, false},
		{"private peer", "10.0.0.8:5000", nil, false},
		{"public peer claiming loopback", "203.0.113.7:5000", map[string]string{"X-Forwarded-For": "127.0.0.1"}, false},
		{"same-host proxy (X-Forwarded-For)", "127.0.0.1:5000", map[string]string{"X-Forwarded-For": "203.0.113.7"}, false},
		{"same-host proxy (Forwarded)", "127.0.0.1:5000", map[string]string{"Forwarded": "for=203.0.113.7"}, false},
		{"same-host proxy (X-Real-IP)", "127.0.0.1:5000", map[string]string{"X-Real-IP": "203.0.113.7"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := NewSetupHandler(&mockSetupService{})
			for name, handle := range restSetupMutations(h) {
				w := httptest.NewRecorder()
				r := setupRequest(t, map[string]any{"name": "acme", "display_name": "Acme"})
				r.RemoteAddr = tc.remote
				for k, v := range tc.headers {
					r.Header.Set(k, v)
				}
				handle(w, r)
				if tc.allowed {
					assert.NotEqual(t, http.StatusForbidden, w.Code, name)
					continue
				}
				assert.Equal(t, http.StatusForbidden, w.Code, name)
				assert.Contains(t, w.Body.String(), "SETUP_BOOTSTRAP_TOKEN", name)
			}
		})
	}
}

// Anything but an explicit development environment is treated as production.
func TestSetupHandler_UnsetEnvironmentFailsClosed(t *testing.T) {
	withAppEnv(t, "")
	withControlPlaneEnabled(t, false)
	withConfiguredCredential(t, "")

	w := httptest.NewRecorder()
	NewSetupHandler(&mockSetupService{}).CreateTenant(w, setupRequest(t, map[string]any{"name": "acme", "display_name": "Acme"}))
	assert.Equal(t, http.StatusForbidden, w.Code)
}

func TestSetupHandler_StatusReportsWhetherATokenIsRequired(t *testing.T) {
	for _, token := range []string{"", "issued-by-operator"} {
		withConfiguredCredential(t, token)
		svc := &setupService{tenantRepo: &mockTenantRepo{}}
		res, err := svc.GetSetupStatus(t.Context())
		require.NoError(t, err)
		assert.Equal(t, token != "", res.SetupTokenRequired)
	}
}

// The control plane can be on without a credential (gRPC setup disabled); the
// wizard remains the bootstrap path.
func TestSetupHandler_KeepsTheRESTWizardOpenWithoutACredential(t *testing.T) {
	withControlPlaneEnabled(t, true)
	withConfiguredCredential(t, "")

	h := NewSetupHandler(&mockSetupService{})
	w := httptest.NewRecorder()
	h.CreateTenant(w, setupRequest(t, map[string]any{"name": "acme", "display_name": "Acme"}))

	require.NotEqual(t, http.StatusForbidden, w.Code)
}

func TestSetupHandler_StatusStaysReadableOnAnOrchestratedInstance(t *testing.T) {
	withControlPlaneEnabled(t, true)
	withConfiguredCredential(t, "issued-by-core")

	h := NewSetupHandler(&mockSetupService{})
	w := httptest.NewRecorder()
	h.GetSetupStatus(w, httptest.NewRequest(http.MethodGet, "/setup/status", nil))

	assert.Equal(t, http.StatusOK, w.Code, "core polls status before and after provisioning")
}
