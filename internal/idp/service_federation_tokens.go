package idp

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/authn"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jsonutil"
	jwtlib "github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

func (s *federationService) createBrokerSession(ctx context.Context, user *User, clientID int64, attrs authn.SessionAttributes) (string, error) {
	if s.sessionService == nil {
		return "", nil
	}
	var client *Client
	if clientID > 0 && s.clientRepo != nil {
		client, _ = s.clientRepo.FindByID(ctx, clientID)
	}
	var clientTenantID int64
	if client != nil {
		clientTenantID = client.TenantID
	}
	policy := s.resolveFederationSessionPolicy(ctx, client)
	if svc, ok := s.sessionService.(policyAwareSessionService); ok {
		if err := svc.EnforceConcurrentLimitWithPolicy(ctx, user.UserUUID, user.UserID, policy); err != nil {
			return "", apperror.NewInternal("session limit enforcement failed", err)
		}
		if client != nil && client.ClientID > 0 {
			cid := client.ClientID
			attrs.ClientID = &cid
		}
		sess, err := svc.CreateSessionWithPolicy(ctx, user.UserID, clientTenantID, middleware.ClientIPFromContext(ctx), middleware.UserAgentFromContext(ctx), policy, attrs)
		if err != nil {
			return "", apperror.NewInternal("session creation failed", err)
		}
		return sess.UserSessionUUID.String(), nil
	}
	if err := s.sessionService.EnforceConcurrentLimit(ctx, user.UserUUID, user.UserID); err != nil {
		return "", apperror.NewInternal("session limit enforcement failed", err)
	}
	sess, err := s.sessionService.CreateSession(ctx, user.UserID, clientTenantID, middleware.ClientIPFromContext(ctx), middleware.UserAgentFromContext(ctx))
	if err != nil {
		return "", apperror.NewInternal("session creation failed", err)
	}
	return sess.UserSessionUUID.String(), nil
}

// federatedAMR is what every federated credential asserts: the upstream login
// was not verified as multi-factor here, so `mfa` would be a false claim
// (IDP-012). It matches the session row the same login records.
var federatedAMR = []string{"federated"}

// federationSub is the `sub` the user carries at this client, by the same rule
// as the OAuth grants (resolveUserSub): the built-in identity first, else the
// first identity whose provider is enabled on the client. Each entry point used
// to pick its own identity row, so SAML and oauth2-callback minted the upstream
// NameID / provider user id as `sub` (IDP-014).
func (s *federationService) federationSub(ctx context.Context, userID, clientID int64) (string, error) {
	identity, err := s.userIdentityRepo.FindByUserIDAndClientReachable(ctx, userID, clientID)
	if err != nil {
		return "", apperror.NewInternal("identity resolution failed", err)
	}
	if identity == nil {
		return "", apperror.NewUnauthorized("no sign-in method of this account is enabled for this application")
	}
	return identity.Sub, nil
}

// resolveTokenAudience applies the OAuth token endpoint's rule: a requested API
// audience must be verified against the client's linked APIs; nothing
// requested keeps aud = client_id.
func (s *federationService) resolveTokenAudience(ctx context.Context, client *Client, audience, resource string) (string, error) {
	if strings.TrimSpace(audience) == "" && strings.TrimSpace(resource) == "" {
		return "", nil
	}
	if s.audienceResolver == nil {
		return "", apperror.NewValidation("the requested audience could not be verified")
	}
	return s.audienceResolver.ResolveAudience(ctx, client.TenantID, client.ClientID, audience, resource)
}

