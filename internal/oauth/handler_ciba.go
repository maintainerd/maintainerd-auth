package oauth

import (
	"net/http"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
)

// OAuthCIBAHandler handles Client-Initiated Backchannel Authentication.
type OAuthCIBAHandler struct {
	cibaService OAuthCIBAService
}

// NewOAuthCIBAHandler creates a new OAuthCIBAHandler.
func NewOAuthCIBAHandler(cibaService OAuthCIBAService) *OAuthCIBAHandler {
	return &OAuthCIBAHandler{cibaService: cibaService}
}

// Initiate handles POST /oauth/ciba.
func (h *OAuthCIBAHandler) Initiate(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		apperror.NewOAuthInvalidRequest("invalid form data").WriteJSON(w)
		return
	}

	req := OAuthCIBARequestDTO{
		Scope:          r.FormValue("scope"),
		LoginHint:      r.FormValue("login_hint"),
		BindingMessage: r.FormValue("binding_message"),
		Audience:       r.FormValue("audience"),
		Resource:       r.FormValue("resource"),
		ClientID:       r.FormValue("client_id"),
		ClientSecret:   r.FormValue("client_secret"),
	}

	// Credentials first: a client_secret_basic client sends client_id only in the
	// Authorization header (RFC 6749 §2.3.1).
	creds := extractOAuthClientCredentials(r, req.ClientID, req.ClientSecret)
	req.ClientID = creds.ClientID

	if err := req.Validate(); err != nil {
		writeOAuthValidationError(w, err)
		return
	}

	result, oerr := h.cibaService.Initiate(r.Context(), req, creds)
	if oerr != nil {
		oerr.WriteJSON(w)
		return
	}

	writeOAuthJSON(w, http.StatusOK, result)
}

// ExchangeToken handles POST /oauth/token with grant_type=urn:openid:params:grant-type:ciba.
func (h *OAuthCIBAHandler) ExchangeToken(w http.ResponseWriter, r *http.Request) {
	req := OAuthCIBATokenRequestDTO{
		AuthReqID:    r.FormValue("auth_req_id"),
		ClientID:     r.FormValue("client_id"),
		ClientSecret: r.FormValue("client_secret"),
	}

	// Credentials first: a client_secret_basic client sends client_id only in the
	// Authorization header (RFC 6749 §2.3.1).
	creds := extractOAuthClientCredentials(r, req.ClientID, req.ClientSecret)
	req.ClientID = creds.ClientID

	if err := req.Validate(); err != nil {
		writeOAuthValidationError(w, err)
		return
	}

	result, oerr := h.cibaService.ExchangeToken(r.Context(), req, creds)
	if oerr != nil {
		oerr.WriteJSON(w)
		return
	}

	writeOAuthJSON(w, http.StatusOK, result)
}

// ApproveRequest handles POST /oauth/ciba/approve (authenticated user approves).
func (h *OAuthCIBAHandler) ApproveRequest(w http.ResponseWriter, r *http.Request) {
	auth := middleware.AuthFromRequest(r)
	// The tenant is as load-bearing as the user: the service binds the request to
	// (user, tenant), so a caller with no resolved tenant cannot be authorized.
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

	authReqID := r.FormValue("auth_req_id")
	if authReqID == "" {
		resp.Error(w, http.StatusBadRequest, "auth_req_id is required")
		return
	}

	if oerr := h.cibaService.ApproveRequest(r.Context(), authReqID, user.UserID, tenant.TenantID); oerr != nil {
		oerr.WriteJSON(w)
		return
	}

	resp.Success(w, nil, "request approved")
}

// DescribeRequest handles GET /oauth/ciba/lookup?auth_req_id= : the pending
// request and its server-side binding message, shown before Approve (UIX-108).
func (h *OAuthCIBAHandler) DescribeRequest(w http.ResponseWriter, r *http.Request) {
	auth := middleware.AuthFromRequest(r)
	tenant := tenancy.FromContext(r.Context())
	if auth.User == nil || tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "authentication required")
		return
	}
	authReqID := r.URL.Query().Get("auth_req_id")
	if authReqID == "" {
		resp.Error(w, http.StatusBadRequest, "auth_req_id is required")
		return
	}
	pending, oerr := h.cibaService.DescribeRequest(r.Context(), authReqID, auth.User.UserID, tenant.TenantID)
	if oerr != nil {
		oerr.WriteJSON(w)
		return
	}
	resp.Success(w, pending, "pending authentication request")
}

// DenyRequest handles POST /oauth/ciba/deny (authenticated user denies).
func (h *OAuthCIBAHandler) DenyRequest(w http.ResponseWriter, r *http.Request) {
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

	authReqID := r.FormValue("auth_req_id")
	if authReqID == "" {
		resp.Error(w, http.StatusBadRequest, "auth_req_id is required")
		return
	}

	if oerr := h.cibaService.DenyRequest(r.Context(), authReqID, user.UserID, tenant.TenantID); oerr != nil {
		oerr.WriteJSON(w)
		return
	}

	resp.Success(w, nil, "request denied")
}
