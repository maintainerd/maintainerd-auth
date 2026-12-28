package oauth

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

const brokerSessionTTL = 10 * time.Minute

// BrokerDeps are the federation collaborators of the broker flow, injected
// through NewOAuthAuthorizeService so the oauth package never imports the idp
// domain or handles provider secrets (ARC-003). A nil field fails its step
// closed.
type BrokerDeps struct {
	// Providers resolves the upstream authorize endpoint, client_id and scopes.
	Providers BrokerProviderResolver
	// SAML builds the AuthnRequest redirect for a SAML connection.
	SAML BrokerSAMLRequester
	// Callbacks exchanges the upstream code and resolves/provisions the user.
	Callbacks BrokerCallbackResolver
	// MFA issues the login MFA challenge after a federated sign-in of a tenant
	// or client that requires MFA.
	MFA BrokerMFAChallenger
	// AccountLinks checks confirmation tokens for BrokerResume.
	AccountLinks AccountLinkVerifier
}

// HandleCallback implements OAuthAuthorizeService.
func (s *oauthAuthorizeService) StartBroker(ctx context.Context, req OAuthAuthorizeRequestDTO) (*OAuthAuthorizeResult, *apperror.OAuthError) {
	ctx, span := tracer.Start(ctx, "oauth_authorize.start_broker")
	defer span.End()
	span.SetAttributes(
		attribute.String("oauth.client_id", req.ClientID),
		attribute.String("oauth.idp_hint", req.IdpHint),
	)

	if s.broker.Providers == nil {
		span.SetStatus(codes.Error, "broker resolver not configured")
		return nil, apperror.NewOAuthServerError("identity provider brokering is not configured")
	}

	// Resolve and validate the downstream OAuth client + its redirect_uri.
	client, err := s.resolveAuthorizeClient(ctx, req)
	if err != nil {
		span.RecordError(err)
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}
	if client == nil || client.Status != shared.StatusActive {
		return nil, apperror.NewOAuthInvalidRequest("unknown or inactive client context")
	}
	if oerr := s.validateRedirectURI(client, req.RedirectURI); oerr != nil {
		return nil, oerr
	}
	ctx, oerr := checkPKCEPolicy(ctx, s.securitySettingRepo, client, req.CodeChallenge, req.CodeChallengeMethod)
	if oerr != nil {
		return nil, oerr
	}
	// The same client checks as Authorize, so the broker leg cannot issue a
	// code /authorize would refuse (OAU-006).
	if !clientHasGrant(client, GrantTypeAuthorizationCode) {
		return nil, apperror.NewOAuthUnauthorizedClient("client is not authorized for authorization_code grant")
	}
	if !clientSupportsResponseType(client, req.ResponseType) {
		return nil, apperror.NewOAuthUnsupportedResponseType("response_type 'code' is not enabled for this client")
	}
	if oerr := validateClientAllowedScopes(client, req.Scope); oerr != nil {
		return nil, oerr
	}
	// A client or tenant that requires MFA is not refused here: the callback
	// runs the login MFA step after the upstream sign-in (OAU-006).
	// Resolve the requested API now and carry it to the callback, which has
	// only the broker session to rebuild the request from.
	audience, oerr := s.resolveAuthorizeAudience(ctx, client, req)
	if oerr != nil {
		return nil, oerr
	}

	// idp_hint must be an enabled connection on this client.
	conn, oerr := s.findEnabledConnection(client, req.IdpHint)
	if oerr != nil {
		return nil, oerr
	}
	idp := conn.IdentityProvider

	// A SAML connection is brokered too: the upstream leg is an AuthnRequest
	// instead of an OAuth authorize request, and the ACS finishes at the same
	// broker callback, so consent, the MFA step, audience and the code are the
	// same as for OIDC (IDP-017, Keycloak's SAML identity brokering).
	isSAML := idp != nil && idp.ProviderType == shared.IDPTypeSAML

	// Resolve the upstream provider's authorize endpoint + client_id + scopes
	// (decrypts the provider config — secrets never leave this call).
	var provider *BrokerProvider
	if !isSAML {
		var perr error
		provider, perr = s.broker.Providers.ResolveBrokerProvider(ctx, req.IdpHint)
		if perr != nil {
			span.RecordError(perr)
			span.SetStatus(codes.Error, "provider resolution failed")
			return nil, apperror.NewOAuthServerError("failed to resolve identity provider configuration")
		}
	}

	// Per-attempt state, PKCE, and nonce for the upstream (OAuth #2) leg.
	idpState, err := crypto.GenerateRandomString(32)
	if err != nil {
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}
	idpNonce, err := crypto.GenerateRandomString(24)
	if err != nil {
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}
	// PKCE for the upstream (OAuth #2) leg — only for providers that support it.
	// LinkedIn does NOT support PKCE: presenting a code_challenge/verifier together
	// with the client_secret makes its token endpoint reject the exchange as
	// invalid_client ("Client authentication failed"). So LinkedIn's broker leg
	// runs as a plain confidential-client authorization_code flow (no challenge,
	// no verifier). An empty verifier signals the exchange to omit code_verifier.
	var verifier, challenge string
	if !isSAML && upstreamSupportsPKCE(idp.Provider) {
		verifier, err = crypto.GenerateRandomString(48)
		if err != nil {
			return nil, apperror.NewOAuthServerError("an unexpected error occurred")
		}
		challenge = crypto.ComputeS256Challenge(verifier)
	}

	// Bind the sign-in to this browser: an account-link request it raises can
	// only be confirmed where it started (IDP-003).
	binding, err := crypto.GenerateRandomString(32)
	if err != nil {
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}

	// Persist the broker session that correlates OAuth #1 ↔ OAuth #2.
	session := &OAuthBrokerSession{
		BrowserBindingHash:         ptr.Ptr(crypto.HashAuthorizationCode(binding)),
		TenantID:                   client.TenantID,
		ClientID:                   client.ClientID,
		IdentityProviderID:         idp.IdentityProviderID,
		IdentityProviderIdentifier: idp.Identifier,
		AppRedirectURI:             ptr.PtrOrNil(req.RedirectURI),
		AppState:                   ptr.PtrOrNil(req.State),
		AppScope:                   parseScopeFields(req.Scope),
		AppNonce:                   ptr.PtrOrNil(req.Nonce),
		AppCodeChallenge:           ptr.PtrOrNil(req.CodeChallenge),
		AppCodeChallengeMethod:     ptr.PtrOrNil(req.CodeChallengeMethod),
		AppAudience:                audience,
		AppDPoPJKT:                 ptr.PtrOrNil(req.DPoPJKT),
		AppACRValues:               ptr.PtrOrNil(strings.TrimSpace(req.ACRValues)),
		AppPrompt:                  ptr.PtrOrNil(strings.TrimSpace(req.Prompt)),
		IdpState:                   idpState,
		IdpPKCEVerifier:            verifier,
		IdpNonce:                   ptr.Ptr(idpNonce),
		ExpiresAt:                  time.Now().Add(brokerSessionTTL),
	}
	if _, err := NewOAuthBrokerSessionRepository(s.db).Create(ctx, session); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "broker session create failed")
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}

	// Build the upstream provider's authorize URL.
	var redirectURL string
	if isSAML {
		serr := errors.New("SAML brokering is not configured")
		if s.broker.SAML != nil {
			redirectURL, serr = s.broker.SAML.BrokerSAMLRequestURL(ctx, req.IdpHint, idpState)
		}
		if serr != nil {
			span.RecordError(serr)
			return nil, apperror.NewOAuthServerError("failed to start the SAML sign-in")
		}
	} else {
		redirectURL = buildBrokerAuthorizeURL(provider, req.IdpHint, idpState, challenge, idpNonce)
	}

	span.SetStatus(codes.Ok, "")
	return &OAuthAuthorizeResult{RedirectURI: redirectURL, BrowserBinding: binding}, nil
}

