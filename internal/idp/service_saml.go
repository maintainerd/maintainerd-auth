package idp

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/shared"

	crewsaml "github.com/crewjam/saml"
	"github.com/google/uuid"
	clientpkg "github.com/maintainerd/maintainerd-auth/internal/client"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
)

const samlExchangeCodeTTL = 60 * time.Second
const samlExchangeKeyPrefix = "saml:code:"

// samlExchangeGrant is what a SAML exchange code points at: the signed-in user,
// the client and connection it was issued for, and the app's PKCE challenge.
// The credentials are minted only when the code is redeemed, so none sit in
// the cache (IDP-017).
type samlExchangeGrant struct {
	UserID             int64  `json:"u"`
	ProviderIdentifier string `json:"p"`
	ClientID           string `json:"c"`
	CodeChallenge      string `json:"cc"`
}

// samlRelayNonceKeyPrefix namespaces the single-use marker recorded for each
// RelayState nonce. Its TTL matches the RelayState validity window so a replayed
// (or duplicated) SAML Response carrying an already-seen RelayState is rejected.
const samlRelayNonceKeyPrefix = "saml:relay-nonce:"

// samlRelayNonceTTL bounds how long a used RelayState nonce is remembered. It
// matches the 15-minute RelayState expiry in verifyRelayState — an expired
// RelayState is rejected outright, so remembering it longer adds nothing.
const samlRelayNonceTTL = 15 * time.Minute

// InitiateSAMLSSO looks up the SAML IdP, builds the SP, generates an
// AuthnRequest, and returns the IdP redirect URL the browser should follow.
func (s *federationService) InitiateSAMLSSO(ctx context.Context, in SAMLInitiateInput) (*SAMLInitiateResult, error) {
	idp, err := s.idpRepo.FindByIdentifier(ctx, in.ProviderIdentifier)
	if err != nil || idp == nil {
		return nil, apperror.OnMiss(err, apperror.NewNotFound("identity provider"))
	}
	if idp.Status != shared.StatusActive {
		return nil, apperror.NewValidation("identity provider is not active")
	}
	if in.CodeChallenge == "" {
		return nil, apperror.NewValidation("code_challenge (S256) is required")
	}

	cfg, err := parseSAMLConfig(idp)
	if err != nil {
		return nil, apperror.NewValidation(err.Error())
	}

	// Validate the requested redirect_uri against the client's registered redirect
	// URIs before we ever start the flow. This is defense-in-depth: HandleSAMLResponse
	// re-validates before appending the exchange code, but rejecting here fails fast
	// and avoids issuing an AuthnRequest for an unregistered redirect target.
	client, err := s.clientRepo.FindByClientIDAndIdentityProvider(ctx, in.ClientID, idp.Identifier)
	if err != nil || client == nil {
		return nil, apperror.OnMiss(err, apperror.NewNotFoundWithReason("client not found for this provider"))
	}
	if err := s.validateSAMLRedirectURI(ctx, client.ClientID, in.RedirectURI); err != nil {
		return nil, err
	}

	entityID, acsURL, metadataURL, sloURL := samlSPURLs(in.ProviderIdentifier)
	sp, err := buildSAMLServiceProvider(cfg, entityID, acsURL, metadataURL, sloURL)
	if err != nil {
		return nil, apperror.NewInternal("failed to build SAML SP", err)
	}

	// Build the AuthnRequest first so we can capture its ID and bind the eventual
	// Response to it via InResponseTo. This mirrors the crewjam
	// MakeRedirectAuthenticationRequest helper but keeps a handle on the request.
	authnReq, err := sp.MakeAuthenticationRequest(
		sp.GetSSOBindingLocation(crewsaml.HTTPRedirectBinding),
		crewsaml.HTTPRedirectBinding,
		crewsaml.HTTPPostBinding,
	)
	if err != nil {
		return nil, apperror.NewInternal("failed to generate SAML AuthnRequest", err)
	}

	relayState, err := newSAMLRelayState(in.ProviderIdentifier, in.ClientID, in.RedirectURI, authnReq.ID, in.CodeChallenge)
	if err != nil {
		return nil, apperror.NewInternal("failed to generate relay state", err)
	}

	redirectURL, err := authnReq.Redirect(relayState, sp)
	if err != nil {
		return nil, apperror.NewInternal("failed to generate SAML AuthnRequest", err)
	}

	return &SAMLInitiateResult{RedirectURL: redirectURL.String()}, nil
}

