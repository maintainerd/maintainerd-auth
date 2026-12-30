package authn

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	platformjwt "github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/codes"
)

// logoutTokenClaims returns the claims of an access token signed by one of this
// server's current or retiring keys, or nil. Expiry and other time claims are
// deliberately not checked: logout must still work with an expired cookie.
func logoutTokenClaims(accessToken string) jwtlib.MapClaims {
	parser := jwtlib.NewParser(
		jwtlib.WithoutClaimsValidation(),
		jwtlib.WithValidMethods([]string{jwtlib.SigningMethodRS256.Alg(), jwtlib.SigningMethodPS256.Alg()}),
	)
	token, err := parser.Parse(accessToken, func(t *jwtlib.Token) (any, error) {
		if err := platformjwt.RefuseCritical(t); err != nil {
			return nil, err
		}
		kid, _ := t.Header["kid"].(string)
		for _, k := range platformjwt.GetAllPublicKeys() { // active key first
			if kid == "" || k.KID == kid {
				return k.PubKey, nil
			}
		}
		return nil, fmt.Errorf("unknown key ID: %q", kid)
	})
	if err != nil {
		return nil
	}
	claims, ok := token.Claims.(jwtlib.MapClaims)
	if !ok {
		return nil
	}
	if tokenType, _ := claims["token_type"].(string); !platformjwt.IsAccessTokenType(tokenType) {
		return nil
	}
	return claims
}

func (s *loginService) Logout(ctx context.Context, accessToken string) error {
	ctx, span := tracer.Start(ctx, "login.logout")
	defer span.End()

	if accessToken == "" || s.sessionService == nil {
		return nil
	}

	// The route is unauthenticated, so the cookie is caller-supplied: act on it
	// only if this server signed it. Unverified, any ID-token holder could end a
	// victim's session and write denylist/revocation rows of their choosing.
	claims := logoutTokenClaims(accessToken)
	if claims == nil {
		return nil
	}

	if err := s.revokeLogoutAccessToken(ctx, claims); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "access token revocation failed")
		return err
	}

	sub, ok := claims["sub"].(string)
	if !ok || sub == "" {
		return nil
	}

	// `sub` is a user_identities.sub, NOT users.user_uuid.
	//
	// For a built-in (system-IdP) identity it is an independently minted UUID; for
	// a federated identity it is the upstream provider's subject, which is often
	// not a UUID at all. This previously did uuid.Parse(sub) → FindByUUID(sub),
	// so it either bailed on the parse (every Google/Cognito user) or looked up a
	// user_uuid that never matches (every password user) — and returned nil having
	// revoked no session. Logout appeared to work only because the access token's
	// jti was denylisted above; the session row stayed live.
	//
	// FindBySubAndClientID is the same resolver the auth middleware uses, and it
	// also enforces that the identity is actually reachable from this client.
	clientID, _ := claims["client_id"].(string)
	user, err := s.userRepo.FindBySubAndClientID(ctx, sub, clientID)
	if err != nil || user == nil {
		return nil
	}

	// Revoke ONLY the session this token belongs to — never more.
	//
	// A logout is a per-session act. Console and identity share one browser, one
	// cookie domain and therefore one user_sessions row, so revoking it signs the
	// user out of both — which is the intent. A second browser or a phone holds a
	// DIFFERENT session and must be left alone; being silently signed out
	// somewhere else because you logged out here is alarming, not secure.
	// "Sign out everywhere" is the separate, explicit control for that
	// (DELETE /account/sessions), as is a password change or reset.
	//
	// This used to fall back to RevokeAllSessions when the token had no `sid`,
	// which is exactly that cross-browser sign-out — and OAuth-minted tokens
	// never carried a `sid`, so every console logout took the fallback. OAuth
	// tokens are now session-stamped at /authorize (see oauth.callerSessionUUID),
	// so the claim is present. When it is genuinely absent we revoke nothing: the
	// access token is already denylisted above, and guessing at a session by
	// nuking all of them is worse than doing nothing.
	sessionID, _ := claims["sid"].(string)
	sessionUUID, parseErr := uuid.Parse(sessionID)
	if parseErr != nil {
		span.SetStatus(codes.Ok, "no session bound to token; jti denylisted only")
		return nil
	}
	if err := s.sessionService.RevokeSession(ctx, user.UserID, sessionUUID); err != nil {
		// A session that is already gone is a successful logout, not an error —
		// double-submits and a console+identity pair both calling logout for the
		// same shared session are both normal.
		var notFound *apperror.NotFoundError
		if errors.As(err, &notFound) {
			span.SetStatus(codes.Ok, "session already revoked")
			return nil
		}
		span.RecordError(err)
		span.SetStatus(codes.Error, "session revoke failed")
		return err
	}

	span.SetStatus(codes.Ok, "")
	return nil
}

