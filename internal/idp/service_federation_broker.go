package idp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"strings"

	"github.com/maintainerd/maintainerd-auth/internal/authn"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"golang.org/x/oauth2"
	"gorm.io/gorm"
)

// resolveAuthorizeEndpoint resolves a provider's authorization endpoint: the
// explicit authorization_endpoint when configured, otherwise via OIDC discovery
// from the issuer.
func (s *federationService) resolveAuthorizeEndpoint(ctx context.Context, issuer string, cfg OIDCProviderConfig) (string, error) {
	if e := strings.TrimSpace(cfg.AuthorizationEndpoint); e != "" {
		return e, nil
	}
	if strings.TrimSpace(issuer) == "" {
		return "", apperror.NewValidation("identity provider has no authorization_endpoint or issuer")
	}
	authorize, _, err := idpOIDCDiscover(ctx, issuer)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(authorize) == "" {
		return "", apperror.NewValidation("OIDC discovery returned no authorization endpoint")
	}
	return authorize, nil
}

// ResolveBrokerProvider implements FederationService.
func (s *federationService) ResolveBrokerProvider(ctx context.Context, idpIdentifier string) (*BrokerProviderInfo, error) {
	idp, err := s.idpRepo.FindByIdentifier(ctx, idpIdentifier)
	if err != nil || idp == nil {
		return nil, apperror.NewNotFound("identity provider not found")
	}
	if idp.Status != shared.StatusActive {
		return nil, apperror.NewValidation("identity provider is not active")
	}

	cfg, err := buildOIDCConfig(idp)
	if err != nil {
		return nil, apperror.NewValidation("identity provider configuration is invalid")
	}
	if strings.TrimSpace(idp.ProviderClientIDOrEmpty()) == "" {
		return nil, apperror.NewValidation("identity provider missing OAuth2 client_id")
	}

	authorize, err := s.resolveAuthorizeEndpoint(ctx, idp.IssuerOrEmpty(), cfg)
	if err != nil {
		return nil, err
	}

	return &BrokerProviderInfo{
		AuthorizationEndpoint: authorize,
		ClientID:              idp.ProviderClientIDOrEmpty(),
		Scopes:                brokerScopesOrDefault(idp.Provider, cfg.Scopes),
	}, nil
}

// brokerScopesOrDefault resolves the scopes sent to the upstream authorize URL.
//
// oauth2-only providers (github/facebook/twitter) do NOT understand the OIDC
// scopes (openid/profile/email) — GitHub in particular treats `openid`/`profile`
// as unknown and `email` is not even a valid GitHub scope (it is `user:email`).
// So for these providers we use their REQUIRED provider-specific scopes verbatim,
// ignoring whatever OIDC-style scopes the form saved — otherwise the token has no
// access to the user's email and the login yields an emailless account. OIDC
// providers keep their configured scopes (or the openid minimum when empty), so
// the id_token is issued.
func brokerScopesOrDefault(provider string, scopes []string) []string {
	if p := profileFor(provider); p.oauth2Only {
		// oauth2-only providers use their registry scopes verbatim (OIDC scopes
		// don't apply). Fall back to a minimal email read if a profile omits them.
		if len(p.brokerScopes) > 0 {
			return p.brokerScopes
		}
		return []string{"email"}
	}
	if len(scopes) > 0 {
		return scopes
	}
	return []string{"openid", "profile", "email"}
}