// findEnabledConnection returns the client_identity_providers row (with its
// IdentityProvider) for the given client and idp_hint when the connection is
// enabled and the provider is active. Returns an OAuth error when none match.
func (s *oauthAuthorizeService) findEnabledConnection(client *Client, idpHint string) (*ClientIdentityProvider, *apperror.OAuthError) {
	var conns []ClientIdentityProvider
	if err := s.db.
		Preload("IdentityProvider").
		Where("client_id = ? AND enabled = ?", client.ClientID, true).
		Find(&conns).Error; err != nil {
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}
	for i := range conns {
		idp := conns[i].IdentityProvider
		if idp != nil && idp.Status == shared.StatusActive && idp.Identifier == idpHint {
			if idp.TenantID != client.TenantID || conns[i].TenantID != client.TenantID {
				return nil, apperror.NewOAuthInvalidRequest("the requested identity provider is not enabled for this client")
			}
			return &conns[i], nil
		}
	}
	return nil, apperror.NewOAuthInvalidRequest("the requested identity provider is not enabled for this client")
}

// upstreamSupportsPKCE reports whether the upstream provider supports the PKCE
// extension (code_challenge/code_verifier) on its authorization-code flow.
// LinkedIn does not: it rejects a code_challenge/verifier presented alongside a
// client_secret with invalid_client. Every other supported provider does.
func upstreamSupportsPKCE(providerSlug string) bool {
	return providerSlug != shared.IDPProviderLinkedIn
}

