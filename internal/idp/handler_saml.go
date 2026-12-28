package idp

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
)

// InitiateSAML begins a SAML SSO flow by redirecting the browser to the IdP.
//
// GET /federation/saml/initiate?provider_identifier=...&client_id=...&redirect_uri=...&code_challenge=...&code_challenge_method=S256
func (h *FederationHandler) InitiateSAML(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	providerIdentifier := q.Get("provider_identifier")
	clientID := q.Get("client_id")
	redirectURI := q.Get("redirect_uri")
	codeChallenge := q.Get("code_challenge")

	if providerIdentifier == "" || clientID == "" || redirectURI == "" || codeChallenge == "" {
		resp.Error(w, http.StatusBadRequest, "provider_identifier, client_id, redirect_uri and code_challenge are required")
		return
	}
	if q.Get("code_challenge_method") != crypto.PKCEChallengeMethodS256 {
		resp.Error(w, http.StatusBadRequest, "code_challenge_method must be S256")
		return
	}

	result, err := h.federationSvc.InitiateSAMLSSO(r.Context(), SAMLInitiateInput{
		ProviderIdentifier: providerIdentifier,
		ClientID:           clientID,
		RedirectURI:        redirectURI,
		CodeChallenge:      codeChallenge,
	})
	if err != nil {
		resp.HandleServiceError(w, r, "SAML initiation failed", err)
		return
	}

	http.Redirect(w, r, result.RedirectURL, http.StatusFound) // nosemgrep
}

// SAMLCallback is the Assertion Consumer Service (ACS) endpoint. The IdP
// HTTP-POSTs the SAMLResponse here after the user authenticates.
//
// POST /federation/saml/acs/{provider_identifier}
func (h *FederationHandler) SAMLCallback(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		resp.Error(w, http.StatusBadRequest, "failed to parse form")
		return
	}

	relayState := r.FormValue("RelayState")
	if relayState == "" {
		resp.Error(w, http.StatusBadRequest, "missing RelayState")
		return
	}

	result, err := h.federationSvc.HandleSAMLResponse(r.Context(), r.PostForm.Get("SAMLResponse"), relayState)
	if err != nil {
		resp.HandleServiceError(w, r, "SAML callback failed", err)
		return
	}

	http.Redirect(w, r, result.RedirectURI, http.StatusFound) // #nosec G710 -- the registered redirect_uri of the pending request // nosemgrep
}

