package oauth

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/cookie"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
)

// OAuthAuthorizeHandler handles the OAuth 2.0 authorization and consent
// endpoints.
type OAuthAuthorizeHandler struct {
	authorizeService OAuthAuthorizeService
	// parService resolves an RFC 9126 request_uri. Optional: when it is nil the
	// authorization endpoint refuses request_uri outright rather than ignoring it.
	parService OAuthPARService
}

// NewOAuthAuthorizeHandler creates a new OAuthAuthorizeHandler.
func NewOAuthAuthorizeHandler(authorizeService OAuthAuthorizeService) *OAuthAuthorizeHandler {
	return &OAuthAuthorizeHandler{authorizeService: authorizeService}
}

// AttachPARService wires the PAR service into the authorization endpoint.
//
// POST /oauth/par minted a request_uri and RFC 8414 metadata advertised the
// endpoint, but /oauth/authorize never read the parameter and
// OAuthPARService.ConsumeRequestURI had no caller anywhere — PAR was a dead end
// that returned a handle no endpoint would accept. Route wiring calls this
// because both handlers are already constructed there (see OAuthPublicRoute).
func (h *OAuthAuthorizeHandler) AttachPARService(parService OAuthPARService) {
	h.parService = parService
}

// Authorize handles GET /oauth/authorize (RFC 6749 §4.1.1). It is session-aware:
// when the request carries a valid session it issues a code (or a consent
// challenge); when no session is present it validates the request enough to be
// safe and responds with login_required so the hosted identity app renders the
// login page, after which it re-issues the same request.
func (h *OAuthAuthorizeHandler) Authorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	req := OAuthAuthorizeRequestDTO{
		ResponseType:        q.Get("response_type"),
		ClientID:            q.Get("client_id"),
		RedirectURI:         q.Get("redirect_uri"),
		Scope:               q.Get("scope"),
		State:               q.Get("state"),
		Nonce:               q.Get("nonce"),
		IdpHint:             q.Get("idp_hint"),
		ScreenHint:          q.Get("screen_hint"),
		RegistrationFlow:    q.Get("registration_flow"),
		Prompt:              q.Get("prompt"),
		CodeChallenge:       q.Get("code_challenge"),
		CodeChallengeMethod: q.Get("code_challenge_method"),
		Audience:            q.Get("audience"),
		Resource:            q.Get("resource"),
		DPoPJKT:             q.Get("dpop_jkt"),
		RequestURI:          q.Get("request_uri"),
		Request:             q.Get("request"),
		ACRValues:           q.Get("acr_values"),
		MaxAge:              q.Get("max_age"),
		LoginHint:           q.Get("login_hint"),
		ResponseMode:        q.Get("response_mode"),
		UILocales:           q.Get("ui_locales"),
	}

	// RFC 9126 §4: a pushed request replaces the query parameters wholesale. The
	// pushed copy is the one the client authenticated for, so anything the caller
	// also put in the query string is discarded rather than merged — merging would
	// let an attacker who intercepts the request_uri append parameters the client
	// never pushed.
	isPushed := req.RequestURI != ""
	if isPushed {
		pushed, oerr := h.resolvePushedRequest(r, req)
		if oerr != nil {
			oerr.WriteJSON(w)
			return
		}
		req = *pushed
	}

	// OIDC Core 3.1.2.6: a request object is refused with request_not_supported,
	// returned to the client once its client_id and redirect_uri check out, not
	// shown as an OP error page. Validate keeps refusing it for every other path.
	if req.Request != "" && !isPushed {
		req.Request = ""
		if err := req.Validate(); err != nil {
			writeOAuthValidationError(w, err)
			return
		}
		if oerr := h.authorizeService.PrepareAuthorize(r.Context(), req); oerr != nil {
			writeAuthorizeError(w, r, req, oerr)
			return
		}
		notSupported := apperror.NewOAuthRequestNotSupported("request objects are not supported; use PAR (request_uri)")
		writeAuthorizeError(w, r, req, rpError(notSupported, req))
		return
	}

	if err := req.Validate(); err != nil {
		writeOAuthValidationError(w, err)
		return
	}

	// When idp_hint is present, the client is directing the user to a specific
	// upstream provider — start the broker leg unconditionally.
	if req.IdpHint != "" {
		if req.Prompt == promptNone {
			if oerr := h.authorizeService.PrepareAuthorize(r.Context(), req); oerr != nil {
				oerr.WriteJSON(w)
				return
			}
			interaction := apperror.NewOAuthInteractionRequired("the requested identity provider requires user interaction")
			writeAuthorizeError(w, r, req, rpError(interaction, req))
			return
		}
		result, oerr := h.authorizeService.StartBroker(r.Context(), req)
		if oerr != nil {
			oerr.WriteJSON(w)
			return
		}
		if result.BrowserBinding != "" {
			cookie.SetBrokerBindingCookie(w, result.BrowserBinding)
		}
		resp.Success(w, OAuthAuthorizeResponseDTO{RedirectURI: result.RedirectURI}, "Redirecting to identity provider")
		return
	}

	auth := middleware.AuthFromRequest(r)
	tenant := tenancy.FromContext(r.Context())
	if auth.User == nil || tenant == nil {
		// No session: validate the client + redirect_uri so we never render a
		// login page for an unknown client or an unregistered redirect, then ask
		// the identity app to log the user in.
		//
		// The request is persisted, bound to this browser, and its request_id
		// returned, so the interactive step resumes it via /authorize/continue.
		// Signup always needs that; a pushed (PAR) request does too, because its
		// single-use request_uri is already spent and cannot be re-run after
		// login (OAU-010). prompt=login re-runs nothing either (OAU-014).
		if req.ScreenHint == screenHintSignup || (isPushed && req.Prompt != promptNone) || promptWantsLogin(req.Prompt) {
			h.askForLoginAndResume(w, r, req)
			return
		}
		if oerr := h.authorizeService.PrepareAuthorize(r.Context(), req); oerr != nil {
			writeAuthorizeError(w, r, req, oerr)
			return
		}
		// Client and redirect_uri are validated: prompt=none never shows a login
		// page, it returns login_required to the client (OAU-013).
		loginErr := apperror.NewOAuthLoginRequired("authentication required")
		writeAuthorizeError(w, r, req, rpError(loginErr, req))
		return
	}

	// prompt=login / select_account: the existing session must not answer; the
	// user logs in again and ContinueAuthorize checks that the login is newer
	// than this request (OAU-014).
	if promptWantsLogin(req.Prompt) {
		h.askForLoginAndResume(w, r, req)
		return
	}

	result, oerr := h.authorizeService.Authorize(r.Context(), req, auth.User.UserID, tenant.TenantID)
	if oerr != nil {
		// The session exists but is too old for max_age: persist the request and
		// answer with its request_id, so the hosted login re-authenticates and
		// resumes it. A bare login_required sent the browser round in a loop:
		// login over a live session redirected straight back here (UIX-103).
		if oerr.Code == errCodeLoginRequired && req.Prompt != promptNone {
			h.askForLoginAndResume(w, r, req)
			return
		}
		writeAuthorizeError(w, r, req, oerr)
		return
	}

	if result.ConsentChallenge != "" {
		resp.Success(w, OAuthConsentRequiredResponseDTO{
			ConsentChallenge: result.ConsentChallenge,
		}, "Consent required")
		return
	}

	resp.Success(w, OAuthAuthorizeResponseDTO{
		RedirectURI: result.RedirectURI,
	}, "Authorization successful")
}