// buildBrokerAuthorizeURL constructs the upstream provider's authorize URL with
// the resolved parameters. The callback is /api/v1/oauth/callback/{idp} on the
// public host — the identity app will mount its handler there (B5). A blank
// challenge omits PKCE (for providers that don't support it, e.g. LinkedIn).
func buildBrokerAuthorizeURL(provider *BrokerProvider, idpIdentifier, idpState, challenge, idpNonce string) string {
	callback := buildBrokerCallbackURL(idpIdentifier)
	q := url.Values{}
	q.Set("client_id", provider.ClientID)
	q.Set("redirect_uri", callback)
	q.Set("response_type", "code")
	if len(provider.Scopes) > 0 {
		q.Set("scope", strings.Join(provider.Scopes, " "))
	}
	q.Set("state", idpState)
	if challenge != "" {
		q.Set("code_challenge", challenge)
		q.Set("code_challenge_method", "S256")
	}
	q.Set("nonce", idpNonce)

	sep := "?"
	if strings.Contains(provider.AuthorizationEndpoint, "?") {
		sep = "&"
	}
	return provider.AuthorizationEndpoint + sep + q.Encode()
}

func buildBrokerCallbackURL(idpIdentifier string) string {
	return strings.TrimRight(config.AppPublicHostname, "/") + "/api/v1/oauth/callback/" + url.PathEscape(idpIdentifier)
}

// LinkReturnURL implements OAuthAuthorizeService. A signed-in person who
// connects a provider comes back here like one who signs in: the account page
// holds the session, and the link is bound to it (idp.CompleteIdentityLink
// checks user, expiry and single use), so the code is only passed on.
func (s *oauthAuthorizeService) LinkReturnURL(ctx context.Context, idpIdentifier, state, code, errCode string) string {
	if state == "" {
		return ""
	}
	session, err := NewOAuthBrokerSessionRepository(s.db).FindByIdpState(ctx, state)
	if err != nil || session == nil || session.Purpose != BrokerPurposeLink || session.IdentityProviderIdentifier != idpIdentifier {
		return ""
	}
	var t Tenant
	if err := s.db.Select("name", "is_system").Where("tenant_id = ?", session.TenantID).First(&t).Error; err != nil {
		return ""
	}
	q := url.Values{"state": {state}, "code": {code}}
	if errCode != "" || code == "" {
		q = url.Values{"error": {normalizeBrokerErrorCode(errCode)}}
	}
	return shared.FrontendURL(shared.FrontendSurfaceIdentity, t.Name, t.IsSystem, "/account/identities") + "?" + q.Encode()
}

// ResolveBrokerErrorRedirect returns a URL back into the identity login UI for a
// failed brokered login (an `error` from the upstream IdP, a missing code, or a
// failed exchange), so the browser is never left on the API callback endpoint.
// It resolves the tenant's identity host from the broker session when possible
// (and consumes that session so it can't be replayed); on any miss it falls back
// to the system-tenant login. It never returns an error.
func (s *oauthAuthorizeService) ResolveBrokerErrorRedirect(ctx context.Context, idpIdentifier, state, errCode, errDesc string) string {
	_ = ctx
	_ = idpIdentifier

	tenantName := ""
	tenantIsSystem := true

	if st := strings.TrimSpace(state); st != "" {
		sessionRepo := NewOAuthBrokerSessionRepository(s.db)
		if session, err := sessionRepo.FindByIdpState(ctx, st); err == nil && session != nil {
			_ = sessionRepo.Consume(ctx, session.OAuthBrokerSessionID, time.Now())
			var t Tenant
			if e := s.db.Select("name", "is_system").Where("tenant_id = ?", session.TenantID).First(&t).Error; e == nil {
				tenantName = t.Name
				tenantIsSystem = t.IsSystem
			}
		}
	}

	// Allowlist the error CODE. This endpoint is unauthenticated and the code can
	// originate from an attacker-crafted callback URL, so an unrecognized value is
	// collapsed to access_denied rather than reflected back onto the trusted auth
	// origin. (url.Values.Encode already percent-encodes, so this is defense in
	// depth against content injection, not the only guard.)
	errCode = normalizeBrokerErrorCode(errCode)

	loginURL := shared.FrontendURL(shared.FrontendSurfaceIdentity, tenantName, tenantIsSystem, "/login")
	q := url.Values{}
	q.Set("error", errCode)
	// error_description is only ever set by trusted, developer-authored callers
	// (this file and the handler's canonical upstream-error messages). The raw
	// upstream error_description is deliberately NOT plumbed here — see
	// handler_callback.go, which maps the upstream error CODE to a fixed message.
	if strings.TrimSpace(errDesc) != "" {
		q.Set("error_description", errDesc)
	}
	return loginURL + "?" + q.Encode()
}

