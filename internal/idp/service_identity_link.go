package idp

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// identityLinkTTL bounds how long a started link may sit unfinished. Short,
// because the user is redirected to the provider and straight back — anything
// longer only widens the window in which a pending request could be misused.
const identityLinkTTL = 10 * time.Minute

// IdentityLinkRequest is the pending state of an in-flight account link.
//
// Declared here rather than importing oauth.OAuthBrokerSession because oauth
// already depends on this package's neighbours; internal/app supplies the
// adapter. It maps onto the same table the login broker uses, discriminated by
// purpose.
type IdentityLinkRequest struct {
	ID                 int64
	UserID             int64
	TenantID           int64
	ClientID           int64
	IdentityProviderID int64
	ProviderIdentifier string
	State              string
	PKCEVerifier       string
	Nonce              string
	ExpiresAt          time.Time
	Consumed           bool
}

// IdentityLinkRequestStore persists in-flight link requests.
//
// Consume MUST be atomic and single-use: it returns an error if the row was
// already consumed. That is the replay defence — two callbacks racing the same
// state must not both succeed.
type IdentityLinkRequestStore interface {
	Create(ctx context.Context, req *IdentityLinkRequest) error
	FindByState(ctx context.Context, state string) (*IdentityLinkRequest, error)
	Consume(ctx context.Context, id int64) error
}

// StartIdentityLinkResult carries the provider redirect the caller must follow.
type StartIdentityLinkResult struct {
	AuthorizationURL string `json:"authorization_url"`
	State            string `json:"state"`
}

// StartIdentityLink begins attaching a provider identity to an ALREADY
// signed-in account.
//
// The request is bound to userID at this point, and the callback can only ever
// attach to the user recorded here. That binding is the account-linking CSRF
// defence: without it an attacker could start a link with their own provider
// account, induce the victim to complete the callback, and end up with a
// provider identity that signs into the victim's account.
func (s *federationService) StartIdentityLink(
	ctx context.Context,
	userID, tenantID, clientID int64,
	providerIdentifier, redirectURI string,
) (*StartIdentityLinkResult, error) {
	ctx, span := tracer.Start(ctx, "federation.start_identity_link")
	defer span.End()

	if s.linkStore == nil {
		return nil, apperror.NewInternal("identity link store not configured", nil)
	}

	idp, err := s.idpRepo.FindByIdentifier(ctx, providerIdentifier)
	if err != nil || idp == nil {
		return nil, apperror.OnMiss(err, apperror.NewNotFound("identity provider"))
	}
	// Only providers belonging to the caller's tenant, and only active ones.
	// Without the tenant check a user could enumerate and link a provider from
	// another tenant.
	if idp.TenantID != tenantID {
		return nil, apperror.NewNotFound("identity provider")
	}
	if idp.Status != shared.StatusActive {
		return nil, apperror.NewValidation("identity provider is not active")
	}

	redirectURI, err = s.linkRedirectURI(ctx, clientID, providerIdentifier, redirectURI)
	if err != nil {
		return nil, err
	}

	info, err := s.ResolveBrokerProvider(ctx, providerIdentifier)
	if err != nil {
		return nil, err
	}

	state, err := randomURLToken(32)
	if err != nil {
		return nil, apperror.NewInternal("failed to generate link state", err)
	}
	nonce, err := randomURLToken(32)
	if err != nil {
		return nil, apperror.NewInternal("failed to generate link nonce", err)
	}
	// LinkedIn rejects a code_challenge/verifier presented with the client_secret
	// (invalid_client), so its leg runs without PKCE — an empty verifier makes the
	// callback exchange omit code_verifier. Every other provider keeps PKCE.
	usePKCE := idp.Provider != shared.IDPProviderLinkedIn
	verifier := ""
	if usePKCE {
		verifier, err = randomURLToken(48)
		if err != nil {
			return nil, apperror.NewInternal("failed to generate PKCE verifier", err)
		}
	}

	if err := s.linkStore.Create(ctx, &IdentityLinkRequest{
		UserID:             userID,
		TenantID:           tenantID,
		ClientID:           clientID,
		IdentityProviderID: idp.IdentityProviderID,
		ProviderIdentifier: providerIdentifier,
		State:              state,
		PKCEVerifier:       verifier,
		Nonce:              nonce,
		ExpiresAt:          time.Now().Add(identityLinkTTL),
	}); err != nil {
		return nil, err
	}

	authorizeURL, err := buildProviderAuthorizeURL(info, redirectURI, state, nonce, verifier, usePKCE)
	if err != nil {
		return nil, err
	}

	return &StartIdentityLinkResult{AuthorizationURL: authorizeURL, State: state}, nil
}

