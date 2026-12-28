package oauth

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
)

// OAuthRegisterHandler handles Dynamic Client Registration (RFC 7591).
type OAuthRegisterHandler struct {
	registerService OAuthRegisterService
}

// NewOAuthRegisterHandler creates a new OAuthRegisterHandler.
func NewOAuthRegisterHandler(registerService OAuthRegisterService) *OAuthRegisterHandler {
	return &OAuthRegisterHandler{registerService: registerService}
}

// Register handles POST /oauth/register (RFC 7591 §3).
//
// The RFC's "initial access token" is the caller's own access token: the route
// is mounted behind JWT auth and the client:create permission, so registration
// is an authenticated, tenant-scoped operation rather than something anyone on
// the internet can do.
func (h *OAuthRegisterHandler) Register(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := registrationTenantID(r)
	if !ok {
		resp.Error(w, http.StatusUnauthorized, "authentication required")
		return
	}

	var req OAuthClientRegistrationRequestDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		invalidClientMetadata("invalid JSON body").WriteJSON(w)
		return
	}

	if err := req.Validate(); err != nil {
		registrationRefusal(err).WriteJSON(w)
		return
	}

	result, oerr := h.registerService.Register(r.Context(), req, tenantID)
	if oerr != nil {
		oerr.WriteJSON(w)
		return
	}

	writeOAuthJSON(w, http.StatusCreated, result)
}

// Read handles GET /oauth/register/{client_id} (RFC 7592 §2.1).
func (h *OAuthRegisterHandler) Read(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := registrationTenantID(r)
	if !ok {
		resp.Error(w, http.StatusUnauthorized, "authentication required")
		return
	}

	clientIdentifier := strings.TrimSpace(chi.URLParam(r, "client_id"))
	if clientIdentifier == "" {
		resp.Error(w, http.StatusBadRequest, "client_id is required")
		return
	}

	result, oerr := h.registerService.Read(r.Context(), clientIdentifier, tenantID)
	if oerr != nil {
		oerr.WriteJSON(w)
		return
	}

	writeOAuthJSON(w, http.StatusOK, result)
}

// registrationRefusal gives a failed validation the error code of RFC 7591
// §3.2.2: standard client libraries read that, not our own error envelope.
func registrationRefusal(err error) *apperror.OAuthError {
	var fields validation.Errors
	if errors.As(err, &fields) && fields["redirect_uris"] != nil {
		return invalidRedirectURI(err.Error())
	}
	return invalidClientMetadata(err.Error())
}

// registrationTenantID resolves the tenant a registration is scoped to. It comes
// from the authenticated caller and from nowhere else — a request-body or
// query-parameter tenant would let any caller register a client into any tenant.
func registrationTenantID(r *http.Request) (int64, bool) {
	auth := middleware.AuthFromRequest(r)
	tenant := tenancy.FromContext(r.Context())
	if auth.User == nil || tenant == nil || tenant.TenantID <= 0 {
		return 0, false
	}
	return tenant.TenantID, true
}