// brokerErrorCodes is the set of OAuth2 error codes (RFC 6749 §4.1.2.1 + OIDC)
// this server will echo back to the login UI. Anything else becomes
// access_denied so an attacker cannot reflect arbitrary text into the code slot.
var brokerErrorCodes = map[string]struct{}{
	"invalid_request": {}, "unauthorized_client": {}, errCodeAccessDenied: {},
	"unsupported_response_type": {}, "invalid_scope": {}, "server_error": {},
	"temporarily_unavailable": {}, "interaction_required": {}, errCodeLoginRequired: {},
	"consent_required": {}, "invalid_grant": {},
}

func normalizeBrokerErrorCode(code string) string {
	code = strings.TrimSpace(code)
	if _, ok := brokerErrorCodes[code]; ok {
		return code
	}
	return errCodeAccessDenied
}

// CanonicalUpstreamErrorMessage maps an upstream IdP's OAuth error code to a
// FIXED, safe, user-facing message. The upstream provider's own
// error_description is attacker-influenceable on an unauthenticated callback, so
// it is never forwarded — only this curated text is shown.
func CanonicalUpstreamErrorMessage(code string) string {
	switch normalizeBrokerErrorCode(code) {
	case errCodeAccessDenied:
		return "You declined or were denied access at the identity provider."
	case "invalid_scope":
		return "The identity provider rejected the requested permissions."
	case "temporarily_unavailable":
		return "The identity provider is temporarily unavailable. Please try again."
	case "interaction_required", errCodeLoginRequired, "consent_required":
		return "The identity provider needs additional interaction to sign you in."
	default:
		return "Sign-in with the identity provider could not be completed."
	}
}