// exchangeUpstreamCode performs the provider leg of an OAuth2/OIDC round trip:
// redeem the authorization code with PKCE, then validate the returned id_token
// against the provider's issuer and our registered client_id, and confirm the
// nonce matches the one this flow generated.
//
// Shared by brokered sign-in and account linking. Both need exactly these
// checks, and a second copy would be free to drift — a missing nonce comparison
// in either path reopens id_token replay.
func (s *federationService) exchangeUpstreamCode(
	ctx context.Context,
	idp *IdentityProvider,
	cfg OIDCProviderConfig,
	clientSecret, code, pkceVerifier, nonce, redirectURI string,
) (string, map[string]any, error) {
	oauth2Cfg := &oauth2.Config{
		ClientID:     idp.ProviderClientIDOrEmpty(),
		ClientSecret: clientSecret,
		RedirectURL:  redirectURI,
		Endpoint: oauth2.Endpoint{
			TokenURL:  resolveTokenEndpoint(ctx, idp.IssuerOrEmpty(), cfg),
			AuthStyle: profileFor(idp.Provider).tokenAuthStyle,
		},
	}

	// An empty verifier means the broker ran this provider's leg WITHOUT PKCE
	// (e.g. LinkedIn, which rejects PKCE + client_secret): omit code_verifier and
	// do a plain confidential-client exchange. Otherwise complete PKCE.
	tok, err := func() (*oauth2.Token, error) {
		if pkceVerifier == "" {
			return idpOAuth2Exchange(ctx, oauth2Cfg, code)
		}
		return idpOAuth2ExchangeWithPKCE(ctx, oauth2Cfg, code, pkceVerifier)
	}()
	if err != nil {
		// Surface the upstream provider's actual error (oauth2.RetrieveError
		// carries the token endpoint's status + response body) so a broker
		// exchange failure is diagnosable instead of an opaque 401.
		slog.Warn("idp code exchange failed",
			"provider", idp.Provider, "token_url", oauth2Cfg.Endpoint.TokenURL, "err", err.Error())
		return "", nil, apperror.NewUnauthorized("failed to exchange authorization code")
	}

	// Pure-OAuth2 providers (github/facebook/twitter) never return an id_token —
	// there is nothing to validate a nonce against. The code itself is already
	// bound to this browser by PKCE (S256) and to this flow by the single-use
	// broker session/state, which is the same protection the OIDC path relies on
	// beyond the id_token. Identity therefore comes from the userinfo endpoint.
	if isOAuth2OnlyProvider(idp.Provider) {
		claims, uerr := s.fetchUserinfoClaims(ctx, idp, cfg, oauth2Cfg, tok)
		if uerr != nil {
			return "", nil, uerr
		}
		return "", claims, nil
	}

	rawIDTok, ok := tok.Extra("id_token").(string)
	if !ok || strings.TrimSpace(rawIDTok) == "" {
		return "", nil, apperror.NewUnauthorized("provider did not return an id_token")
	}
	claims, err := s.validateOIDCToken(ctx, idp.IssuerOrEmpty(), idp.ProviderClientIDOrEmpty(), rawIDTok)
	if err == nil {
		err = checkMicrosoftTenantAllowed(idp, claims)
	}
	if err != nil {
		return "", nil, apperror.NewUnauthorized("failed to validate provider token")
	}
	// Every flow that reaches here generated and stored a nonce, so an empty one
	// means a corrupted or forged session — fail closed rather than skipping the
	// id_token replay check.
	if nonce == "" {
		return "", nil, apperror.NewUnauthorized("missing nonce for provider token validation")
	}
	// Nonce is verified when the provider echoes it. LinkedIn's OIDC does NOT
	// return the nonce claim; requiring it unconditionally made every LinkedIn
	// login fail. When the claim is ABSENT we accept (PKCE + single-use broker
	// session still bind the exchange); when it is PRESENT it MUST match, so a
	// provider that does echo it cannot have a replayed/forged value slip past.
	tokNonce, hasNonce := claims["nonce"].(string)
	if hasNonce && strings.TrimSpace(tokNonce) != "" && tokNonce != nonce {
		return "", nil, apperror.NewUnauthorized("provider token nonce mismatch")
	}
	return rawIDTok, claims, nil
}