// validateSAMLRedirectURI validates a SAML flow's redirect_uri against the
// client's registered redirect URIs using the SAME matcher the OIDC broker uses
// (exact match + dangerous-scheme block). This closes the open-redirect that
// would otherwise leak the one-time SAML exchange code to an attacker-controlled
// URL. Reuses clientpkg.MatchClientRedirectURI rather than a looser local check.
func (s *federationService) validateSAMLRedirectURI(ctx context.Context, clientID int64, redirectURI string) error {
	uris, err := s.clientRepo.FindRedirectURIs(ctx, clientID)
	if err != nil {
		return apperror.NewInternal("redirect URI lookup failed", err)
	}
	matches := make([]clientpkg.RedirectURIMatch, len(uris))
	for i, u := range uris {
		matches[i] = clientpkg.RedirectURIMatch{URI: u.URI, Type: u.Type}
	}
	if err := clientpkg.MatchClientRedirectURI(matches, redirectURI); err != nil {
		return apperror.NewValidation("redirect_uri is not registered for this client: " + err.Error())
	}
	return nil
}

// HandleSAMLResponse processes the IdP's HTTP-POST ACS response, provisions
// or authenticates the user, stores a short-lived exchange code, and returns
// the redirect URI with the code appended as a query parameter.
func (s *federationService) HandleSAMLResponse(ctx context.Context, samlResponse, relayState string) (*SAMLCallbackResult, error) {
	rs, err := verifyRelayState(relayState)
	if err != nil || (rs.Purpose != samlRelayPurposeSSO && rs.Purpose != samlRelayPurposeBroker) {
		return nil, apperror.NewUnauthorized("invalid or expired relay state")
	}

	idp, cfg, assertion, err := s.validateSAMLResponse(ctx, samlResponse, rs)
	if err != nil {
		return nil, err
	}
	externalSub := assertion.Subject.NameID.Value
	meta, err := s.samlIdentityMetadata(ctx, idp, cfg, assertion)
	if err != nil {
		return nil, err
	}
	email := meta.Email

	// Started by /authorize?idp_hint: hand the verified identity to the OAuth
	// broker callback, which resolves the user and finishes with consent, the
	// MFA step, audience and an authorization code, as for OIDC (IDP-017).
	if rs.Purpose == samlRelayPurposeBroker {
		code := uuid.New().String()
		hand := samlBrokerAssertion{ProviderIdentifier: idp.Identifier, ExternalSub: externalSub, Meta: meta, SessionIndex: samlSessionIndex(assertion), EmailVerifiedPresent: meta.EmailVerifiedPresent}
		if err := s.samlStore.SetSession(ctx, samlBrokerKeyPrefix+code, hand, samlExchangeCodeTTL); err != nil {
			return nil, apperror.NewInternal("failed to store SAML broker assertion", err)
		}
		return &SAMLCallbackResult{
			RedirectURI: brokerCallbackURL(idp.Identifier) + "?code=" + url.QueryEscape(code) + "&state=" + url.QueryEscape(rs.BrokerState),
			Code:        code,
		}, nil
	}

	client, err := s.clientRepo.FindByClientIDAndIdentityProvider(ctx, rs.ClientID, idp.Identifier)
	if err != nil || client == nil {
		return nil, apperror.OnMiss(err, apperror.NewNotFoundWithReason("client not found for this provider"))
	}

	// F1: validate the RelayState-carried redirect_uri against the client's
	// registered redirect URIs before the one-time exchange code is appended to
	// it. Without this an attacker could pass an arbitrary redirect_uri at
	// initiate time (it rides in the signed RelayState) and receive the code at a
	// URL they control — an account-takeover open redirect.
	if err := s.validateSAMLRedirectURI(ctx, client.ClientID, rs.RedirectURI); err != nil {
		return nil, err
	}
	return s.finishSAMLSSO(ctx, idp, client, rs, externalSub, email, meta)
}