// HandleCallback implements OAuthAuthorizeService.
func (s *oauthAuthorizeService) HandleCallback(ctx context.Context, idpIdentifier, code, state string) (string, string, *apperror.OAuthError) {
	ctx, span := tracer.Start(ctx, "oauth_authorize.handle_broker_callback")
	defer span.End()

	state = strings.TrimSpace(state)
	code = strings.TrimSpace(code)
	idpIdentifier = strings.TrimSpace(idpIdentifier)

	// Look up the broker session by the idp_state we sent in the authorize URL.
	sessionRepo := NewOAuthBrokerSessionRepository(s.db)
	session, err := sessionRepo.FindByIdpState(ctx, state)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "broker session lookup failed")
		return "", "", apperror.NewOAuthServerError("an unexpected error occurred")
	}
	if session == nil || session.IsExpired() || session.IsConsumed() {
		return "", "", apperror.NewOAuthInvalidRequest("broker session is expired, already used, or invalid")
	}
	if session.IdentityProviderIdentifier == "" || session.IdentityProviderIdentifier != idpIdentifier {
		return "", "", apperror.NewOAuthInvalidRequest("broker callback identity provider does not match the login session")
	}
	// Exchange the provider code and resolve the user.
	if s.broker.Callbacks == nil {
		return "", "", apperror.NewOAuthServerError("broker callback not configured")
	}
	nonce := ""
	if session.IdpNonce != nil {
		nonce = *session.IdpNonce
	}
	// Load the downstream app client from the broker session: its policy decides
	// whether the MFA step follows the upstream sign-in.
	appClient, cerr := s.clientRepo.FindByID(ctx, session.ClientID)
	if cerr != nil || appClient == nil {
		span.RecordError(cerr)
		span.SetStatus(codes.Error, "app client lookup failed")
		return "", "", apperror.NewOAuthInvalidRequest("unknown client context")
	}
	if appClient.TenantID != session.TenantID {
		return "", "", apperror.NewOAuthInvalidRequest("broker session tenant does not match the client")
	}
	// A federated sign-in is one factor. A tenant or client that requires acr 2
	// gets the login MFA step next, as in Auth0 and Keycloak (OAU-006).
	// So is an app that asked for acr 2 with acr_values: a federated sign-in
	// alone is acr 1 (OAU-006).
	ctx, oerr := withReadableSettings(ctx, s.securitySettingRepo, appClient)
	if oerr != nil {
		span.SetStatus(codes.Error, "security settings unreadable")
		return "", "", oerr
	}
	mfaPending := oauthEffectiveSessionPolicy(ctx, s.securitySettingRepo, appClient).RequiredACR == "2" ||
		!acrValuesAccept(ptr.Deref(session.AppACRValues), "1")

	callbackURL := buildBrokerCallbackURL(idpIdentifier)
	resolved, perr := s.broker.Callbacks.ResolveBrokerUser(ctx, session.IdentityProviderID, code, session.IdpPKCEVerifier, nonce, callbackURL, session.ClientID, mfaPending)
	if perr != nil {
		span.RecordError(perr)
		span.SetStatus(codes.Error, "provider user resolution failed")
		return "", "", brokerUserError(perr)
	}

	// Account link required: the broker resolved a collision. Redirect to the
	// identity app for explicit user confirmation instead of issuing an auth code.
	if resolved.AccountLinkToken != "" {
		// Only the browser that started this sign-in may confirm the link, and
		// the URL carries no email or provider: the page reads them over the
		// bound GET /account-link/{token} (IDP-003).
		if s.broker.AccountLinks == nil || session.BrowserBindingHash == nil {
			return "", "", apperror.NewOAuthServerError("account linking is not available")
		}
		if err := s.broker.AccountLinks.BindLinkToBrowser(ctx, resolved.AccountLinkToken, *session.BrowserBindingHash); err != nil {
			span.RecordError(err)
			return "", "", apperror.NewOAuthServerError("an unexpected error occurred")
		}
		linkURL := s.identityFrontendURL(session.TenantID, "/account-link") +
			"?token=" + url.QueryEscape(resolved.AccountLinkToken) +
			"&broker_session=" + url.QueryEscape(session.OAuthBrokerSessionUUID.String())
		span.SetStatus(codes.Ok, "account_link_required")
		return linkURL, "", nil
	}

	// Reconstruct the original OAuth #1 request from the stored session.
	req := OAuthAuthorizeRequestDTO{
		ResponseType:        "code",
		RedirectURI:         ptr.Deref(session.AppRedirectURI),
		State:               ptr.Deref(session.AppState),
		Scope:               strings.Join([]string(session.AppScope), " "),
		Nonce:               ptr.Deref(session.AppNonce),
		CodeChallenge:       ptr.Deref(session.AppCodeChallenge),
		CodeChallengeMethod: ptr.Deref(session.AppCodeChallengeMethod),
		Audience:            ptr.Deref(session.AppAudience),
		DPoPJKT:             ptr.Deref(session.AppDPoPJKT),
		ACRValues:           ptr.Deref(session.AppACRValues),
		Prompt:              ptr.Deref(session.AppPrompt),
	}

	if mfaPending {
		mfaURL, oerr := s.brokerMFARedirect(ctx, sessionRepo, session, appClient, resolved, req)
		if oerr != nil {
			span.SetStatus(codes.Error, "federated MFA challenge failed")
			return "", "", oerr
		}
		span.SetStatus(codes.Ok, "mfa_required")
		return mfaURL, "", nil
	}

	// Never issue a code without the consent /authorize would ask for. The
	// identity app routes a third-party idp_hint through its own broker and then
	// /authorize, which shows consent; only a direct API call lands here, and it
	// fails closed (OAU-006).
	needConsent, cerr := s.brokerNeedsConsent(ctx, appClient, resolved.UserID, req)
	if cerr != nil {
		span.RecordError(cerr)
		return "", "", apperror.NewOAuthServerError("an unexpected error occurred")
	}
	if needConsent {
		span.SetStatus(codes.Error, "consent required")
		return "", "", apperror.NewOAuthConsentRequired("this application needs your consent; start the sign-in from the application again")
	}

	// The broker just authenticated this user and created a real user_sessions
	// row (resolved.SessionID). Bind it to the authorization code explicitly:
	// this request is a bare redirect from the upstream IdP, so there are no
	// JWT claims in context for callerSessionUUID to read, and a code without
	// a session mints `sid`-less tokens that session validation rejects on
	// every authenticated endpoint ("Token is not bound to a session").
	var brokerSessionUUID *uuid.UUID
	if parsed, perr := uuid.Parse(strings.TrimSpace(resolved.SessionID)); perr == nil {
		brokerSessionUUID = &parsed
	}

	// Atomically mark the broker session consumed and issue our own authorization
	// code bound to the app client + resolved user.
	redirectURL := ""
	var issueOErr *apperror.OAuthError
	if err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		if err := sessionRepo.Consume(txCtx, session.OAuthBrokerSessionID, time.Now()); err != nil {
			return err
		}
		var oerr *apperror.OAuthError
		redirectURL, oerr = s.issueAuthorizationCode(txCtx, appClient, resolved.UserID, req, brokerSessionUUID)
		if oerr != nil {
			issueOErr = oerr
			return oerr
		}
		return nil
	}); err != nil {
		span.RecordError(err)
		if errors.Is(err, ErrAlreadyConsumed) {
			span.SetStatus(codes.Error, "broker session consume failed")
			return "", "", apperror.NewOAuthInvalidRequest("broker session has already been used")
		}
		if issueOErr != nil {
			span.SetStatus(codes.Error, "authorization code issuance failed")
			return "", "", issueOErr
		}
		span.SetStatus(codes.Error, "broker callback transaction failed")
		return "", "", apperror.NewOAuthServerError("an unexpected error occurred")
	}

	// No SSO cookie is set here. The broker callback runs on the ISSUER host
	// (APP_PUBLIC_HOSTNAME / identity-api), whereas the hosted identity app reads
	// its session same-origin on the identity FRONTEND host with host-only
	// __Host- cookies — a cookie set here could never be read there. The identity
	// app instead establishes its own session same-origin: a downstream app
	// (console) that wants an external-provider login is routed by the identity
	// SPA through the identity app's OWN first-party broker login, whose
	// /callback exchanges the code on the identity host (see OAuthAuthorizePage /
	// OAuthCallbackPage). Minting a token here only produced a valid access token
	// as a cookie on the issuer host that nothing ever read — dead attack surface
	// — so it is deliberately not done.
	span.SetStatus(codes.Ok, "")
	return redirectURL, "", nil
}