// ExchangeSAMLCode exchanges a short-lived SAML code for access/ID/refresh tokens.
//
// POST /federation/saml/exchange
func (h *FederationHandler) ExchangeSAMLCode(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code         string `json:"code"`
		ClientID     string `json:"client_id"`
		CodeVerifier string `json:"code_verifier"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}
	if req.Code == "" || req.ClientID == "" || req.CodeVerifier == "" {
		resp.Error(w, http.StatusBadRequest, "code, client_id and code_verifier are required")
		return
	}

	result, err := h.federationSvc.ExchangeSAMLCode(r.Context(), SAMLExchangeInput{Code: req.Code, ClientID: req.ClientID, CodeVerifier: req.CodeVerifier})
	if err != nil {
		resp.HandleServiceError(w, r, "SAML code exchange failed", err)
		return
	}

	resp.Success(w, result, "")
}

// InitiateSAMLLogout begins SP-initiated SAML Single Logout by redirecting the
// browser to the IdP's SLO endpoint. Local sessions are already revoked by the
// time this redirect is issued.
//
// GET|POST /federation/saml/logout?provider_identifier=…&id_token_hint=…&client_id=…&post_logout_redirect_uri=…
func (h *FederationHandler) InitiateSAMLLogout(w http.ResponseWriter, r *http.Request) {
	// The parameters arrive either as a query string (the browser navigates
	// here) or as a form POST, mirroring OIDC RP-Initiated Logout. ParseForm
	// populates r.Form from both, so one read covers both shapes.
	if err := r.ParseForm(); err != nil {
		resp.Error(w, http.StatusBadRequest, "failed to parse request")
		return
	}

	in := SAMLLogoutInitiateInput{
		ProviderIdentifier:    r.Form.Get("provider_identifier"),
		ClientID:              r.Form.Get("client_id"),
		IDTokenHint:           r.Form.Get("id_token_hint"),
		PostLogoutRedirectURI: r.Form.Get("post_logout_redirect_uri"),
	}
	if in.ProviderIdentifier == "" || in.IDTokenHint == "" {
		resp.Error(w, http.StatusBadRequest, "provider_identifier and id_token_hint are required")
		return
	}

	result, err := h.federationSvc.InitiateSAMLLogout(r.Context(), in)
	if err != nil {
		resp.HandleServiceError(w, r, "SAML logout failed", err)
		return
	}

	http.Redirect(w, r, result.RedirectURL, http.StatusFound) // nosemgrep
}

// OIDCBackchannelLogout receives an upstream OpenID provider's back-channel
// logout token (OIDC Back-Channel Logout 1.0 §2.5): 200 on success, 400
// {"error":"invalid_request"} otherwise, never a redirect.
//
// POST /federation/oidc/backchannel-logout/{provider_identifier}
func (h *FederationHandler) OIDCBackchannelLogout(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil {
		apperror.NewOAuthInvalidRequest("invalid form data").WriteJSON(w)
		return
	}
	err := h.federationSvc.HandleOIDCBackchannelLogout(r.Context(), chi.URLParam(r, "provider_identifier"), r.PostForm.Get("logout_token"))
	if err != nil {
		var internal *apperror.InternalError
		if errors.As(err, &internal) {
			apperror.NewOAuthServerError("logout could not be processed").WriteJSON(w)
			return
		}
		apperror.NewOAuthInvalidRequest("logout_token is invalid").WriteJSON(w)
		return
	}
	w.WriteHeader(http.StatusOK)
}

// SAMLSingleLogout is the Single Logout endpoint published in our SP metadata.
// It consumes both the IdP's LogoutResponse (finishing a logout we started) and
// an IdP-initiated LogoutRequest (which it answers with a LogoutResponse).
//
// GET|POST /federation/saml/slo/{provider_identifier}
func (h *FederationHandler) SAMLSingleLogout(w http.ResponseWriter, r *http.Request) {
	identifier := chi.URLParam(r, "provider_identifier")
	if identifier == "" {
		resp.Error(w, http.StatusBadRequest, "provider_identifier is required")
		return
	}

	if r.Method == http.MethodPost {
		if err := r.ParseForm(); err != nil {
			resp.Error(w, http.StatusBadRequest, "failed to parse form")
			return
		}
	}
	result, err := h.federationSvc.HandleSAMLSingleLogout(r.Context(), SAMLSingleLogoutInput{
		ProviderIdentifier: identifier, RawQuery: r.URL.RawQuery, Form: r.PostForm,
	})
	if err != nil {
		resp.HandleServiceError(w, r, "SAML single logout failed", err)
		return
	}

	if result.RedirectURL != "" {
		http.Redirect(w, r, result.RedirectURL, http.StatusFound)
		return
	}
	resp.Success(w, nil, "logged out")
}

// SAMLMetadata serves the SP metadata XML for the given provider.
//
// GET /federation/saml/metadata/{provider_identifier}
func (h *FederationHandler) SAMLMetadata(w http.ResponseWriter, r *http.Request) {
	identifier := chi.URLParam(r, "provider_identifier")
	if identifier == "" {
		resp.Error(w, http.StatusBadRequest, "provider_identifier is required")
		return
	}

	xmlBytes, err := h.federationSvc.SAMLMetadata(r.Context(), identifier)
	if err != nil {
		resp.HandleServiceError(w, r, "SAML metadata failed", err)
		return
	}

	w.Header().Set("Content-Type", "application/samlmetadata+xml")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(xmlBytes) //nolint:gosec // G705: fixed or allow-listed Content-Type, global nosniff and CSP // nosemgrep
}