// fetchUserinfoClaims retrieves the profile of a pure-OAuth2 provider from its
// userinfo endpoint, normalizing the subject: GitHub/Twitter return a numeric
// `id` rather than `sub`, and stringClaim now formats those. Returns a claims
// map shaped like an OIDC id_token so the rest of the pipeline is unchanged.
func (s *federationService) fetchUserinfoClaims(
	ctx context.Context,
	idp *IdentityProvider,
	cfg OIDCProviderConfig,
	oauth2Cfg *oauth2.Config,
	tok *oauth2.Token,
) (map[string]any, error) {
	userinfoURL := strings.TrimSpace(cfg.UserinfoEndpoint)
	if userinfoURL == "" {
		// Validation requires an explicit userinfo endpoint for active oauth2-only
		// providers, so this is a misconfiguration rather than a user error.
		return nil, apperror.NewValidation("identity provider missing userinfo endpoint")
	}
	// X only returns the email when confirmed_email is explicitly requested on the
	// /2/users/me call (in addition to the users.email scope + the app's email
	// permission). Add it here so a provider configured with the bare endpoint
	// still gets the address, without the operator editing the userinfo URL.
	if idp.Provider == shared.IDPProviderTwitter && !strings.Contains(userinfoURL, "user.fields=") {
		sep := "?"
		if strings.Contains(userinfoURL, "?") {
			sep = "&"
		}
		userinfoURL += sep + "user.fields=confirmed_email"
	}
	resp, err := idpOAuth2GetUserinfo(ctx, oauth2Cfg, tok, userinfoURL)
	if err != nil {
		return nil, apperror.NewUnauthorized("failed to fetch user info from provider")
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxUpstreamResponseBytes))
	if err != nil {
		return nil, apperror.NewUnauthorized("failed to read user info response")
	}
	var claims map[string]any
	if err := json.Unmarshal(body, &claims); err != nil {
		return nil, apperror.NewUnauthorized("failed to parse user info response")
	}
	// Apply this provider's registry quirks: claim normalization (numeric id →
	// sub, provider-specific avatar/data-envelope) then any second-fetch
	// augmentation (GitHub /user/emails for the verified email). See profileFor
	// in provider_profiles.go — the one place a provider's uniqueness lives.
	profile := profileFor(idp.Provider)
	if profile.normalizeClaims != nil {
		profile.normalizeClaims(claims)
	}
	if profile.augmentClaims != nil {
		profile.augmentClaims(ctx, oauth2Cfg, tok, userinfoURL, claims)
	}
	return claims, nil
}

// ResolveBrokerUser implements FederationService.
// mfaPending means the caller runs the login MFA step next (OAU-006): no
// session is created here, the MFA step creates the acr=2 one.
// brokerUpstreamIdentity is the verified upstream identity of a broker sign-in:
// for OIDC/OAuth2 the code exchange, for SAML the assertion the ACS verified
// and handed over under code (IDP-017). upstreamSID is the provider's session
// (OIDC sid, SAML SessionIndex).
func (s *federationService) brokerUpstreamIdentity(ctx context.Context, idp *IdentityProvider, code, pkceVerifier, nonce, redirectURI string) (externalSub, email string, meta IdentityMetadata, upstreamSID string, err error) {
	if idp.ProviderType == shared.IDPTypeSAML {
		a, err := s.takeSAMLBrokerAssertion(ctx, code, idp.Identifier)
		if err != nil {
			return "", "", meta, "", err
		}
		return a.ExternalSub, a.Meta.Email, a.Meta, a.SessionIndex, nil
	}

	cfg, err := buildOIDCConfig(idp)
	if err != nil {
		return "", "", meta, "", apperror.NewValidation("identity provider configuration is invalid")
	}
	// Fail closed: a key/corruption failure must abort the exchange, never POST the
	// raw ciphertext blob upstream as if it were the client secret.
	clientSecret, err := idp.DecryptedProviderClientSecretStrict()
	if err != nil {
		return "", "", meta, "", apperror.NewInternal("provider client secret unavailable", err)
	}
	if idp.ProviderClientIDOrEmpty() == "" || clientSecret == "" {
		return "", "", meta, "", apperror.NewValidation("identity provider missing OAuth2 client credentials")
	}

	_, claims, err := s.exchangeUpstreamCode(ctx, idp, cfg, clientSecret, code, pkceVerifier, nonce, redirectURI)
	if err != nil {
		return "", "", meta, "", err
	}

	// stringClaim (not a bare type assertion): GitHub/Twitter subjects arrive as
	// JSON numbers, which would otherwise read as "" and fail here.
	externalSub = stringClaim(claims, "sub")
	if externalSub == "" {
		return "", "", meta, "", apperror.NewUnauthorized("provider returned no subject claim")
	}

	meta = extractMetadata(claims, cfg.AttributeMapping)
	email = meta.Email
	if email == "" {
		email = stringClaim(claims, "email")
	}
	upstreamSID, _ = claims["sid"].(string)
	return externalSub, email, meta, upstreamSID, nil
}