// brokerUserError maps a broker user-resolution failure to an OAuth error.
// User-actionable refusals (JIT provisioning disabled, registration closed,
// unverifiable identity, already-linked conflicts, no second factor) surface
// with their reason so the login page can say WHY the sign-in was refused — a
// bare server_error reads as an outage. Internal failures stay opaque.
func brokerUserError(err error) *apperror.OAuthError {
	var unauth *apperror.UnauthorizedError
	var validation *apperror.ValidationError
	var conflict *apperror.ConflictError
	switch {
	case errors.As(err, &unauth):
		return apperror.NewOAuthAccessDenied(unauth.Reason)
	case errors.As(err, &validation):
		return apperror.NewOAuthAccessDenied(validation.Reason)
	case errors.As(err, &conflict):
		return apperror.NewOAuthAccessDenied(conflict.Reason)
	}
	return apperror.NewOAuthServerError("failed to authenticate with identity provider")
}

// identityFrontendURL is the identity app URL for a tenant: a regular tenant
// on its own subdomain, the system tenant on the bare host.
func (s *oauthAuthorizeService) identityFrontendURL(tenantID int64, path string) string {
	name, isSystem := "", true
	var t Tenant
	if err := s.db.Select("name", "is_system").Where("tenant_id = ?", tenantID).First(&t).Error; err == nil {
		name, isSystem = t.Name, t.IsSystem
	}
	return shared.FrontendURL(shared.FrontendSurfaceIdentity, name, isSystem, path)
}

// brokerMFARedirect sends the browser to the identity app's login MFA step
// after a federated sign-in of a tenant or client that requires MFA (OAU-006).
// The broker session is consumed. Once the second factor is verified, the app
// resumes the original authorize request (return_to) from its new acr=2
// session, so consent, step-up and audience run through the normal pipeline.
func (s *oauthAuthorizeService) brokerMFARedirect(ctx context.Context, sessionRepo OAuthBrokerSessionRepository, session *OAuthBrokerSession, appClient *Client, resolved *BrokerResolvedUser, req OAuthAuthorizeRequestDTO) (string, *apperror.OAuthError) {
	if s.broker.MFA == nil {
		return "", apperror.NewOAuthServerError("federated MFA is not configured")
	}
	if err := sessionRepo.Consume(ctx, session.OAuthBrokerSessionID, time.Now()); err != nil {
		if errors.Is(err, ErrAlreadyConsumed) {
			return "", apperror.NewOAuthInvalidRequest("broker session has already been used")
		}
		return "", apperror.NewOAuthServerError("an unexpected error occurred")
	}
	challenge, err := s.broker.MFA.FederatedMFAChallenge(ctx, resolved.UserID, appClient.ClientUUID, appClient.TenantID, session.IdentityProviderID, resolved.UpstreamSID)
	if err != nil {
		return "", brokerUserError(err)
	}

	clientID := ptr.Deref(appClient.Identifier)
	authorize := brokerAuthorizeQuery(clientID, req)
	q := url.Values{}
	q.Set("client_id", clientID)
	q.Set("mfa_challenge", challenge.Token)
	q.Set("mfa_methods", strings.Join(challenge.AllowedMethods, ","))
	q.Set("mfa_totp_digits", strconv.Itoa(challenge.TOTPDigits))
	q.Set("return_to", "/oauth/authorize?"+authorize.Encode())
	return s.identityFrontendURL(session.TenantID, "/login") + "?" + q.Encode(), nil
}

