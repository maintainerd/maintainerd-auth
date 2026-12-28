package oauth

import (
	"html/template"
	"net/http"
	"net/url"
	"strings"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/cookie"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// OAuthSessionHandler handles RP-Initiated Logout and Back-Channel Logout.
type OAuthSessionHandler struct {
	sessionService OAuthSessionService
}

// NewOAuthSessionHandler creates a new OAuthSessionHandler.
func NewOAuthSessionHandler(sessionService OAuthSessionService) *OAuthSessionHandler {
	return &OAuthSessionHandler{sessionService: sessionService}
}

// EndSession handles GET /oauth/end_session and POST /oauth/end_session
// (OIDC Session Management 1.0 §5, RP-Initiated Logout).
func (h *OAuthSessionHandler) EndSession(w http.ResponseWriter, r *http.Request) {
	var idTokenHint, clientID, postLogoutRedirectURI, state string

	if r.Method == http.MethodPost {
		if err := r.ParseForm(); err != nil {
			apperror.NewOAuthInvalidRequest("invalid form data").WriteJSON(w)
			return
		}
		idTokenHint = r.FormValue("id_token_hint")
		clientID = r.FormValue("client_id")
		postLogoutRedirectURI = r.FormValue("post_logout_redirect_uri")
		state = r.FormValue("state")
	} else {
		q := r.URL.Query()
		idTokenHint = q.Get("id_token_hint")
		clientID = q.Get("client_id")
		postLogoutRedirectURI = q.Get("post_logout_redirect_uri")
		state = q.Get("state")
	}

	req := OAuthEndSessionRequestDTO{
		IDTokenHint:           idTokenHint,
		ClientID:              clientID,
		PostLogoutRedirectURI: postLogoutRedirectURI,
		State:                 state,
	}

	// Collected before the session ends: they are the RPs it authenticated to.
	frontchannel := h.sessionService.FrontchannelLogoutURIs(r.Context(), req)

	if len(frontchannel) > 0 && wantsJSON(r) {
		// Only a document may frame the RPs' logout URIs: end nothing yet.
		writeEndSessionJSON(w, "")
		return
	}

	redirectURI, oerr := h.sessionService.EndSession(r.Context(), req)
	if oerr != nil {
		// The browser arrives here by top-level navigation, so a JSON body is a
		// dead end. The hosted login's /logout page explains it, branded. The
		// session is NOT ended and nothing is sent to an unvalidated URI
		// (UIX-105).
		sendAfterEndSession(w, r, logoutLandingURL(r, clientID, oerr.Code))
		return
	}

	// RP-Initiated Logout must end the browser session, not just revoke refresh
	// tokens. Clear the auth cookies (access / id / refresh) so the authorize
	// endpoint no longer sees a live session and the user is truly logged out.
	cookie.ClearAuthCookies(w)

	// No post_logout_redirect_uri (allowed by the spec): rest on the hosted
	// login's branded /logout page, never on a JSON document (UIX-105).
	if redirectURI == "" {
		redirectURI = logoutLandingURL(r, clientID, "")
	}

	if len(frontchannel) > 0 {
		writeFrontchannelLogoutPage(w, frontchannel, redirectURI)
		return
	}

	sendAfterEndSession(w, r, redirectURI)
}

// wantsJSON is true for the hosted login page's own fetch. A browser navigation
// never names application/json, and a relying party may send the browser here
// directly, so the redirect stays the default.
func wantsJSON(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept"), "application/json")
}

// sendAfterEndSession sends the browser to target. The hosted login page gets
// it as JSON and navigates itself, so that a failure of this endpoint is an
// error it can show and not the document the browser renders (UIX-252).
func sendAfterEndSession(w http.ResponseWriter, r *http.Request, target string) {
	if wantsJSON(r) {
		writeEndSessionJSON(w, target)
		return
	}
	// Safe: target is the logout landing page or an exact match of the client's registered logout_uri (validateClientPostLogoutRedirect).
	http.Redirect(w, r, target, http.StatusFound) // #nosec G710 -- see above // nosemgrep
}

func writeEndSessionJSON(w http.ResponseWriter, target string) {
	w.Header().Set("Cache-Control", "no-store")
	resp.Success(w, OAuthEndSessionResponseDTO{RedirectURI: target}, "Continue the sign-out")
}

// logoutLandingURL is the hosted login's /logout page on the request's own
// identity host (tenant subdomain or the bare system host), with the client
// kept for "Sign in again" and an error code when the logout was refused.
func logoutLandingURL(r *http.Request, clientID, errCode string) string {
	tenantName, isSystem := "", true
	if rt, ok := middleware.RequestTenantFromContext(r.Context()); ok && rt.OK {
		tenantName, isSystem = rt.Slug, rt.IsSystem
	}
	q := url.Values{}
	if clientID != "" {
		q.Set("client_id", clientID)
	}
	if errCode != "" {
		q.Set("error", errCode)
	}
	landing := shared.FrontendURL(shared.FrontendSurfaceIdentity, tenantName, isSystem, "/logout")
	if len(q) > 0 {
		landing += "?" + q.Encode()
	}
	return landing
}

// BackchannelLogout handles POST /oauth/logout/backchannel
// (OIDC Back-Channel Logout 1.0 §2.5).
func (h *OAuthSessionHandler) BackchannelLogout(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		apperror.NewOAuthInvalidRequest("invalid form data").WriteJSON(w)
		return
	}

	req := OAuthBackchannelLogoutRequestDTO{
		LogoutToken: r.FormValue("logout_token"),
	}

	if err := req.Validate(); err != nil {
		writeOAuthValidationError(w, err)
		return
	}

	if oerr := h.sessionService.BackchannelLogout(r.Context(), req); oerr != nil {
		oerr.WriteJSON(w)
		return
	}

	w.WriteHeader(http.StatusOK)
}

// frontchannelLogoutPage renders each RP's front-channel logout URI in a hidden
// iframe (OIDC Front-Channel Logout 1.0 §3), then sends the browser on to the
// post-logout redirect (or says it is signed out). No script: a meta refresh
// gives the frames time to load, as Keycloak's logout page does.
var frontchannelLogoutPage = template.Must(template.New("fcl").Parse(`<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Signing out</title>
{{if .Redirect}}<meta http-equiv="refresh" content="2;url={{.Redirect}}">{{end}}
<style>body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;font-family:system-ui,-apple-system,"Segoe UI",sans-serif;background:#f8fafc;color:#0f172a}main{text-align:center;padding:2rem}p{color:#475569}a{color:inherit}@media (prefers-color-scheme:dark){body{background:#0b1120;color:#e2e8f0}p{color:#94a3b8}}</style>
</head><body><main role="status">
<h1 style="font-size:1.25rem;font-weight:600">{{if .Redirect}}Signing you out…{{else}}You have been signed out.{{end}}</h1>
{{range .URIs}}<iframe src="{{.}}" style="display:none" width="0" height="0" title="logout"></iframe>
{{end}}{{if .Redirect}}<p><a href="{{.Redirect}}">Continue</a></p>{{end}}
</main></body></html>`))

func writeFrontchannelLogoutPage(w http.ResponseWriter, uris []string, redirect string) {
	origins := make([]string, 0, len(uris))
	for _, u := range uris {
		if p, err := url.Parse(u); err == nil {
			origins = append(origins, p.Scheme+"://"+p.Host)
		}
	}
	// This page alone may frame the RPs' logout URIs; nothing else is allowed.
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-src "+strings.Join(origins, " ")+"; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_ = frontchannelLogoutPage.Execute(w, struct {
		URIs     []string
		Redirect string
	}{uris, redirect})
}
