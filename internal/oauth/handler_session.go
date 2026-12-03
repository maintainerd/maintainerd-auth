package oauth

import (
	"html/template"
	"net/http"
	"net/url"
	"strings"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/cookie"
	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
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

	redirectURI, oerr := h.sessionService.EndSession(r.Context(), req)
	if oerr != nil {
		oerr.WriteJSON(w)
		return
	}

	// RP-Initiated Logout must end the browser session, not just revoke refresh
	// tokens. Clear the auth cookies (access / id / refresh) so the authorize
	// endpoint no longer sees a live session and the user is truly logged out.
	cookie.ClearAuthCookies(w)

	if len(frontchannel) > 0 {
		writeFrontchannelLogoutPage(w, frontchannel, redirectURI)
		return
	}

	if redirectURI != "" {
		http.Redirect(w, r, redirectURI, http.StatusFound) // nosemgrep
		return
	}

	resp.Success(w, nil, "session ended")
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
<html lang="en"><head><meta charset="utf-8"><title>Signing out</title>
{{if .Redirect}}<meta http-equiv="refresh" content="2;url={{.Redirect}}">{{end}}
</head><body style="font-family:sans-serif;text-align:center;padding-top:3em">
<p>{{if .Redirect}}Signing you out…{{else}}You have been signed out.{{end}}</p>
{{range .URIs}}<iframe src="{{.}}" style="display:none" width="0" height="0" title="logout"></iframe>
{{end}}{{if .Redirect}}<p><a href="{{.Redirect}}">Continue</a></p>{{end}}
</body></html>`))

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