// revokeLogoutAccessToken revokes the logged-out access token in Postgres, the
// record the JTI checker trusts, and in the Redis denylist, its fast path
// (PLT-034). A Redis-only revocation came back to life after a Redis flush, so
// logout fails when Postgres cannot record it; a Redis error alone does not
// fail it once Postgres holds the row.
func (s *loginService) revokeLogoutAccessToken(ctx context.Context, claims jwtlib.MapClaims) error {
	denyErr := s.denylistLogoutJTI(ctx, claims)
	recorded, err := s.revokeLogoutJTI(ctx, claims)
	if err != nil {
		return err
	}
	if recorded && denyErr != nil {
		slog.WarnContext(ctx, "logout: jti denylist write failed; the revocation is held in Postgres", "error", denyErr)
		return nil
	}
	return denyErr
}

func (s *loginService) denylistLogoutJTI(ctx context.Context, claims jwtlib.MapClaims) error {
	if s.jtiDenylist == nil {
		return nil
	}

	jti, _ := claims["jti"].(string)
	if strings.TrimSpace(jti) == "" {
		return nil
	}

	ttl := jwtClaimTTL(claims["exp"])
	if ttl <= 0 {
		return nil
	}

	return s.jtiDenylist.DenyJTI(ctx, jti, ttl)
}

func jwtClaimTTL(expClaim any) time.Duration {
	var expUnix int64
	switch exp := expClaim.(type) {
	case float64:
		expUnix = int64(exp)
	case int64:
		expUnix = exp
	case int:
		expUnix = int64(exp)
	case json.Number:
		parsed, err := exp.Int64()
		if err != nil {
			return 0
		}
		expUnix = parsed
	default:
		return 0
	}
	return time.Until(time.Unix(expUnix, 0))
}

func jwtClaimExpiry(expClaim any) time.Time {
	var expUnix int64
	switch exp := expClaim.(type) {
	case float64:
		expUnix = int64(exp)
	case int64:
		expUnix = exp
	case int:
		expUnix = int64(exp)
	case json.Number:
		parsed, err := exp.Int64()
		if err != nil {
			return time.Time{}
		}
		expUnix = parsed
	default:
		return time.Time{}
	}
	return time.Unix(expUnix, 0)
}

// revokeLogoutJTI records the access token's revocation in Postgres. It
// reports false, and records nothing, when there is nothing to record: no
// revoker, no jti or exp, or a tenant claim that does not resolve.
func (s *loginService) revokeLogoutJTI(ctx context.Context, claims jwtlib.MapClaims) (bool, error) {
	if s.tokenRevoker == nil {
		return false, nil
	}
	jti, _ := claims["jti"].(string)
	if strings.TrimSpace(jti) == "" {
		return false, nil
	}
	expiresAt := jwtClaimExpiry(claims["exp"])
	if expiresAt.IsZero() {
		return false, nil
	}
	// The DB revocation row is tenant-scoped and FK-constrained to tenants, so it
	// needs the token's REAL tenant — not 0, which violated the foreign key on
	// every logout (SQLSTATE 23503). The tenant_id claim carries the tenant's
	// opaque UUID (RFC 9068 least-disclosure); resolve it to the internal PK.
	tenantUUID, _ := claims["tenant_id"].(string)
	tenantID := shared.TenantIDByUUIDString(ctx, tenantUUID)
	if tenantID == 0 {
		slog.WarnContext(ctx, "logout: token tenant does not resolve; the revocation is held in Redis only")
		return false, nil
	}
	if err := s.tokenRevoker.Revoke(ctx, tenantID, jti, "access_token", "logout", expiresAt, nil, nil); err != nil {
		return false, err
	}
	return true, nil
}
