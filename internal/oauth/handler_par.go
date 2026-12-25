package oauth

import (
	"net/http"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/dpop"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
)

// OAuthPARHandler handles Pushed Authorization Requests (RFC 9126).
type OAuthPARHandler struct {
	parService OAuthPARService
	// dpopStore is the token endpoint's DPoP proof replay store, shared by route wiring.
	dpopStore dpop.JTIStore
}

// NewOAuthPARHandler creates a new OAuthPARHandler.
func NewOAuthPARHandler(parService OAuthPARService) *OAuthPARHandler {
	return &OAuthPARHandler{parService: parService}
}

// Push handles POST /oauth/par.
func (h *OAuthPARHandler) Push(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		apperror.NewOAuthInvalidRequest("invalid form data").WriteJSON(w)
		return
	}

	// RFC 9126 §2.1: request_uri MUST NOT be provided inside a pushed request, and
	// request objects are unsupported (request_parameter_supported=false), the
	// same refusal /oauth/authorize gives (OIDC Core §3.1.2.6).
	if r.Form.Has("request_uri") {
		apperror.NewOAuthInvalidRequest("request_uri must not be provided in a pushed authorization request").WriteJSON(w)
		return
	}
	if r.Form.Has("request") {
		(&apperror.OAuthError{
			Code:        "request_not_supported",
			Description: "request objects are not supported",
			StatusCode:  http.StatusBadRequest,
		}).WriteJSON(w)
		return
	}

	req := OAuthPARRequestDTO{
		ResponseType:        r.FormValue("response_type"),
		ClientID:            r.FormValue("client_id"),
		RedirectURI:         r.FormValue("redirect_uri"),
		Scope:               r.FormValue("scope"),
		State:               r.FormValue("state"),
		Nonce:               r.FormValue("nonce"),
		CodeChallenge:       r.FormValue("code_challenge"),
		CodeChallengeMethod: r.FormValue("code_challenge_method"),
		Audience:            r.FormValue("audience"),
		Resource:            r.FormValue("resource"),
		Prompt:              r.FormValue("prompt"),
		MaxAge:              r.FormValue("max_age"),
		ACRValues:           r.FormValue("acr_values"),
		LoginHint:           r.FormValue("login_hint"),
		UILocales:           r.FormValue("ui_locales"),
		IdpHint:             r.FormValue("idp_hint"),
		ScreenHint:          r.FormValue("screen_hint"),
		DPoPJKT:             r.Form.Get("dpop_jkt"),
	}

	// Credentials first: a client_secret_basic client sends client_id only in the
	// Authorization header (RFC 6749 §2.3.1).
	creds := extractOAuthClientCredentials(r, req.ClientID, r.FormValue("client_secret"))
	req.ClientID = creds.ClientID

	if err := req.Validate(); err != nil {
		writeOAuthValidationError(w, err)
		return
	}

	if oerr := h.bindDPoPProof(r, &req); oerr != nil {
		oerr.WriteJSON(w)
		return
	}

	result, oerr := h.parService.Push(r.Context(), req, creds)
	if oerr != nil {
		oerr.WriteJSON(w)
		return
	}

	// RFC 9126 §2.2: a stored pushed request is answered 201 Created.
	writeOAuthJSON(w, http.StatusCreated, result)
}

// bindDPoPProof binds the pushed request to the key of a DPoP proof sent with
// it, as dpop_jkt does; when both are sent they must name one key (RFC 9449 §10.1).
func (h *OAuthPARHandler) bindDPoPProof(r *http.Request, req *OAuthPARRequestDTO) *apperror.OAuthError {
	proof := middleware.DPoPProof(r)
	if proof == "" {
		return nil
	}
	claims, err := dpop.ValidateProof(r.Context(), proof, http.MethodPost, middleware.DPoPPublicURL(r, "/api/v1/oauth/par"), "", h.dpopStore)
	if err != nil {
		return &apperror.OAuthError{Code: "invalid_dpop_proof", Description: err.Error(), StatusCode: http.StatusBadRequest}
	}
	if req.DPoPJKT != "" && req.DPoPJKT != claims.Thumbprint {
		return &apperror.OAuthError{Code: "invalid_dpop_proof", Description: "the DPoP proof key does not match dpop_jkt", StatusCode: http.StatusBadRequest}
	}
	req.DPoPJKT = claims.Thumbprint
	return nil
}