// askForLoginAndResume validates the request, persists it bound to this
// browser, and answers login_required with its request_id, so the interactive
// step resumes it via /authorize/continue.
func (h *OAuthAuthorizeHandler) askForLoginAndResume(w http.ResponseWriter, r *http.Request, req OAuthAuthorizeRequestDTO) {
	if oerr := h.authorizeService.PrepareAuthorize(r.Context(), req); oerr != nil {
		writeAuthorizeError(w, r, req, oerr)
		return
	}
	requestID, bindingSecret, oerr := h.authorizeService.PrepareAuthorizeSignup(r.Context(), req)
	if oerr != nil {
		oerr.WriteJSON(w)
		return
	}
	// Bind the pending request to this browser: the secret lives only in this
	// httpOnly cookie, and ContinueAuthorize requires it to match.
	cookie.SetAuthorizeBindingCookie(w, bindingSecret)
	loginErr := apperror.NewOAuthLoginRequired("authentication required")
	loginErr.RequestID = requestID
	loginErr.UILocales = req.UILocales
	loginErr.WriteJSON(w)
}

// writeAuthorizeError writes oerr, except for a client of another tenant than
// this login host whose redirect_uri is registered (error_uri set by
// wrongTenantHost): the hosted login navigates to any redirect_uri it is
// answered with, so it gets the same request on the client tenant's login host
// (ECO-002). No code is issued here; the tenant binding still holds. A silent
// (prompt=none) check and an already consumed PAR request_uri keep the error.
func writeAuthorizeError(w http.ResponseWriter, r *http.Request, req OAuthAuthorizeRequestDTO, oerr *apperror.OAuthError) {
	if oerr.Description == clientNotForThisHost && oerr.URI != "" && req.Prompt != promptNone && !r.URL.Query().Has("request_uri") {
		resp.Success(w, OAuthAuthorizeResponseDTO{RedirectURI: oerr.URI + "?" + r.URL.RawQuery}, "Continue on the application's login host")
		return
	}
	// An error addressed to the client (rpError): the hosted login navigates
	// the browser to the client's redirect_uri with it (OAU-013).
	if oerr.RedirectTo != "" {
		resp.Success(w, OAuthAuthorizeResponseDTO{RedirectURI: oerr.RedirectTo}, "Returning the authorization error to the client")
		return
	}
	oerr.WriteJSON(w)
}

