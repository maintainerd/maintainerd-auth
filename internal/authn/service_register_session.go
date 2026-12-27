package authn

import (
	"context"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
)

// generateTokenResponse signs a new user in: the session and tokens of a
// completed registration.
func (s *registerService) generateTokenResponse(ctx context.Context, sub string, user *User, client *Client) (*RegisterResponseDTO, error) {
	client, sub, err := browserSession(ctx, s.clientRepo, s.userIdentityRepo, user, client, sub)
	if err != nil {
		return nil, err
	}
	policy := resolveEffectiveSessionPolicy(ctx, s.securitySettingRepo, client)
	tokenPolicy := resolveEffectiveTokenPolicy(ctx, s.securitySettingRepo, client)

	// Registration signs the user in, so it must create a session exactly like
	// login and SMS login do. It previously passed an empty session id and
	// created no user_sessions row at all, which quietly exempted every
	// registered user from the entire session layer: they never appeared in
	// /account/sessions, SessionValidationMiddleware skipped them (so no idle
	// timeout and no absolute lifetime), the concurrent-session limit did not
	// apply, and logout had no session to revoke. Their refresh token was also
	// unbound, so it survived every revocation control.
	var sessionID string
	if s.sessionService != nil {
		if err := enforceConcurrentLimitWithPolicy(ctx, s.sessionService, user.UserUUID, user.UserID, policy); err != nil {
			return nil, err
		}
		attrs := SessionAttributes{
			AMR:                []string{jwt.AMRPassword},
			ACR:                jwt.ACRLevel1,
			IdentityProviderID: connectedSystemIdentityProviderID(client),
		}
		if client != nil && client.ClientID > 0 {
			cid := client.ClientID
			attrs.ClientID = &cid
		}
		sess, err := createSessionWithPolicy(ctx, s.sessionService, user.UserID, clientTenantID(client), middleware.ClientIPFromContext(ctx), middleware.UserAgentFromContext(ctx), policy, attrs)
		if err != nil {
			return nil, err
		}
		sessionID = sess.UserSessionUUID.String()
	}

	authCtx := tokenAuthContextWithPolicy([]string{jwt.AMRPassword}, jwt.ACRLevel1, sessionID, policy, tokenPolicy)
	authCtx.Roles = s.userRepo
	accessToken, idToken, refreshToken, err := generateTokenSetWithAuthContext(ctx, s.minter, sub, user, client, authCtx)
	if err != nil {
		return nil, err
	}
	resp := buildRegisterTokenResponse(accessToken, idToken, refreshToken, time.Now().Unix())
	applyRegisterCookiePolicy(resp, policy)
	if policy.AccessTokenTTLSeconds > 0 {
		resp.ExpiresIn = int64(policy.AccessTokenTTLSeconds)
	}
	// Mirror login: the client needs the session id it was just given.
	if sessionID != "" {
		resp.SessionID = &sessionID
	}
	return resp, nil
}