// generateTokens mints the federated login's tokens. issueRefresh is false for
// /federation/token, which trades a short-lived upstream ID token and must not
// turn it into a long-lived refresh credential (IDP-015).
func (s *federationService) generateTokens(ctx context.Context, user *User, client *Client, audience, resource string, issueRefresh bool) (*LoginResponseDTO, error) {
	var sessionID string
	var genClientTenantID int64
	if client != nil {
		genClientTenantID = client.TenantID
	}
	if err := s.refuseWhenMFAEnforced(ctx, genClientTenantID); err != nil {
		return nil, err
	}
	sub, err := s.federationSub(ctx, user.UserID, client.ClientID)
	if err != nil {
		return nil, err
	}
	apiAudience, err := s.resolveTokenAudience(ctx, client, audience, resource)
	if err != nil {
		return nil, err
	}
	policy := s.resolveFederationSessionPolicy(ctx, client)
	if s.sessionService != nil {
		if svc, ok := s.sessionService.(policyAwareSessionService); ok {
			if err := svc.EnforceConcurrentLimitWithPolicy(ctx, user.UserUUID, user.UserID, policy); err != nil {
				return nil, apperror.NewInternal("session limit enforcement failed", err)
			}
			genAttrs := authn.SessionAttributes{AMR: federatedAMR, ACR: "1"}
			if client != nil && client.ClientID > 0 {
				cid := client.ClientID
				genAttrs.ClientID = &cid
			}
			sess, err := svc.CreateSessionWithPolicy(ctx, user.UserID, genClientTenantID, middleware.ClientIPFromContext(ctx), middleware.UserAgentFromContext(ctx), policy, genAttrs)
			if err != nil {
				return nil, apperror.NewInternal("session creation failed", err)
			}
			sessionID = sess.UserSessionUUID.String()
		} else {
			if err := s.sessionService.EnforceConcurrentLimit(ctx, user.UserUUID, user.UserID); err != nil {
				return nil, apperror.NewInternal("session limit enforcement failed", err)
			}
			sess, err := s.sessionService.CreateSession(ctx, user.UserID, genClientTenantID, middleware.ClientIPFromContext(ctx), middleware.UserAgentFromContext(ctx))
			if err != nil {
				return nil, apperror.NewInternal("session creation failed", err)
			}
			sessionID = sess.UserSessionUUID.String()
		}
	}

	accessOpts := &jwtlib.AccessTokenOptions{
		AMR:       federatedAMR,
		ACR:       jwtlib.ACRLevel1,
		SessionID: sessionID,
		// These tokens are handed to the calling app, so they are its credential,
		// not a hosted-login session (OAU-001): /authorize and consent must not
		// accept them unless the app is first-party.
		ExtraClaims: map[string]any{middleware.OAuthIssuedClaim: true},
	}
	if policy.AccessTokenTTLSeconds > 0 {
		accessOpts.AccessTokenTTL = time.Duration(policy.AccessTokenTTLSeconds) * time.Second
	}
	if apiAudience != "" && s.audienceResolver != nil {
		perms, permErr := s.audienceResolver.UserPermissionNamesForAudience(ctx, user.UserID, client.TenantID, client.ClientID, apiAudience)
		if permErr != nil {
			return nil, apperror.NewInternal("permission lookup failed", permErr)
		}
		if len(perms) > 0 {
			accessOpts.ExtraClaims["permissions"] = perms
		}
	}

	realm := federationTokenRealm(client)
	accessToken, err := s.minter.MintAccessToken(ctx, jwtlib.AccessTokenRequest{
		Subject:      sub,
		Scope:        shared.DefaultTokenScope,
		ClientID:     *client.Identifier,
		ClientDomain: client.Domain,
		Audience:     apiAudience,
		Realm:        realm,
		TenantUUID:   shared.TenantUUIDStringByID(ctx, client.TenantID),
		Options:      accessOpts,
	})
	if err != nil {
		return nil, apperror.NewInternal("access token generation failed", err)
	}

	profile := &jwtlib.UserProfile{
		PreferredUsername:   user.Username,
		Email:               user.Email,
		EmailVerified:       user.IsEmailVerified,
		PhoneNumber:         user.Phone,
		PhoneNumberVerified: user.IsPhoneVerified,
	}
	if !user.UpdatedAt.IsZero() {
		profile.UpdatedAt = user.UpdatedAt.Unix()
	}
	idToken, err := idpGenerateIDTokenWithContext(ctx, sub, jwtlib.TokenIssuerPtr(client.Domain), *client.Identifier, realm, profile, "", &jwtlib.IDTokenParams{
		RequestedScopes: strings.Fields(shared.DefaultTokenScope),
		AMR:             federatedAMR,
		ACR:             jwtlib.ACRLevel1,
		// The session id lets an SP-initiated SAML logout end just this session (IDP-028).
		SessionID: sessionID,
	})
	if err != nil {
		return nil, apperror.NewInternal("id token generation failed", err)
	}

	// Same issuer as the access and ID tokens above: this authorization server.
	var refreshToken string
	if issueRefresh {
		refreshToken, err = idpGenerateRefreshTokenWithContext(ctx, sub, jwtlib.TokenIssuerPtr(client.Domain), *client.Identifier, realm)
		if err != nil {
			return nil, apperror.NewInternal("refresh token generation failed", err)
		}
	}

	var expiresIn int64 = shared.DefaultAccessTokenExpiresIn
	if policy.AccessTokenTTLSeconds > 0 {
		expiresIn = int64(policy.AccessTokenTTLSeconds)
	}
	resp := &LoginResponseDTO{
		AccessToken:  accessToken,
		IDToken:      idToken,
		RefreshToken: refreshToken,
		ExpiresIn:    expiresIn,
		TokenType:    "Bearer",
		IssuedAt:     time.Now().Unix(),
	}
	if sessionID != "" {
		resp.SessionID = &sessionID
	}
	return resp, nil
}

// federationTokenRealm maps this package's client projection onto jwtlib.TokenRealm.
func federationTokenRealm(client *Client) string {
	if client == nil {
		return ""
	}
	name := ""
	if client.Tenant != nil {
		name = client.Tenant.Name
	}
	return jwtlib.TokenRealm(name, client.TenantID)
}

func (s *federationService) resolveFederationSessionPolicy(ctx context.Context, client *Client) secpolicy.EffectiveSessionPolicy {
	if s.securitySettingRepo == nil || client == nil || client.TenantID <= 0 {
		policy, _ := secpolicy.ResolveEffectiveSessionPolicy(nil, nil, secpolicy.SecuritySettingClientOverrides{})
		return policy
	}
	ss, err := s.securitySettingRepo.FindByTenantID(ctx, client.TenantID)
	if err != nil || ss == nil {
		policy, _ := secpolicy.ResolveEffectiveSessionPolicy(nil, nil, secpolicy.SecuritySettingClientOverrides{})
		return policy
	}
	sessionConfig := jsonutil.JSONToMap(ss.SessionConfig)
	mfaConfig := jsonutil.JSONToMap(ss.MFAConfig)
	policy, err := secpolicy.ResolveEffectiveSessionPolicy(sessionConfig, mfaConfig, secpolicy.SecuritySettingClientOverrides{})
	if err != nil {
		policy, _ = secpolicy.ResolveEffectiveSessionPolicy(nil, nil, secpolicy.SecuritySettingClientOverrides{})
	}
	return policy
}

type policyAwareSessionService interface {
	EnforceConcurrentLimitWithPolicy(ctx context.Context, userUUID uuid.UUID, userID int64, policy secpolicy.EffectiveSessionPolicy) error
	CreateSessionWithPolicy(ctx context.Context, userID, tenantID int64, ipAddress, userAgent string, policy secpolicy.EffectiveSessionPolicy, attrs authn.SessionAttributes) (*authn.UserSession, error)
}