// validateSAMLResponse verifies the IdP's Response for the AuthnRequest the
// RelayState names, burns the RelayState and returns the assertion.
func (s *federationService) validateSAMLResponse(ctx context.Context, samlResponse string, rs *samlRelayState) (*IdentityProvider, *SAMLProviderConfig, *crewsaml.Assertion, error) {
	idp, err := s.idpRepo.FindByIdentifier(ctx, rs.ProviderIdentifier)
	if err != nil || idp == nil {
		return nil, nil, nil, apperror.OnMiss(err, apperror.NewNotFound("identity provider"))
	}
	if idp.Status != shared.StatusActive {
		return nil, nil, nil, apperror.NewValidation("identity provider is not active")
	}

	cfg, err := parseSAMLConfig(idp)
	if err != nil {
		return nil, nil, nil, apperror.NewValidation(err.Error())
	}

	entityID, acsURL, metadataURL, sloURL := samlSPURLs(rs.ProviderIdentifier)
	sp, err := buildSAMLServiceProvider(cfg, entityID, acsURL, metadataURL, sloURL)
	if err != nil {
		return nil, nil, nil, apperror.NewInternal("failed to build SAML SP", err)
	}

	// Parse and validate the SAML response. We bind the Response to the exact
	// AuthnRequest we issued by passing its ID as the only accepted InResponseTo
	// value. Combined with AllowIDPInitiated=false this rejects unsolicited or
	// mismatched (injected/replayed cross-session) responses. The IdP assertion
	// conditions (audience, NotBefore, NotOnOrAfter, recipient) still apply.
	assertion, err := parseSAMLResponse(sp, samlResponse, []string{rs.RequestID})
	if err != nil {
		return nil, nil, nil, apperror.NewUnauthorized("SAML response validation failed: " + err.Error())
	}

	// Enforce single-use of the RelayState so a captured (still-valid) SAML
	// Response + RelayState pair cannot be replayed within the assertion window.
	// Burned only once the Response validates, so a stranger who saw the
	// RelayState cannot cancel the login with a junk POST (IDP-027).
	if err := s.enforceRelayStateSingleUse(ctx, rs.Nonce); err != nil {
		return nil, nil, nil, err
	}

	if assertion.Subject == nil || assertion.Subject.NameID == nil {
		return nil, nil, nil, apperror.NewUnauthorized("SAML assertion missing subject NameID")
	}
	if assertion.Subject.NameID.Value == "" {
		return nil, nil, nil, apperror.NewUnauthorized("SAML assertion NameID is empty")
	}
	return idp, cfg, assertion, nil
}

// samlIdentityMetadata maps the assertion's attributes and decides whether its
// email counts as verified.
func (s *federationService) samlIdentityMetadata(ctx context.Context, idp *IdentityProvider, cfg *SAMLProviderConfig, assertion *crewsaml.Assertion) (IdentityMetadata, error) {
	meta := extractSAMLClaims(assertion, cfg.AttributeMapping)
	email := meta.Email

	// F2: a SAML-asserted email is only treated as verified (and thus eligible to
	// merge into an existing local account) when its domain is on the provider's
	// configured email_domains allow-list. Otherwise EmailVerified stays false so
	// provisionUser can never silently merge on an unproven email; JIT creation of
	// a brand-new user still works.
	if email != "" {
		allowed, domErr := s.emailDomainRepo.FindByProviderID(ctx, idp.IdentityProviderID)
		if domErr != nil {
			return meta, apperror.NewInternal("email domain lookup failed", domErr)
		}
		// Present: the allow-list is the whole answer for SAML, never the
		// provider-type fallback in resolveFederatedEmailVerified (IDP-010).
		meta.EmailVerified, meta.EmailVerifiedPresent = samlEmailDomainAllowed(email, allowed), true
	}
	return meta, nil
}

