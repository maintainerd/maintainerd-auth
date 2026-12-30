package idp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

func (s *federationService) ExchangeExternalToken(ctx context.Context, req FederationTokenRequestDTO) (*LoginResponseDTO, error) {
	return s.exchangeExternalToken(ctx, req, false, false)
}

// exchangeExternalToken is /federation/token and, through ExchangeUpstreamToken,
// the RFC 8693 upstream exchange at /oauth/token (IDP-029). accessToken: the
// token is an upstream access token, validated as one. clientAuthenticated: the
// OAuth token endpoint already authenticated req.ClientID with its own method.
func (s *federationService) exchangeExternalToken(ctx context.Context, req FederationTokenRequestDTO, accessToken, clientAuthenticated bool) (*LoginResponseDTO, error) {
	ctx, span := tracer.Start(ctx, "federation.exchange_external_token")
	defer span.End()
	span.SetAttributes(attribute.String("provider_identifier", req.ProviderIdentifier))

	// 1. Look up the configured external IDP.
	idp, err := s.idpRepo.FindByIdentifier(ctx, req.ProviderIdentifier)
	if err != nil || idp == nil {
		return nil, apperror.OnMiss(err, apperror.NewNotFound("identity provider"))
	}
	if idp.Status != shared.StatusActive {
		return nil, apperror.NewValidation("identity provider is not active")
	}
	// Off unless an admin enabled it for this provider. Before, every "Sign in
	// with X" connection silently exposed this exchange as well (IDP-015).
	if !idp.AllowTokenExchange {
		return nil, apperror.NewForbidden("token exchange is not enabled for this identity provider")
	}

	cfg, err := buildOIDCConfig(idp)
	if err != nil || idp.IssuerOrEmpty() == "" {
		return nil, apperror.NewValidation("identity provider is not configured for OIDC")
	}

	// 2. Validate the external ID token using OIDC discovery.
	// Uses the same idpValidateOIDCToken shared with resolveFederatedPrincipal.
	var claims map[string]interface{}
	if accessToken {
		claims, err = idpValidateUpstreamAccessToken(s, ctx, idp, cfg, req.ExternalToken)
	} else {
		claims, err = idpValidateOIDCToken(s, ctx, idp.IssuerOrEmpty(), idp.ProviderClientIDOrEmpty(), req.ExternalToken)
	}
	if err == nil {
		err = checkMicrosoftTenantAllowed(idp, claims)
	}
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "oidc validation failed")
		return nil, apperror.NewUnauthorized("external token validation failed")
	}
	if err := s.consumeExternalToken(ctx, claims); err != nil {
		return nil, err
	}

	externalSub := stringClaim(claims, "sub")
	if externalSub == "" {
		return nil, apperror.NewValidation("external token missing 'sub' claim")
	}
	span.SetAttributes(attribute.String("external_sub", externalSub))

	// 3. Build metadata from claims with attribute mapping.
	meta := extractMetadata(claims, cfg.AttributeMapping)
	email := meta.Email
	if email == "" {
		email = stringClaim(claims, "email")
	}

	// 4. Resolve the client lazily. Unknown identities should still honor the
	// JIT-disabled branch without requiring a client lookup, but JIT writes must
	// never happen before the client/provider connection is proven.
	var client *Client
	resolveClient := func() (*Client, error) {
		if client != nil {
			return client, nil
		}
		if s.clientRepo == nil {
			return nil, apperror.NewNotFoundWithReason("client not found for this provider")
		}

		found, lookupErr := s.clientRepo.FindByClientIDAndIdentityProvider(ctx, req.ClientID, req.ProviderIdentifier)
		if lookupErr != nil {
			return nil, apperror.NewInternal("client lookup failed", lookupErr)
		}
		// There is deliberately no fallback here. This used to retry the lookup
		// against the tenant's DEFAULT identity provider and accept whatever it
		// found, which meant a client not connected to the requesting provider
		// still authenticated as long as it was connected to the default one —
		// and, once the lookup started rejecting disabled connections, it became
		// the way to route around a connection an admin had just disabled.
		// A client is reachable from a provider only via an enabled connection.
		if found == nil {
			return nil, apperror.NewNotFoundWithReason("client not found for this provider")
		}
		// The connection must allow this client to exchange the provider's
		// tokens, and a confidential client must prove it is that client
		// (IDP-015, Keycloak's per-client token-exchange permission).
		grant, grantErr := s.clientRepo.FindTokenExchangeGrant(ctx, req.ClientID, req.ProviderIdentifier)
		if grantErr != nil {
			return nil, apperror.NewInternal("client lookup failed", grantErr)
		}
		if grant == nil || !grant.AllowTokenExchange {
			return nil, apperror.NewForbidden("this client may not exchange tokens from this identity provider")
		}
		if !clientAuthenticated && !grant.authenticates(req.ClientSecret, time.Now()) {
			return nil, apperror.NewUnauthorized("client authentication failed")
		}
		client = found
		return client, nil
	}

	// 5. Find or provision the user — same logic as resolveFederatedPrincipal
	// (shared validation/JIT path: idpValidateOIDCToken → extractMetadata →
	// find-or-provision via provisionUser/refreshMetadata).
	var user *User
	var isNew bool

	err = database.RunInTx(ctx, s.db, func(ctx context.Context) error {

		existing, err := s.userIdentityRepo.FindByIdentityProviderAndSub(ctx, idp.TenantID, idp.IdentityProviderID, externalSub)
		if err != nil {
			return apperror.NewInternal("identity lookup failed", err)
		}

		if existing != nil {
			user, err = s.userRepo.FindByID(ctx, existing.UserID)
			if err != nil || user == nil {
				return apperror.NewInternal("user not found for existing identity", err)
			}
			if err := assertUserCanAuthenticate(user); err != nil {
				return err
			}
			_ = s.refreshMetadata(ctx, existing, meta)
		} else {
			// JIT is NOT gated here. provisionUser enforces it in ONE place, and
			// crucially it checks the email collision FIRST — so an existing account
			// reached by a new provider's email is routed to account-linking (see
			// handleEmailCollision below) rather than being refused by a premature
			// JIT check. Gating here pre-empted that and blocked existing users from
			// linking whenever JIT was off.
			resolvedClient, clientErr := resolveClient()
			if clientErr != nil {
				return clientErr
			}
			var provisionErr error
			user, isNew, provisionErr = s.provisionUser(ctx, idp, externalSub, email, meta, &resolvedClient.ClientID)
			if provisionErr != nil {
				return provisionErr
			}
		}
		return nil
	})
	if errors.Is(err, errIdentityCreatedConcurrently) {
		user, _, err = s.resolveExistingUserIdentity(ctx, idp, externalSub, false)
	}
	if collisionErr := s.handleEmailCollision(ctx, err); collisionErr != nil {
		return nil, collisionErr
	}
	if err != nil {
		return nil, err
	}
	if client == nil {
		client, err = resolveClient()
		if err != nil {
			return nil, err
		}
	}

	// 6. authevent.Log auth event.
	userID := user.UserID
	desc := fmt.Sprintf("external login via %s", idp.Provider)
	if isNew {
		desc = fmt.Sprintf("JIT-provisioned via %s", idp.Provider)
	}
	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:    idp.TenantID,
		ActorUserID: &userID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthn,
		EventType:   authevent.AuthEventTypeTokenCreated,
		Severity:    authevent.AuthEventSeverityInfo,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr(desc),
	})

	span.SetStatus(codes.Ok, "")
	return s.generateTokens(ctx, user, client, req.Audience, req.Resource, false)
}

