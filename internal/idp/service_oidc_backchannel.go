package idp

import (
	"context"
	"errors"
	"strings"
	"time"

	oidclib "github.com/coreos/go-oidc/v3/oidc"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	jwtlib "github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// upstreamLogoutTokenMaxAge bounds how old an upstream logout token's iat may
// be; logout tokens often carry no exp (Back-Channel Logout 1.0 §2.4).
const upstreamLogoutTokenMaxAge = 10 * time.Minute

const upstreamLogoutReplayPrefix = "idp:bclogout:"

// HandleOIDCBackchannelLogout ends the local sessions an upstream OpenID
// provider says have ended (OIDC Back-Channel Logout 1.0, TOK-015). The logout
// token is validated against THAT provider — its discovered JWKS and issuer,
// aud = the provider client id — never against this server's own key. sid ends
// the sessions brokered from that upstream session; sub alone ends every
// session the user signed into through this provider.
func (s *federationService) HandleOIDCBackchannelLogout(ctx context.Context, providerIdentifier, logoutToken string) error {
	if strings.TrimSpace(logoutToken) == "" {
		return apperror.NewValidation("logout_token is required")
	}
	idp, err := s.idpRepo.FindByIdentifier(ctx, providerIdentifier)
	if err != nil || idp == nil || idp.Status != shared.StatusActive || idp.ProviderType == shared.IDPTypeSAML {
		return apperror.NewNotFound("identity provider not found")
	}
	if strings.TrimSpace(idp.IssuerOrEmpty()) == "" || idp.ProviderClientIDOrEmpty() == "" {
		return apperror.NewValidation("identity provider is not configured for OpenID Connect")
	}

	claims, err := s.validateUpstreamLogoutToken(ctx, idp.IssuerOrEmpty(), idp.ProviderClientIDOrEmpty(), logoutToken)
	if err != nil {
		return err
	}
	sid := stringClaim(claims, "sid")
	sub := stringClaim(claims, "sub")

	query := s.db.WithContext(ctx).Table("user_sessions").Select("user_id, user_session_uuid").
		Where("tenant_id = ? AND identity_provider_id = ? AND revoked_at IS NULL", idp.TenantID, idp.IdentityProviderID)
	if sid != "" {
		query = query.Where("idp_session_id = ?", sid)
	} else {
		identity, lookupErr := s.userIdentityRepo.FindByIdentityProviderAndSub(ctx, idp.TenantID, idp.IdentityProviderID, sub)
		if lookupErr != nil {
			return apperror.NewInternal("identity lookup failed", lookupErr)
		}
		if identity == nil {
			return nil // nobody signed in here through this account: nothing to end
		}
		query = query.Where("user_id = ?", identity.UserID)
	}
	var sessions []struct {
		UserID          int64
		UserSessionUUID uuid.UUID
	}
	if err := query.Find(&sessions).Error; err != nil {
		return apperror.NewInternal("session lookup failed", err)
	}
	if s.sessionService == nil {
		return apperror.NewInternal("session service not configured", nil)
	}
	for _, sess := range sessions {
		// RevokeSession also revokes the session's refresh tokens, which notifies
		// this server's own relying parties.
		if err := s.sessionService.RevokeSession(ctx, sess.UserID, sess.UserSessionUUID); err != nil {
			var notFound *apperror.NotFoundError
			if !errors.As(err, &notFound) { // ended concurrently: already done
				return apperror.NewInternal("session revocation failed", err)
			}
		}
	}
	return nil
}

// validateUpstreamLogoutToken checks a logout token per Back-Channel Logout
// 1.0 §2.6: signature, issuer and aud by the provider's own keys, a recent iat,
// the logout event, no nonce, a sub or sid, and a jti used once.
func (s *federationService) validateUpstreamLogoutToken(ctx context.Context, issuer, clientID, raw string) (map[string]any, error) {
	invalid := apperror.NewValidation("logout_token is invalid")
	claims, err := idpVerifyUpstreamJWT(s, ctx, issuer, clientID, raw)
	if err != nil {
		var internal *apperror.InternalError
		if errors.As(err, &internal) {
			return nil, err
		}
		return nil, invalid
	}
	iatValue, _ := claims["iat"].(float64)
	iat := time.Unix(int64(iatValue), 0)
	if iatValue <= 0 || time.Since(iat) > upstreamLogoutTokenMaxAge || time.Until(iat) > time.Minute {
		return nil, invalid
	}
	if events, ok := claims["events"].(map[string]any); !ok || events[jwtlib.BackchannelLogoutEventURI] == nil {
		return nil, invalid
	}
	if _, hasNonce := claims["nonce"]; hasNonce {
		return nil, invalid
	}
	if stringClaim(claims, "sub") == "" && stringClaim(claims, "sid") == "" {
		return nil, invalid
	}
	jti := stringClaim(claims, "jti")
	if jti == "" || s.samlStore == nil {
		return nil, invalid
	}
	fresh, err := s.samlStore.SetSessionNX(ctx, upstreamLogoutReplayPrefix+issuer+"|"+jti, true, upstreamLogoutTokenMaxAge+time.Minute)
	if err != nil {
		return nil, apperror.NewInternal("logout token replay check failed", err)
	}
	if !fresh {
		return nil, invalid
	}
	return claims, nil
}

// idpVerifyUpstreamJWT checks a JWT's signature, issuer and aud with the
// provider's discovered keys (expiry is the caller's business: logout tokens
// may carry none). A variable so tests can stub the network.
var idpVerifyUpstreamJWT = func(s *federationService, ctx context.Context, issuer, clientID, raw string) (map[string]any, error) {
	octx := oidclib.ClientContext(ctx, idpHTTPClientFactory())
	provider, err := s.getOrDiscoverProvider(octx, issuer)
	if err != nil {
		return nil, apperror.NewInternal("identity provider discovery failed", err)
	}
	token, err := provider.Verifier(&oidclib.Config{ClientID: clientID, Now: oidcSkewedNow(), SkipExpiryCheck: true}).Verify(octx, raw)
	if err != nil {
		return nil, err
	}
	var claims map[string]any
	if err := token.Claims(&claims); err != nil {
		return nil, err
	}
	return claims, nil
}