// finishSAMLSSO is the exchange-code tail of the standalone SAML initiate flow.
func (s *federationService) finishSAMLSSO(ctx context.Context, idp *IdentityProvider, client *Client, rs *samlRelayState, externalSub, email string, meta IdentityMetadata) (*SAMLCallbackResult, error) {
	var err error
	var user *User
	var isNew bool

	err = database.RunInTx(ctx, s.db, func(ctx context.Context) error {

		existing, txErr := s.userIdentityRepo.FindByIdentityProviderAndSub(ctx, idp.TenantID, idp.IdentityProviderID, externalSub)
		if txErr != nil {
			return apperror.NewInternal("identity lookup failed", txErr)
		}

		if existing != nil {
			user, txErr = s.userRepo.FindByID(ctx, existing.UserID)
			if txErr != nil || user == nil {
				return apperror.NewInternal("user lookup failed", txErr)
			}
			if txErr = assertUserCanAuthenticate(user); txErr != nil {
				return txErr
			}
			_ = s.refreshMetadata(ctx, existing, meta)
		} else {
			// JIT is enforced inside provisionUser (single source of truth), which
			// runs the email-collision check FIRST — so a SAML user whose email
			// matches an existing account is routed to account-linking
			// (handleEmailCollision below) instead of being refused by a premature
			// JIT check when JIT is off. provisionUser still refuses a genuinely new
			// user when JIT is disabled.
			user, isNew, txErr = s.provisionUser(ctx, idp, externalSub, email, meta, &client.ClientID)
			if txErr != nil {
				return txErr
			}
		}
		return nil
	})
	if errors.Is(err, errIdentityCreatedConcurrently) {
		user, _, err = s.resolveExistingUserIdentity(ctx, idp, externalSub, false)
	}
	// F3: a verified-email collision must be surfaced for explicit confirmation,
	// never silently merged. Handle it consistently with the OIDC broker flow.
	if collisionErr := s.handleEmailCollision(ctx, err); collisionErr != nil {
		return nil, collisionErr
	}
	if err != nil {
		return nil, err
	}

	grant := samlExchangeGrant{UserID: user.UserID, ProviderIdentifier: idp.Identifier, ClientID: rs.ClientID, CodeChallenge: rs.CodeChallenge}
	code := uuid.New().String()
	if storeErr := s.samlStore.SetSession(ctx, samlExchangeKeyPrefix+code, grant, samlExchangeCodeTTL); storeErr != nil {
		return nil, apperror.NewInternal("failed to store SAML exchange code", storeErr)
	}

	redirectURI := rs.RedirectURI
	sep := "?"
	if len(redirectURI) > 0 {
		for _, c := range redirectURI {
			if c == '?' {
				sep = "&"
				break
			}
		}
	}
	redirectURI = redirectURI + sep + "code=" + code

	return &SAMLCallbackResult{
		RedirectURI: redirectURI,
		Code:        code,
		IsNew:       isNew,
	}, nil
}

// samlBrokerKeyPrefix holds a verified SAML identity between the ACS and the
// OAuth broker callback (60 s, single use).
const samlBrokerKeyPrefix = "saml:broker:"

// samlBrokerAssertion is what the ACS hands the broker callback: only the
// verified identity, never credentials.
type samlBrokerAssertion struct {
	ProviderIdentifier string           `json:"p"`
	ExternalSub        string           `json:"s"`
	Meta               IdentityMetadata `json:"m"`
	SessionIndex       string           `json:"si,omitempty"`
	// EmailVerifiedPresent is not serialised on IdentityMetadata.
	EmailVerifiedPresent bool `json:"ep,omitempty"`
}