// brokerAuthorizeQuery rebuilds the app's original authorize request, for the
// identity app to resume through /oauth/authorize. Of the prompt values only
// consent is carried: the user has just signed in, and prompt=login there would
// send them round again (OAU-006).
func brokerAuthorizeQuery(clientID string, req OAuthAuthorizeRequestDTO) url.Values {
	authorize := url.Values{}
	authorize.Set("response_type", "code")
	authorize.Set("client_id", clientID)
	for key, value := range map[string]string{
		"redirect_uri":          req.RedirectURI,
		"state":                 req.State,
		"scope":                 req.Scope,
		"nonce":                 req.Nonce,
		"code_challenge":        req.CodeChallenge,
		"code_challenge_method": req.CodeChallengeMethod,
		"audience":              req.Audience,
		"dpop_jkt":              req.DPoPJKT,
		"acr_values":            req.ACRValues,
	} {
		if value != "" {
			authorize.Set(key, value)
		}
	}
	if promptHas(req.Prompt, promptConsent) {
		authorize.Set("prompt", promptConsent)
	}
	return authorize
}

// brokerNeedsConsent is Authorize's consent rule on the broker leg: no grant
// covering the scopes, or prompt=consent for a client that asks consent.
func (s *oauthAuthorizeService) brokerNeedsConsent(ctx context.Context, client *Client, userID int64, req OAuthAuthorizeRequestDTO) (bool, error) {
	need, err := s.needsConsent(ctx, client, userID, req.Scope)
	if err != nil {
		return false, err
	}
	return need || (client.RequireConsent && promptHas(req.Prompt, promptConsent)), nil
}