// resolvePushedRequest consumes an RFC 9126 request_uri and returns the
// authorization request that was pushed under it.
func (h *OAuthAuthorizeHandler) resolvePushedRequest(r *http.Request, req OAuthAuthorizeRequestDTO) (*OAuthAuthorizeRequestDTO, *apperror.OAuthError) {
	if h.parService == nil {
		// Fails closed: honouring the query parameters while dropping the pushed
		// request would authorize a request the client never pushed.
		return nil, apperror.NewOAuthInvalidRequest("request_uri is not supported by this deployment")
	}

	pushed, oerr := h.parService.ConsumeRequestURI(r.Context(), req.RequestURI)
	if oerr != nil {
		return nil, oerr
	}

	// The client_id on the wire must match the client the request was pushed for.
	// A request_uri is a bearer handle; without this check anyone who obtains one
	// can present it under their own client_id.
	if req.ClientID != "" && req.ClientID != pushed.ClientID {
		return nil, apperror.NewOAuthInvalidRequest("client_id does not match the pushed authorization request")
	}

	return pushed, nil
}

// GetConsentChallenge handles GET /oauth/consent/{challenge_id}. Returns the
// details of a pending consent challenge so the frontend can render the
// consent screen.
func (h *OAuthAuthorizeHandler) GetConsentChallenge(w http.ResponseWriter, r *http.Request) {
	user := middleware.AuthFromRequest(r).User
	if user == nil {
		resp.Error(w, http.StatusUnauthorized, "Authentication required")
		return
	}

	challengeUUID, err := uuid.Parse(chi.URLParam(r, "challenge_id"))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid challenge ID")
		return
	}

	result, svcErr := h.authorizeService.GetConsentChallenge(r.Context(), challengeUUID, user.UserID)
	if svcErr != nil {
		resp.HandleServiceError(w, r, "Failed to retrieve consent challenge", svcErr)
		return
	}

	resp.Success(w, result, "Consent challenge retrieved")
}

// HandleConsent handles POST /oauth/consent. Processes the user's consent
// decision and returns a redirect URI.
func (h *OAuthAuthorizeHandler) HandleConsent(w http.ResponseWriter, r *http.Request) {
	user := middleware.AuthFromRequest(r).User
	if user == nil {
		resp.Error(w, http.StatusUnauthorized, "Authentication required")
		return
	}

	var req OAuthConsentDecisionDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}

	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	result, oerr := h.authorizeService.HandleConsent(r.Context(), req, user.UserID)
	if oerr != nil {
		oerr.WriteJSON(w)
		return
	}

	resp.Success(w, OAuthConsentDecisionResponseDTO{
		RedirectURI: result.RedirectURI,
	}, "Consent processed")
}

type ContinueAuthorizeRequestDTO struct {
	RequestID string `json:"request_id"`
}

func (h *OAuthAuthorizeHandler) ContinueAuthorize(w http.ResponseWriter, r *http.Request) {
	auth := middleware.AuthFromRequest(r)
	tenant := tenancy.FromContext(r.Context())
	if auth.User == nil || tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Authentication required")
		return
	}

	var req ContinueAuthorizeRequestDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}
	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}
	if req.RequestID == "" {
		resp.Error(w, http.StatusBadRequest, "request_id is required")
		return
	}

	// The browser-binding secret set at prepare time must accompany the request_id;
	// the service verifies it against the stored hash before issuing a code.
	bindingSecret := cookie.AuthorizeBindingValue(r)
	redirectURI, oerr := h.authorizeService.ContinueAuthorize(r.Context(), req.RequestID, bindingSecret, auth.User.UserID, tenant.TenantID)
	if oerr != nil {
		oerr.WriteJSON(w)
		return
	}
	// The pending request is consumed (or rejected) — the binding cookie is spent.
	cookie.ClearAuthorizeBindingCookie(w)

	if redirectURI.ConsentChallenge != "" {
		resp.Success(w, OAuthConsentRequiredResponseDTO{
			ConsentChallenge: redirectURI.ConsentChallenge,
		}, "Consent required")
		return
	}

	resp.Success(w, OAuthAuthorizeResponseDTO{
		RedirectURI: redirectURI.RedirectURI,
	}, "Authorization continued")
}