// brokerCallbackURL is the OAuth broker callback (oauth.buildBrokerCallbackURL),
// the one address an operator registers at the provider.
func brokerCallbackURL(providerIdentifier string) string {
	return strings.TrimRight(config.AppPublicHostname, "/") + "/api/v1/oauth/callback/" + url.PathEscape(providerIdentifier)
}

// samlSessionIndex is the IdP's session for this sign-in, recorded like an
// OIDC upstream sid.
func samlSessionIndex(a *crewsaml.Assertion) string {
	for _, st := range a.AuthnStatements {
		if st.SessionIndex != "" {
			return st.SessionIndex
		}
	}
	return ""
}

// BrokerSAMLRequestURL starts the SAML leg of an /authorize?idp_hint sign-in:
// an AuthnRequest whose RelayState carries the broker session's state, so the
// ACS can finish at the OAuth broker callback (IDP-017).
func (s *federationService) BrokerSAMLRequestURL(ctx context.Context, providerIdentifier, brokerState string) (string, error) {
	idp, err := s.idpRepo.FindByIdentifier(ctx, providerIdentifier)
	if err != nil || idp == nil {
		return "", apperror.OnMiss(err, apperror.NewNotFound("identity provider"))
	}
	if idp.Status != shared.StatusActive {
		return "", apperror.NewValidation("identity provider is not active")
	}
	cfg, err := parseSAMLConfig(idp)
	if err != nil {
		return "", apperror.NewValidation(err.Error())
	}
	entityID, acsURL, metadataURL, sloURL := samlSPURLs(providerIdentifier)
	sp, err := buildSAMLServiceProvider(cfg, entityID, acsURL, metadataURL, sloURL)
	if err != nil {
		return "", apperror.NewInternal("failed to build SAML SP", err)
	}
	authnReq, err := sp.MakeAuthenticationRequest(sp.GetSSOBindingLocation(crewsaml.HTTPRedirectBinding), crewsaml.HTTPRedirectBinding, crewsaml.HTTPPostBinding)
	if err != nil {
		return "", apperror.NewInternal("failed to generate SAML AuthnRequest", err)
	}
	relay := &samlRelayState{
		ProviderIdentifier: providerIdentifier,
		RequestID:          authnReq.ID,
		Nonce:              uuid.New().String(),
		IssuedAt:           time.Now().Unix(),
		Purpose:            samlRelayPurposeBroker,
		BrokerState:        brokerState,
	}
	relayState, err := signRelayState(relay)
	if err != nil {
		return "", apperror.NewInternal("failed to generate relay state", err)
	}
	u, err := authnReq.Redirect(relayState, sp)
	if err != nil {
		return "", apperror.NewInternal("failed to generate SAML AuthnRequest", err)
	}
	return u.String(), nil
}

// takeSAMLBrokerAssertion redeems the ACS hand-off once, for this provider.
func (s *federationService) takeSAMLBrokerAssertion(ctx context.Context, code, providerIdentifier string) (*samlBrokerAssertion, error) {
	var a samlBrokerAssertion
	if code == "" || s.samlStore.GetDelSession(ctx, samlBrokerKeyPrefix+code, &a) != nil || a.ProviderIdentifier != providerIdentifier {
		return nil, apperror.NewUnauthorized("SAML sign-in not found or expired")
	}
	a.Meta.EmailVerifiedPresent = a.EmailVerifiedPresent
	return &a, nil
}

// enforceRelayStateSingleUse rejects a RelayState nonce that has already been
// seen, then records it so the same signed RelayState (and thus the same SAML
// Response) cannot be replayed. The HMAC-signed RelayState already guarantees
// integrity + a 15-minute TTL; this adds single-use on top. An empty nonce is
// treated as tampering and rejected (all issued RelayStates carry a nonce).
func (s *federationService) enforceRelayStateSingleUse(ctx context.Context, nonce string) error {
	if nonce == "" {
		return apperror.NewUnauthorized("invalid relay state")
	}
	seen, err := s.markSAMLMessageSeen(ctx, samlRelayNonceKeyPrefix+nonce)
	if err != nil {
		return err
	}
	if seen {
		// A value exists for this nonce — it has already been consumed.
		return apperror.NewUnauthorized("SAML relay state has already been used")
	}
	return nil
}