// BrokerResume implements OAuthAuthorizeService.
func (s *oauthAuthorizeService) BrokerResume(ctx context.Context, req BrokerResumeRequestDTO, userID, authTenantID int64) (*BrokerResumeResult, *apperror.OAuthError) {
	ctx, span := tracer.Start(ctx, "oauth_authorize.broker_resume")
	defer span.End()

	if s.broker.AccountLinks == nil {
		return nil, apperror.NewOAuthServerError("account link verifier not configured")
	}

	// Validate the link token is confirmed and belongs to the authenticated user.
	linkedUserID, found, err := s.broker.AccountLinks.FindConfirmedLink(ctx, req.AccountLinkToken)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "link token lookup failed")
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}
	if !found {
		return nil, apperror.NewOAuthInvalidRequest("account link token is not confirmed or has expired")
	}
	if linkedUserID != userID {
		return nil, apperror.NewOAuthInvalidRequest("account link token does not belong to the authenticated user")
	}

	// Load the broker session.
	sessionRepo := NewOAuthBrokerSessionRepository(s.db)
	sessionUUID, uuidErr := uuid.Parse(req.BrokerSessionUUID)
	if uuidErr != nil {
		return nil, apperror.NewOAuthInvalidRequest("invalid broker session uuid")
	}
	session, err := sessionRepo.FindByUUID(ctx, sessionUUID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "broker session lookup failed")
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}
	if session == nil || session.IsExpired() || session.IsConsumed() {
		return nil, apperror.NewOAuthInvalidRequest("broker session is expired, already used, or not found")
	}
	// Cross-tenant guard: the broker session UUID is caller-supplied, so bind it
	// to the authenticated tenant. Without this, an attacker holding a
	// self-confirmed link token in tenant A who learns a tenant-B broker session
	// UUID could mint an auth code for their own user against tenant B's client.
	// Broker session UUIDs are unguessable v4, but that is an accident of
	// generation, not an authorization check — enforce the boundary explicitly.
	if session.TenantID != authTenantID {
		return nil, apperror.NewOAuthInvalidRequest("broker session does not belong to the authenticated tenant")
	}

	// Load the downstream app client.
	appClient, cerr := s.clientRepo.FindByID(ctx, session.ClientID)
	if cerr != nil || appClient == nil {
		return nil, apperror.NewOAuthInvalidRequest("unknown client context")
	}
	if appClient.TenantID != authTenantID {
		return nil, apperror.NewOAuthInvalidRequest("client does not belong to the authenticated tenant")
	}

	// Reconstruct the original authorize request from the stored session.
	authorizeReq := OAuthAuthorizeRequestDTO{
		ResponseType:        "code",
		RedirectURI:         ptr.Deref(session.AppRedirectURI),
		State:               ptr.Deref(session.AppState),
		Scope:               strings.Join([]string(session.AppScope), " "),
		Nonce:               ptr.Deref(session.AppNonce),
		CodeChallenge:       ptr.Deref(session.AppCodeChallenge),
		CodeChallengeMethod: ptr.Deref(session.AppCodeChallengeMethod),
		Audience:            ptr.Deref(session.AppAudience),
		DPoPJKT:             ptr.Deref(session.AppDPoPJKT),
		ACRValues:           ptr.Deref(session.AppACRValues),
		Prompt:              ptr.Deref(session.AppPrompt),
	}

	// The user is signed in to the identity app here, so consent (needed, or
	// asked for with prompt=consent) is shown by resuming the original request
	// at its /oauth/authorize instead of issuing a code without it (OAU-006).
	needConsent, cerr := s.brokerNeedsConsent(ctx, appClient, userID, authorizeReq)
	if cerr != nil {
		span.RecordError(cerr)
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}
	if needConsent {
		if err := sessionRepo.Consume(ctx, session.OAuthBrokerSessionID, time.Now()); err != nil {
			if errors.Is(err, ErrAlreadyConsumed) {
				return nil, apperror.NewOAuthInvalidRequest("broker session has already been used")
			}
			return nil, apperror.NewOAuthServerError("an unexpected error occurred")
		}
		_, _ = s.broker.AccountLinks.ConsumeConfirmedLink(ctx, req.AccountLinkToken)
		span.SetStatus(codes.Ok, "consent_required")
		return &BrokerResumeResult{
			RedirectURL: s.identityFrontendURL(session.TenantID, "/oauth/authorize") + "?" + brokerAuthorizeQuery(ptr.Deref(appClient.Identifier), authorizeReq).Encode(),
		}, nil
	}

	// Issue auth code and consume broker session atomically. BrokerResume runs
	// on an authenticated route (the user just confirmed the link with their
	// existing account), so the caller's own browser session is in context and
	// is exactly the session the code — and every token minted from it — must
	// be bound to.
	var redirectURL string
	var issueOErr *apperror.OAuthError
	if txErr := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		if err := sessionRepo.Consume(txCtx, session.OAuthBrokerSessionID, time.Now()); err != nil {
			return err
		}
		var oerr *apperror.OAuthError
		redirectURL, oerr = s.issueAuthorizationCode(txCtx, appClient, userID, authorizeReq, callerSessionUUID(txCtx))
		if oerr != nil {
			issueOErr = oerr
			return oerr
		}
		return nil
	}); txErr != nil {
		if errors.Is(txErr, ErrAlreadyConsumed) {
			return nil, apperror.NewOAuthInvalidRequest("broker session has already been used")
		}
		if issueOErr != nil {
			return nil, issueOErr
		}
		span.RecordError(txErr)
		span.SetStatus(codes.Error, "broker resume transaction failed")
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}

	// Single-use: retire the confirmed link token now that it has minted a code.
	// The broker session is already consumed (above), so a replayed token is
	// inert, but retiring it makes the single-use property explicit rather than
	// incidental. Best-effort — the redirect has already been produced.
	_, _ = s.broker.AccountLinks.ConsumeConfirmedLink(ctx, req.AccountLinkToken)

	// No new SSO cookie is minted here: the resume route is only reachable with
	// a live first-party session (the user authenticated to confirm the link),
	// so the browser already holds valid session cookies, and the authorization
	// code above is bound to that same session. The previous mint here could
	// never succeed anyway — it passed an empty client_id, which the JWT layer
	// rejects — so nothing ever consumed the token it pretended to return.
	span.SetStatus(codes.Ok, "")
	return &BrokerResumeResult{RedirectURL: redirectURL}, nil
}

// acrValuesAccept reports whether a session at acr would satisfy the request's
// acr_values (none requested accepts anything).
func acrValuesAccept(acrValues, acr string) bool {
	values := strings.Fields(acrValues)
	if len(values) == 0 {
		return true
	}
	for _, requested := range values {
		if acrSatisfies(acr, requested) {
			return true
		}
	}
	return false
}