// linkRedirectURI is where the provider sends the browser back. By default the
// broker callback, which passes a link on to the account page: it is the address
// that sign-in needs at the provider anyway, so linking needs no second one
// (IDP-057). A client may name its own page instead. The provider sends a code
// there, so it has to be registered, or it would be an open redirect.
func (s *federationService) linkRedirectURI(ctx context.Context, clientID int64, providerIdentifier, requested string) (string, error) {
	if requested == "" {
		return brokerCallbackURL(providerIdentifier), nil
	}
	return requested, s.validateSAMLRedirectURI(ctx, clientID, requested)
}

// CompleteIdentityLink finishes the flow: verify the state belongs to this
// caller, consume it, exchange the code with the provider server-side, and
// attach the resulting identity to the caller's account.
//
// It never issues a session. Linking is not a sign-in — the caller is already
// authenticated, and minting one here would let this endpoint be used to
// switch accounts.
func (s *federationService) CompleteIdentityLink(
	ctx context.Context,
	userID int64,
	state, code, redirectURI string,
) (*IdentityDTO, error) {
	ctx, span := tracer.Start(ctx, "federation.complete_identity_link")
	defer span.End()

	if s.linkStore == nil {
		return nil, apperror.NewInternal("identity link store not configured", nil)
	}
	if strings.TrimSpace(state) == "" || strings.TrimSpace(code) == "" {
		return nil, apperror.NewValidation("state and code are required")
	}

	req, err := s.linkStore.FindByState(ctx, state)
	if err != nil {
		return nil, err
	}
	// 400, not 401 (AUN-030): the session is valid, the request is not; a 401 makes
	// the client refresh and replay the callback. One error for every rejection: an attacker probing states must not be able
	// to tell "no such state" from "belongs to someone else" from "expired".
	if req == nil || req.Consumed || time.Now().After(req.ExpiresAt) || req.UserID != userID {
		return nil, apperror.NewValidation("this link request is no longer valid")
	}

	// Consume BEFORE the upstream exchange. Single-use is enforced by the store,
	// so a replayed callback fails here rather than performing a second exchange.
	if err := s.linkStore.Consume(ctx, req.ID); err != nil {
		return nil, apperror.NewValidation("this link request is no longer valid")
	}

	redirectURI, err = s.linkRedirectURI(ctx, req.ClientID, req.ProviderIdentifier, redirectURI)
	if err != nil {
		return nil, err
	}

	idp, err := s.idpRepo.FindByID(ctx, req.IdentityProviderID)
	if err != nil || idp == nil {
		return nil, apperror.OnMiss(err, apperror.NewNotFound("identity provider"))
	}
	cfg, err := buildOIDCConfig(idp)
	if err != nil {
		return nil, apperror.NewValidation("identity provider configuration is invalid")
	}
	clientSecret, err := idp.DecryptedProviderClientSecretStrict()
	if err != nil {
		return nil, apperror.NewInternal("provider client secret unavailable", err)
	}

	// OAuth2-only providers (github/facebook/twitter) issue no id_token, so link
	// them from their userinfo profile instead of the OIDC token path. Attaches
	// through the same guarded helper LinkIdentity uses.
	if profileFor(idp.Provider).oauth2Only {
		return s.linkOAuth2OnlyIdentity(ctx, userID, idp, cfg, clientSecret, code, req.PKCEVerifier, redirectURI)
	}

	// OIDC providers: server-side exchange, then validate the id_token (issuer,
	// audience, nonce) before we trust its sub. The client secret never reaches
	// the browser.
	rawIDToken, _, err := s.exchangeUpstreamCode(ctx, idp, cfg, clientSecret, code, req.PKCEVerifier, req.Nonce, redirectURI)
	if err != nil {
		return nil, err
	}

	// Reuse the existing link path, which re-validates the token and refuses an
	// identity already attached to a different account.
	return s.LinkIdentity(ctx, userID, req.TenantID, LinkIdentityRequestDTO{
		ProviderIdentifier: req.ProviderIdentifier,
		ExternalToken:      rawIDToken,
	})
}

// buildProviderAuthorizeURL assembles the upstream authorization request.
func buildProviderAuthorizeURL(info *BrokerProviderInfo, redirectURI, state, nonce, verifier string, usePKCE bool) (string, error) {
	u, err := url.Parse(info.AuthorizationEndpoint)
	if err != nil {
		return "", apperror.NewValidation("identity provider has an invalid authorization endpoint")
	}

	scopes := info.Scopes
	if len(scopes) == 0 {
		scopes = []string{"openid", "profile", "email"}
	}

	q := u.Query()
	q.Set("response_type", "code")
	q.Set("client_id", info.ClientID)
	q.Set("redirect_uri", redirectURI)
	q.Set("scope", strings.Join(scopes, " "))
	q.Set("state", state)
	q.Set("nonce", nonce)
	if usePKCE {
		q.Set("code_challenge", crypto.GeneratePKCEChallenge(verifier))
		q.Set("code_challenge_method", "S256")
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// randomURLToken returns n bytes of CSPRNG output, URL-safe encoded.
func randomURLToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("random token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
