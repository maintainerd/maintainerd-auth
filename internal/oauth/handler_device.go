package oauth

import (
	"net/http"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
)

// OAuthDeviceHandler handles the Device Authorization Grant (RFC 8628).
type OAuthDeviceHandler struct {
	deviceService OAuthDeviceService
}

// NewOAuthDeviceHandler creates a new OAuthDeviceHandler.
func NewOAuthDeviceHandler(deviceService OAuthDeviceService) *OAuthDeviceHandler {
	return &OAuthDeviceHandler{deviceService: deviceService}
}

// Authorize handles POST /oauth/device_authorization.
func (h *OAuthDeviceHandler) Authorize(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		apperror.NewOAuthInvalidRequest("invalid form data").WriteJSON(w)
		return
	}

	req := OAuthDeviceAuthorizationRequestDTO{
		ClientID: r.FormValue("client_id"),
		Scope:    r.FormValue("scope"),
		Audience: r.FormValue("audience"),
		Resource: r.FormValue("resource"),
	}

	// Credentials first: a client_secret_basic client sends client_id only in the
	// Authorization header (RFC 6749 §2.3.1).
	creds := extractOAuthClientCredentials(r, req.ClientID, r.FormValue("client_secret"))
	req.ClientID = creds.ClientID

	if err := req.Validate(); err != nil {
		writeOAuthValidationError(w, err)
		return
	}

	result, oerr := h.deviceService.Authorize(r.Context(), req, creds)
	if oerr != nil {
		oerr.WriteJSON(w)
		return
	}

	writeOAuthJSON(w, http.StatusOK, result)
}

// VerifyUserCode handles POST /oauth/device (authenticated user submits user_code).
func (h *OAuthDeviceHandler) VerifyUserCode(w http.ResponseWriter, r *http.Request) {
	auth := middleware.AuthFromRequest(r)
	tenant := tenancy.FromContext(r.Context())
	// The tenant is part of the authorization decision (see authorizeDeviceActor),
	// so a caller whose tenant could not be resolved is refused rather than
	// defaulted.
	if auth.User == nil || tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "authentication required")
		return
	}
	user := auth.User

	if err := r.ParseForm(); err != nil {
		resp.Error(w, http.StatusBadRequest, "invalid form data")
		return
	}

	req := OAuthDeviceVerifyRequestDTO{
		UserCode: r.FormValue("user_code"),
	}

	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	if oerr := h.deviceService.VerifyUserCode(r.Context(), req, user.UserID, tenant.TenantID); oerr != nil {
		oerr.WriteJSON(w)
		return
	}

	resp.Success(w, nil, "device authorized")
}

// DescribeUserCode handles GET /oauth/device/lookup?user_code= : what the
// pending code would authorize, shown before Approve (UIX-108).
func (h *OAuthDeviceHandler) DescribeUserCode(w http.ResponseWriter, r *http.Request) {
	auth := middleware.AuthFromRequest(r)
	tenant := tenancy.FromContext(r.Context())
	if auth.User == nil || tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "authentication required")
		return
	}
	req := OAuthDeviceVerifyRequestDTO{UserCode: r.URL.Query().Get("user_code")}
	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}
	pending, oerr := h.deviceService.DescribeUserCode(r.Context(), req, tenant.TenantID)
	if oerr != nil {
		oerr.WriteJSON(w)
		return
	}
	resp.Success(w, pending, "pending device request")
}

// ExchangeDeviceToken handles POST /oauth/token with grant_type=urn:ietf:params:oauth:grant-type:device_code.
func (h *OAuthDeviceHandler) ExchangeDeviceToken(w http.ResponseWriter, r *http.Request) {
	req := OAuthDeviceTokenRequestDTO{
		DeviceCode:   r.FormValue("device_code"),
		ClientID:     r.FormValue("client_id"),
		ClientSecret: r.FormValue("client_secret"),
	}

	creds := extractOAuthClientCredentials(r, req.ClientID, req.ClientSecret)
	req.ClientID = creds.ClientID

	if err := req.Validate(); err != nil {
		writeOAuthValidationError(w, err)
		return
	}

	result, oerr := h.deviceService.ExchangeToken(r.Context(), req, creds)
	if oerr != nil {
		oerr.WriteJSON(w)
		return
	}

	writeOAuthJSON(w, http.StatusOK, result)
}

// DenyUserCode handles POST /oauth/device/deny (authenticated user denies the request).
func (h *OAuthDeviceHandler) DenyUserCode(w http.ResponseWriter, r *http.Request) {
	auth := middleware.AuthFromRequest(r)
	tenant := tenancy.FromContext(r.Context())
	if auth.User == nil || tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "authentication required")
		return
	}
	user := auth.User

	if err := r.ParseForm(); err != nil {
		resp.Error(w, http.StatusBadRequest, "invalid form data")
		return
	}

	req := OAuthDeviceVerifyRequestDTO{
		UserCode: r.FormValue("user_code"),
	}

	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	if oerr := h.deviceService.DenyUserCode(r.Context(), req, user.UserID, tenant.TenantID); oerr != nil {
		oerr.WriteJSON(w)
		return
	}

	resp.Success(w, nil, "device authorization denied")
}