func (s *federationService) ResolveBrokerUser(ctx context.Context, idpID int64, code, pkceVerifier, nonce, redirectURI string, clientID int64, mfaPending bool) (*BrokerResolvedUser, error) {
	idp, err := s.idpRepo.FindByID(ctx, idpID)
	if err != nil || idp == nil {
		return nil, apperror.NewNotFound("identity provider not found")
	}
	if idp.Status != shared.StatusActive {
		return nil, apperror.NewValidation("identity provider is not active")
	}
	// Without the MFA step, refuse before the upstream exchange, so no account
	// is provisioned for a sign-in that cannot complete.
	if !mfaPending {
		if err := s.refuseWhenMFAEnforced(ctx, idp.TenantID); err != nil {
			return nil, err
		}
	}

	externalSub, email, meta, upstreamSID, err := s.brokerUpstreamIdentity(ctx, idp, code, pkceVerifier, nonce, redirectURI)
	if err != nil {
		return nil, err
	}

	var user *User
	var identitySub string
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txUserIdentityRepo := s.userIdentityRepo.WithTx(tx)
		txUserRepo := s.userRepo.WithTx(tx)

		existing, txErr := txUserIdentityRepo.FindByIdentityProviderAndSub(ctx, idp.TenantID, idp.IdentityProviderID, externalSub)
		if txErr != nil {
			return apperror.NewInternal("identity lookup failed", txErr)
		}
		if existing != nil {
			var lookupErr error
			user, lookupErr = txUserRepo.FindByID(ctx, existing.UserID)
			if lookupErr != nil || user == nil {
				return apperror.NewInternal("user not found for existing identity", lookupErr)
			}
			if lookupErr = assertUserCanAuthenticate(user); lookupErr != nil {
				return lookupErr
			}
		} else {
			u, _, txErr := s.provisionUser(ctx, tx, idp, externalSub, email, meta, &clientID)
			if txErr != nil {
				return txErr
			}
			user = u
		}

		identity, txErr := txUserIdentityRepo.FindByUserIDAndIdentityProviderID(ctx, user.UserID, idp.IdentityProviderID)
		if txErr != nil || identity == nil {
			return apperror.NewInternal("failed to resolve internal identity", txErr)
		}
		identitySub = identity.Sub
		return nil
	})
	if errors.Is(err, errIdentityCreatedConcurrently) {
		user, identitySub, err = s.resolveExistingUserIdentity(ctx, idp, externalSub, false)
	}
	var collision *errEmailCollision
	if errors.As(err, &collision) {
		// Fail closed: without an account-link service we cannot create a
		// confirmation request, and we must never silently merge. Surface the
		// collision as an error instead of dereferencing a nil service.
		if s.accountLinkSvc == nil {
			return nil, apperror.NewConflict("this email is already associated with an existing account and account linking is not available")
		}
		req, initErr := s.accountLinkSvc.Initiate(ctx, authn.InitiateAccountLinkInput{
			TenantID:           collision.tenantID,
			ExistingUserID:     collision.existingUserID,
			IdentityProviderID: collision.identityProviderID,
			ProviderName:       collision.providerName,
			ProviderSubject:    collision.providerSub,
			ProviderEmail:      collision.providerEmail,
			ProviderClaims:     collision.providerClaims,
			IPAddress:          middleware.ClientIPFromContext(ctx),
		})
		if initErr != nil {
			return nil, initErr
		}
		return &BrokerResolvedUser{
			AccountLinkToken:    req.ConfirmationToken,
			AccountLinkProvider: collision.providerName,
			AccountLinkEmail:    collision.providerEmail,
		}, nil
	}
	if err != nil {
		return nil, err
	}
	if mfaPending {
		return &BrokerResolvedUser{UserID: user.UserID, UserUUID: user.UserUUID, IdentitySub: identitySub, UpstreamSID: strings.TrimSpace(upstreamSID)}, nil
	}
	// Record the upstream session: idp_session_id is how an upstream provider's
	// back-channel logout locates the session it just ended. The column and its
	// index already existed and were never written.
	brokerAttrs := authn.SessionAttributes{
		AMR:                []string{"federated"},
		ACR:                "1",
		IdentityProviderID: &idp.IdentityProviderID,
	}
	if strings.TrimSpace(upstreamSID) != "" {
		brokerAttrs.IDPSessionID = &upstreamSID
	}
	sessionID, err := s.createBrokerSession(ctx, user, clientID, brokerAttrs)
	if err != nil {
		return nil, err
	}

	return &BrokerResolvedUser{
		UserID:      user.UserID,
		UserUUID:    user.UserUUID,
		IdentitySub: identitySub,
		SessionID:   sessionID,
	}, nil
}
