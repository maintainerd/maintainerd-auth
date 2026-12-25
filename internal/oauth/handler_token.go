package oauth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/dpop"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// OAuthTokenHandler handles the OAuth 2.0 token, revocation, and
// introspection endpoints.
type OAuthTokenHandler struct {
	tokenService OAuthTokenService
	dpopStore    dpop.JTIStore
	// nonceIssuer + dpopResolver enable the RFC 9449 §8 DPoP server-nonce gate
	// for clients with dpop_required=TRUE. Both nil → gate disabled (default).
	nonceIssuer  *dpop.StoreNonceManager
	dpopResolver DPoPRequirementResolver
}

// NewOAuthTokenHandler creates a new OAuthTokenHandler.
func NewOAuthTokenHandler(tokenService OAuthTokenService, dpopStore dpop.JTIStore) *OAuthTokenHandler {
	return &OAuthTokenHandler{tokenService: tokenService, dpopStore: dpopStore}
}

// SetDPoPNonceGate installs the store-backed DPoP nonce manager and the client
// DPoP-requirement resolver used by the token endpoint's RFC 9449 §8 nonce gate.
// When either is nil the gate is disabled. Call once at startup.
func (h *OAuthTokenHandler) SetDPoPNonceGate(nonceIssuer *dpop.StoreNonceManager, resolver DPoPRequirementResolver) {
	h.nonceIssuer = nonceIssuer
	h.dpopResolver = resolver
}

// Token handles POST /oauth/token (RFC 6749 §4.1.3, §6, §4.4). The
// request body is application/x-www-form-urlencoded.
func (h *OAuthTokenHandler) Token(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		oerr := apperror.NewOAuthInvalidRequest("malformed request body")
		oerr.WriteJSON(w)
		return
	}

	req := OAuthTokenRequestDTO{
		GrantType:           r.PostFormValue("grant_type"),
		Code:                r.PostFormValue("code"),
		RedirectURI:         r.PostFormValue("redirect_uri"),
		CodeVerifier:        r.PostFormValue("code_verifier"),
		RefreshToken:        r.PostFormValue("refresh_token"),
		Scope:               r.PostFormValue("scope"),
		Audience:            r.PostFormValue("audience"),
		Resource:            r.PostFormValue("resource"),
		ClientID:            r.PostFormValue("client_id"),
		ClientSecret:        r.PostFormValue("client_secret"),
		ClientAssertionType: r.PostFormValue("client_assertion_type"),
		ClientAssertion:     r.PostFormValue("client_assertion"),
	}

	if err := req.Validate(); err != nil {
		oerr := apperror.NewOAuthInvalidRequest(err.Error())
		oerr.WriteJSON(w)
		return
	}

	dpopProof := middleware.DPoPProof(r)
	// Validate whenever a proof is presented. The old `&& h.dpopStore != nil` guard
	// meant that with no store wired — which was the shipped configuration — the
	// proof was accepted unread and req.DPoPThumbprint stayed empty, so the issued
	// token carried no cnf.jkt. A client that asked for DPoP got an unbound bearer
	// token and no error.
	if dpopProof != "" {
		requestURL := middleware.DPoPPublicURL(r, "/api/v1/oauth/token")
		claims, err := dpop.ValidateProof(r.Context(), dpopProof, "POST", requestURL, "", h.dpopStore)
		if err != nil {
			// RFC 9449 §5: invalid_dpop_proof is its own error code.
			oerr := &apperror.OAuthError{Code: "invalid_dpop_proof", Description: err.Error(), StatusCode: http.StatusBadRequest}
			oerr.WriteJSON(w)
			return
		}
		req.DPoPThumbprint = claims.Thumbprint
	}

	creds := extractClientCredentials(r, req)

	// DPoP server-nonce gate (RFC 9449 §8) — only for clients with
	// dpop_required=TRUE. When the client requires DPoP and the proof carries no
	// valid server nonce, issue one and reply 400 use_dpop_nonce so the client
	// retries with the nonce in its proof.
	if h.enforceDPoPNonce(w, r, creds) {
		return
	}

	result, oerr := h.tokenService.Exchange(r.Context(), req, creds)
	if oerr != nil {
		oerr.WriteJSON(w)
		return
	}

	writeTokenResponse(w, result)
}

// enforceDPoPNonce runs the RFC 9449 §8 server-nonce gate. It returns true when
// it has written a response (the caller must stop). It is a no-op (returns
// false) when the gate is not configured, the client cannot be resolved, or the
// client does not require DPoP.
func (h *OAuthTokenHandler) enforceDPoPNonce(w http.ResponseWriter, r *http.Request, creds OAuthClientCredentials) bool {
	if h.nonceIssuer == nil || h.dpopResolver == nil {
		return false
	}
	requirement, ok := h.dpopRequirement(r.Context(), creds.ClientID)
	if !ok || !requirement.Required {
		return false
	}

	nonce := dpop.ExtractProofNonce(middleware.DPoPProof(r))
	if nonce != "" && h.nonceIssuer.ConsumeNonce(r.Context(), nonce) == nil {
		return false // valid single-use nonce consumed → proceed
	}

	newNonce, err := h.nonceIssuer.IssueNonce(r.Context(), requirement.TenantID, requirement.InternalClientID)
	if err != nil {
		apperror.NewOAuthServerError("failed to issue DPoP nonce").WriteJSON(w)
		return true
	}
	w.Header().Set("DPoP-Nonce", newNonce)
	// No proof at all is not a nonce problem; the nonce still goes along for the retry.
	if middleware.DPoPProof(r) == "" {
		(&apperror.OAuthError{Code: "invalid_dpop_proof", Description: "this client must send a DPoP proof", StatusCode: http.StatusBadRequest}).WriteJSON(w)
		return true
	}
	apperror.NewOAuthUseDPoPNonce("a valid DPoP nonce is required; retry with the provided nonce").WriteJSON(w)
	return true
}