// ExchangeSAMLCode redeems a SAML exchange code (issued by HandleSAMLResponse)
// for the user's tokens. The code is single-use (GETDEL), only valid for the
// client it was issued to, and only with the PKCE verifier for the challenge
// sent at initiate, so a code leaked from the redirect URL is useless on its
// own (IDP-017).
func (s *federationService) ExchangeSAMLCode(ctx context.Context, in SAMLExchangeInput) (*LoginResponseDTO, error) {
	if in.Code == "" || in.ClientID == "" || in.CodeVerifier == "" {
		return nil, apperror.NewValidation("code, client_id and code_verifier are required")
	}
	var grant samlExchangeGrant
	if err := s.samlStore.GetDelSession(ctx, samlExchangeKeyPrefix+in.Code, &grant); err != nil {
		return nil, apperror.NewUnauthorized("SAML exchange code not found or expired")
	}
	if grant.ClientID != in.ClientID {
		return nil, apperror.NewUnauthorized("SAML exchange code was issued to another client")
	}
	if err := crypto.ValidatePKCEChallenge(in.CodeVerifier, grant.CodeChallenge, crypto.PKCEChallengeMethodS256); err != nil {
		return nil, apperror.NewUnauthorized("invalid code_verifier")
	}
	client, err := s.clientRepo.FindByClientIDAndIdentityProvider(ctx, grant.ClientID, grant.ProviderIdentifier)
	if err != nil || client == nil {
		return nil, apperror.OnMiss(err, apperror.NewNotFoundWithReason("client not found for this provider"))
	}
	user, err := s.userRepo.FindByID(ctx, grant.UserID)
	if err != nil || user == nil {
		return nil, apperror.OnMiss(err, apperror.NewUnauthorized("SAML exchange code not found or expired"))
	}
	if err := assertUserCanAuthenticate(user); err != nil {
		return nil, err
	}
	// SAML initiate takes no audience, so these tokens are addressed to the client.
	return s.generateTokens(ctx, user, client, "", "", true)
}

// SAMLMetadata returns the SP metadata XML for the given provider identifier.
func (s *federationService) SAMLMetadata(ctx context.Context, identifier string) ([]byte, error) {
	idp, err := s.idpRepo.FindByIdentifier(ctx, identifier)
	if err != nil || idp == nil {
		return nil, apperror.OnMiss(err, apperror.NewNotFound("identity provider"))
	}

	entityID, acsURL, metadataURL, sloURL := samlSPURLs(identifier)
	var sp *crewsaml.ServiceProvider
	if idp.ProviderType == shared.IDPTypeSAML && !hasSAMLIdPValues(idp) {
		sp, err = samlDraftServiceProvider(entityID, acsURL, metadataURL)
	} else {
		cfg, cfgErr := parseSAMLConfig(idp)
		if cfgErr != nil {
			return nil, apperror.NewValidation(fmt.Sprintf("invalid SAML config: %s", cfgErr))
		}
		sp, err = buildSAMLServiceProvider(cfg, entityID, acsURL, metadataURL, sloURL)
	}
	if err != nil {
		return nil, apperror.NewInternal("failed to build SAML SP", err)
	}

	metadata, err := samlSPMetadata(sp)
	if err != nil {
		return nil, apperror.NewInternal("failed to build SAML SP metadata", err)
	}
	xmlBytes, err := xml.MarshalIndent(metadata, "", "  ")
	if err != nil {
		return nil, apperror.NewInternal("failed to marshal SP metadata", err)
	}
	return append([]byte(xml.Header), xmlBytes...), nil
}