// federationTokenReplayPrefix namespaces the single-use marker of an upstream
// ID token exchanged at /federation/token.
const federationTokenReplayPrefix = "federation:exchanged:"

// consumeExternalToken makes an upstream ID token single-use here: it is
// recorded until it expires, and a second exchange is refused, so a captured ID
// token cannot mint session after session (IDP-015).
//
// It is known by its verified claims, never by its text: one signed token has
// many spellings that all verify (blanks, and the unused last bits of a base64
// part), so a hash of the text let a changed letter make a used token new.
func (s *federationService) consumeExternalToken(ctx context.Context, claims map[string]any) error {
	if s.samlStore == nil {
		return apperror.NewInternal("token replay store not configured", nil)
	}
	ttl := time.Minute
	if exp, ok := claims["exp"].(float64); ok {
		if d := time.Until(time.Unix(int64(exp), 0)); d > ttl {
			ttl = d
		}
	}
	content, err := json.Marshal(claims) // map keys are sorted, so equal claims give equal bytes
	if err != nil {
		return apperror.NewInternal("failed to record token use", err)
	}
	sum := sha256.Sum256(content)
	stored, err := s.samlStore.SetSessionNX(ctx, federationTokenReplayPrefix+hex.EncodeToString(sum[:]), true, ttl)
	if err != nil {
		return apperror.NewInternal("failed to record token use", err)
	}
	if !stored {
		return apperror.NewUnauthorized("external token has already been exchanged")
	}
	return nil
}

// resolveTokenEndpoint returns the provider's token endpoint: explicit
// token_endpoint → OIDC discovery → issuer-based legacy default. Providers
// like Google/Facebook/Cognito whose token endpoint is not at the issuer root
// are now resolved automatically via discovery.
func resolveTokenEndpoint(ctx context.Context, issuer string, cfg OIDCProviderConfig) string {
	if e := strings.TrimSpace(cfg.TokenEndpoint); e != "" {
		return e
	}
	if iss := strings.TrimSpace(issuer); iss != "" {
		if _, token, err := idpOIDCDiscover(ctx, iss); err == nil && strings.TrimSpace(token) != "" {
			return token
		}
	}
	return strings.TrimRight(issuer, "/") + "/oauth/token"
}

// authenticates reports whether secret proves the caller is the client: a
// public client (auth method none) has no secret to prove; every other client
// must present its current secret, or the previous one while it is still in its
// rotation grace period. A client that authenticates only with a key
// (private_key_jwt) cannot use this endpoint.
func (g *TokenExchangeGrant) authenticates(secret string, now time.Time) bool {
	if g.TokenEndpointAuthMethod == "none" {
		return true
	}
	if secret == "" {
		return false
	}
	if g.SecretHash != nil && security.CompareClientSecret(secret, *g.SecretHash) {
		return true
	}
	return g.PreviousSecretHash != nil && g.PreviousSecretExpiresAt != nil && now.Before(*g.PreviousSecretExpiresAt) &&
		security.CompareClientSecret(secret, *g.PreviousSecretHash)
}