// dpopRequirement answers from the client row the tenant gates ahead of this
// endpoint have read already (DAT-028), and looks it up when no gate read it.
func (h *OAuthTokenHandler) dpopRequirement(ctx context.Context, clientID string) (DPoPRequirement, bool) {
	gate, tenantID, ok := middleware.GateClientFromContext(ctx, clientID)
	if !ok {
		return h.dpopResolver.ResolveDPoPRequirement(ctx, clientID)
	}
	return DPoPRequirement{Required: gate.DPoPRequired, TenantID: tenantID, InternalClientID: gate.ID}, gate.Status == shared.StatusActive
}

// Revoke handles POST /oauth/revoke (RFC 7009). The request body is
// application/x-www-form-urlencoded.
func (h *OAuthTokenHandler) Revoke(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		oerr := apperror.NewOAuthInvalidRequest("malformed request body")
		oerr.WriteJSON(w)
		return
	}

	req := OAuthRevokeRequestDTO{
		Token:         r.PostFormValue("token"),
		TokenTypeHint: r.PostFormValue("token_type_hint"),
		ClientID:      r.PostFormValue("client_id"),
		ClientSecret:  r.PostFormValue("client_secret"),
	}

	if err := req.Validate(); err != nil {
		oerr := apperror.NewOAuthInvalidRequest(err.Error())
		oerr.WriteJSON(w)
		return
	}

	creds := extractClientCredentials(r, OAuthTokenRequestDTO{
		ClientID:     req.ClientID,
		ClientSecret: req.ClientSecret,
	})

	oerr := h.tokenService.Revoke(r.Context(), req, creds)
	if oerr != nil {
		oerr.WriteJSON(w)
		return
	}

	// RFC 7009 §2.2: respond with 200 OK and empty body.
	w.WriteHeader(http.StatusOK)
}

// Introspect handles POST /oauth/introspect (RFC 7662). The request body is
// application/x-www-form-urlencoded. Client authentication is required per
// RFC 7662 §2.1.
func (h *OAuthTokenHandler) Introspect(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		oerr := apperror.NewOAuthInvalidRequest("malformed request body")
		oerr.WriteJSON(w)
		return
	}

	req := OAuthIntrospectRequestDTO{
		Token:         r.PostFormValue("token"),
		TokenTypeHint: r.PostFormValue("token_type_hint"),
		ClientID:      r.PostFormValue("client_id"),
		ClientSecret:  r.PostFormValue("client_secret"),
	}

	if err := req.Validate(); err != nil {
		oerr := apperror.NewOAuthInvalidRequest(err.Error())
		oerr.WriteJSON(w)
		return
	}

	creds := extractClientCredentials(r, OAuthTokenRequestDTO{
		ClientID:            req.ClientID,
		ClientSecret:        req.ClientSecret,
		ClientAssertionType: r.PostFormValue("client_assertion_type"),
		ClientAssertion:     r.PostFormValue("client_assertion"),
	})

	result, oerr := h.tokenService.Introspect(r.Context(), req, creds)
	if oerr != nil {
		oerr.WriteJSON(w)
		return
	}

	writeOAuthJSON(w, http.StatusOK, result)
}

// ──────────────────────────────────────────────────────────────────────────────
// Helpers
// ──────────────────────────────────────────────────────────────────────────────

// extractClientCredentials is extractOAuthClientCredentials for the token,
// revoke and introspect handlers.
func extractClientCredentials(r *http.Request, req OAuthTokenRequestDTO) OAuthClientCredentials {
	return extractOAuthClientCredentials(r, req.ClientID, req.ClientSecret)
}

// parseBasicAuth extracts the username and password from an HTTP Basic
// Authorization header. Returns ("", "", false) when no valid header is present.
func parseBasicAuth(r *http.Request) (string, string, bool) {
	auth := r.Header.Get("Authorization")
	if auth == "" {
		return "", "", false
	}

	const prefix = "Basic "
	if !strings.HasPrefix(auth, prefix) {
		return "", "", false
	}

	decoded, err := base64.StdEncoding.DecodeString(auth[len(prefix):])
	if err != nil {
		return "", "", false
	}

	parts := strings.SplitN(string(decoded), ":", 2)
	if len(parts) != 2 {
		return "", "", false
	}

	// RFC 6749 §2.3.1: both halves are form-urlencoded before Basic encoding, so
	// a secret containing %, +, or : must be decoded here (OAU-024).
	id, err := url.QueryUnescape(parts[0])
	if err != nil {
		return "", "", false
	}
	secret, err := url.QueryUnescape(parts[1])
	if err != nil {
		return "", "", false
	}
	return id, secret, true
}

// writeTokenResponse writes the token response with the required OAuth 2.0
// cache headers.
func writeTokenResponse(w http.ResponseWriter, result *OAuthTokenResult) {
	resp := OAuthTokenResponseDTO{
		AccessToken:  result.AccessToken,
		TokenType:    result.TokenType,
		ExpiresIn:    result.ExpiresIn,
		RefreshToken: result.RefreshToken,
		IDToken:      result.IDToken,
		Scope:        result.Scope,
	}
	writeOAuthJSON(w, http.StatusOK, resp)
}

// writeOAuthJSON writes a JSON response with OAuth-required cache headers.
func writeOAuthJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
