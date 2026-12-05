package setup

import (
	"crypto/subtle"
	"encoding/json"
	"net"
	"net/http"
	"strings"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
)

type SetupHandler struct {
	setupService SetupService
}

func NewSetupHandler(setupService SetupService) *SetupHandler {
	return &SetupHandler{
		setupService: setupService,
	}
}

// SetupTokenHeader carries SETUP_BOOTSTRAP_TOKEN on REST setup mutations.
const SetupTokenHeader = "X-Setup-Token" // #nosec G101 -- a header name, not a credential

// guardSetupMutation decides whether a REST setup mutation may run and answers
// the request itself when it may not (Keycloak's bootstrap-admin model):
//   - control plane on and a credential issued: REST is closed, the
//     orchestrator bootstraps over gRPC;
//   - a credential issued: the caller presents it in X-Setup-Token;
//   - no credential outside development: only a loopback peer may set up.
//
// Development stays open so a fresh checkout bootstraps from the browser.
func (h *SetupHandler) guardSetupMutation(w http.ResponseWriter, r *http.Request) bool {
	if bootstrapCredentialConfigured() {
		if bootstrapControlPlaneEnabled() {
			resp.HandleServiceError(w, r, "Setup is orchestrator-managed", apperror.NewForbidden(
				"this instance is provisioned by an orchestrator: bootstrap it through the gRPC SetupService with its bootstrap credential, not the REST setup wizard"))
			return true
		}
		provided := strings.TrimSpace(r.Header.Get(SetupTokenHeader))
		if provided == "" || subtle.ConstantTimeCompare([]byte(provided), []byte(config.SetupBootstrapToken)) != 1 {
			resp.HandleServiceError(w, r, "Setup token required", apperror.NewUnauthorized(
				"a valid setup token is required: send the SETUP_BOOTSTRAP_TOKEN value in the "+SetupTokenHeader+" header"))
			return true
		}
		return false
	}
	// Fail closed: anything but an explicit development environment is production.
	if config.AppEnv != "development" && !fromLoopbackPeer(r) {
		resp.HandleServiceError(w, r, "Setup is restricted", apperror.NewForbidden(
			"first-run setup is accepted only from this host: set SETUP_BOOTSTRAP_TOKEN and send it in the "+
				SetupTokenHeader+" header, or run setup from the host itself (http://localhost)"))
		return true
	}
	return false
}

// fromLoopbackPeer reports whether the TCP peer is loopback and the request was
// not relayed. It reads r.RemoteAddr, never X-Forwarded-For, and treats any
// forwarding header as remote: a reverse proxy on the same host connects from
// loopback on behalf of the whole internet.
func fromLoopbackPeer(r *http.Request) bool {
	for _, h := range []string{"Forwarded", "X-Forwarded-For", "X-Real-IP", "CF-Connecting-IP"} {
		if r.Header.Get(h) != "" {
			return false
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// GetSetupStatus checks the current setup status
func (h *SetupHandler) GetSetupStatus(w http.ResponseWriter, r *http.Request) {
	status, err := h.setupService.GetSetupStatus(r.Context())
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to get setup status", err)
		return
	}

	resp.Success(w, status, "Setup status retrieved successfully")
}

func (h *SetupHandler) CompleteSetup(w http.ResponseWriter, r *http.Request) {
	if h.guardSetupMutation(w, r) {
		return
	}

	response, err := h.setupService.CompleteSetup(r.Context()) // nosemgrep
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to complete setup", err)
		return
	}

	resp.Success(w, response, "Setup completed successfully")
}

func (h *SetupHandler) RegisterControlService(w http.ResponseWriter, r *http.Request) {
	if h.guardSetupMutation(w, r) {
		return
	}

	var req RegisterControlServiceRequestDTO

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}

	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	response, err := h.setupService.RegisterControlService(r.Context(), req) // nosemgrep
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to register control service", err)
		return
	}

	resp.Created(w, response, "Control service registered successfully")
}

// CreateTenant creates the initial tenant and runs all seeders
func (h *SetupHandler) CreateTenant(w http.ResponseWriter, r *http.Request) {
	if h.guardSetupMutation(w, r) {
		return
	}

	var req CreateTenantRequestDTO

	// Validate body payload
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}

	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	// Create tenant
	response, err := h.setupService.CreateTenant(r.Context(), req) // nosemgrep
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to create tenant", err)
		return
	}

	resp.Created(w, response.Tenant, "Tenant created successfully")
}

// CreateAdmin creates the initial admin user
func (h *SetupHandler) CreateAdmin(w http.ResponseWriter, r *http.Request) {
	if h.guardSetupMutation(w, r) {
		return
	}

	var req CreateAdminRequestDTO

	// Validate body payload
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}

	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	// Create admin
	response, err := h.setupService.CreateAdmin(r.Context(), req) // nosemgrep
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to create admin", err)
		return
	}

	resp.Created(w, response.User, "Admin user created successfully")
}
