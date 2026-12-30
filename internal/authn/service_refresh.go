package authn

import (
	"bytes"
	"context"
	"encoding/gob"
	"errors"
	"log/slog"
	"strings"
	"time"

	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/cache"
	"github.com/maintainerd/maintainerd-auth/internal/platform/clock"
	platformjwt "github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/codes"
)

// RefreshToken exchanges a valid refresh token (issued by the login flow) for a
// fresh token set — a new access token, id token, and a rotated refresh token.
//
// It is session-aware: when the caller supplies the session id (via the
// X-Session-ID header or the sid claim of the access_token cookie) the existing
// server-side session is validated and reused, so the session's idle and
// absolute-lifetime limits keep applying across refreshes. When no session id is
// supplied a new session is created, mirroring the login flow.
//
// The consumed refresh token's JTI is added to the denylist so it cannot be
// replayed — refresh tokens are single-use (rotation).
func (s *loginService) RefreshToken(ctx context.Context, refreshToken string, sessionID string) (*LoginResponseDTO, error) {
	ctx, span := tracer.Start(ctx, "login.refresh_token")
	defer span.End()

	if strings.TrimSpace(refreshToken) == "" {
		return nil, apperror.NewUnauthorized("refresh token is required")
	}

	// Reuse detection MUST run before the shared validator.
	//
	// A consumed refresh token is recorded in the refresh-scoped `rtused:` key,
	// and rotation is what makes replay detectable. If the shared validator ran
	// first it would reject a replayed token as merely "invalid" — which is what
	// used to happen, because the consumed jti was also written to the generic
	// access-token denylist. That short-circuit made the family-revocation branch
	// below unreachable: a stolen sibling token stayed valid after a replay was
	// observed, contrary to RFC 6819 §5.2.1.1 / OAuth 2.1 §6.1.
	//
	// Claims are read unverified here purely to look up the jti/family; the
	// signature is still verified immediately afterwards, before anything is
	// issued.
	if replay, err := s.rejectRefreshReuse(ctx, refreshToken); err != nil {
		span.SetStatus(codes.Error, "refresh token reuse")
		return nil, err
	} else if replay != nil {
		// Idempotent rotation: a duplicate of a just-consumed token, presented inside
		// the overlap window, gets back the exact set the original rotation minted, so
		// racing tabs / retries stay signed in (RFC 9700 §4.14.2).
		span.SetStatus(codes.Ok, "idempotent refresh replay")
		return replay, nil
	}

	// Validate signature, expiry, and denylist via the shared validator.
	claims, err := platformjwt.ValidateTokenWithContext(ctx, refreshToken)
	if errors.Is(err, platformjwt.ErrRevocationUnknown) {
		// Not the token's fault: the handler keeps the cookies on a 5xx.
		span.SetStatus(codes.Error, "revocation check failed")
		return nil, apperror.NewInternal("refresh token could not be checked", err)
	}
	if err != nil {
		span.SetStatus(codes.Error, "invalid refresh token")
		return nil, apperror.NewUnauthorized("invalid or expired refresh token")
	}

	// Reject access/id tokens presented at the refresh endpoint.
	if tt, _ := claims["token_type"].(string); tt != "refresh_token" {
		return nil, apperror.NewUnauthorized("provided token is not a refresh token")
	}

	sub, _ := claims["sub"].(string)
	clientIdentifier, _ := claims["client_id"].(string)
	if sub == "" || clientIdentifier == "" {
		return nil, apperror.NewUnauthorized("refresh token is missing required claims")
	}

	// Resolve the user behind the refresh token. sub is the user-identity sub and
	// clientIdentifier is the client's identifier — the same pair the token was
	// minted from.
	user, err := s.userRepo.FindBySubAndClientID(ctx, sub, clientIdentifier)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "user lookup failed")
		return nil, err
	}
	if user == nil {
		return nil, apperror.NewUnauthorized("user not found for refresh token")
	}
	// A refresh is the one moment a disabled account would otherwise be handed a
	// brand-new access token, extending its reach well past the deactivation.
	if user.Status != "" && user.Status != shared.StatusActive {
		span.SetStatus(codes.Error, "user is not active")
		return nil, apperror.NewUnauthorized("this account is no longer active")
	}

	// Resolve the client so the new token set carries the correct issuer/audience.
	//
	// Identify by client identifier ALONE. clients.identifier is globally unique
	// (see migration 019: "an OAuth client_id is resolved without a tenant
	// predicate"), so the provider join adds no identification — it only adds a
	// way to fail. It did: provider_id is a realm value, not an
	// identity_providers.identifier, so the join matched nothing and refresh
	// broke permanently after the first rotation.
	client, err := s.clientRepo.FindByClientIDAndIdentityProvider(ctx, clientIdentifier, "")
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "client lookup failed")
		return nil, err
	}
	if client == nil {
		return nil, apperror.NewUnauthorized("client not found for refresh token")
	}
	// Same rule as every interactive entry point: a disabled client's sessions
	// must not keep minting tokens.
	if client.Status != shared.StatusActive {
		span.SetStatus(codes.Error, "client is not active")
		return nil, apperror.NewUnauthorized("client is not active")
	}

	// Resolve session policy before any mutate operations so we can conditionally
	// skip reuse detection and denylisting when token rotation is disabled.
	policy := resolveEffectiveSessionPolicy(ctx, s.securitySettingRepo, client)
	tokenPolicy := resolveEffectiveTokenPolicy(ctx, s.securitySettingRepo, client)

	// The session comes from the SIGNED refresh token, not the caller.
	//
	// The transport-supplied value (X-Session-ID header, or the sid read out of
	// an unverified — possibly expired — access-token cookie) is only a fallback
	// for tokens minted before refresh tokens carried `sid`. Preferring the
	// signed claim means the caller cannot choose which session to attach to.
	boundSessionID, _ := claims["sid"].(string)
	if strings.TrimSpace(boundSessionID) == "" {
		boundSessionID = sessionID
	}

	resolvedSessionID, err := s.resolveRefreshSession(ctx, user, clientTenantID(client), boundSessionID, policy)
	if err != nil {
		span.SetStatus(codes.Error, "session resolution failed")
		return nil, err
	}

	familyID, _ := claims["rfid"].(string)

	acr, _ := claims["acr"].(string)
	if acr == "" {
		acr = platformjwt.ACRLevel1
	}
	amr, _ := claims["amr"].([]any)
	amrValues := make([]string, 0, len(amr))
	for _, v := range amr {
		if s, ok := v.(string); ok {
			amrValues = append(amrValues, s)
		}
	}
	if len(amrValues) == 0 {
		amrValues = []string{platformjwt.AMRPassword}
	}

	authCtx := tokenAuthContextWithPolicyAndRefreshFamily(amrValues, acr, resolvedSessionID, policy, tokenPolicy, familyID)
	authCtx.Roles = s.userRepo
	// A refresh is not an authentication: keep the original auth_time so step-up
	// freshness and the ID token's auth_time are not reset by rotation. A token
	// minted before auth_time existed carries none, so the gates re-challenge.
	authCtx.AuthTime = time.Time{}
	if authTime, ok := claims["auth_time"].(float64); ok && authTime > 0 {
		authCtx.AuthTime = time.Unix(int64(authTime), 0)
	}
	accessToken, idToken, newRefreshToken, err := generateTokenSetWithAuthContext(ctx, s.minter, sub, user, client, authCtx)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "token generation failed")
		return nil, err
	}

	resp := buildLoginTokenResponse(accessToken, idToken, newRefreshToken, clock.Now(s.clock).Unix())
	applyLoginCookiePolicy(resp, policy)
	if policy.AccessTokenTTLSeconds > 0 {
		resp.ExpiresIn = int64(policy.AccessTokenTTLSeconds)
	}
	resp.RequirePasswordChange = user.ForcePasswordChange
	if resolvedSessionID != "" {
		resp.SessionID = &resolvedSessionID
	}

	// Single-use rotation: deny the consumed refresh token so it cannot be replayed,
	// and cache this exact set for the overlap window so an in-window duplicate is
	// answered idempotently (above) instead of revoking the family. Skipped when
	// rotation is disabled — the token then remains reusable by design.
	if policy.RotateRefreshTokens {
		first, err := s.consumeRefreshToken(ctx, claims, policy)
		if err != nil {
			span.SetStatus(codes.Error, "refresh token could not be consumed")
			return nil, apperror.NewInternal("refresh token could not be consumed", err)
		}
		if !first {
			// Another request spent the token after this one read it as unused. The
			// set minted above is dropped: handing it out too would leave two live
			// branches of the family, one of them a thief's, with nothing to notice.
			replay, err := s.rejectRefreshReuse(ctx, refreshToken)
			if err == nil && replay == nil {
				err = apperror.NewUnauthorized("refresh token has already been used")
			}
			return replay, err
		}
		s.cacheRefreshReplay(ctx, claims, resp, policy)
	}

	span.SetStatus(codes.Ok, "")
	return resp, nil
}

// cacheRefreshReplay stores the minted token set keyed by the CONSUMED token's JTI
// for the rotation-overlap window, enabling idempotent replay. Best-effort.
func (s *loginService) cacheRefreshReplay(ctx context.Context, consumedClaims jwtlib.MapClaims, resp *LoginResponseDTO, policy secpolicy.EffectiveSessionPolicy) {
	if resp == nil || policy.RefreshTokenReuseIntervalSeconds <= 0 {
		return
	}
	store, ok := s.jtiDenylist.(cache.RefreshReplayStore)
	if !ok {
		return
	}
	jti, _ := consumedClaims["jti"].(string)
	if strings.TrimSpace(jti) == "" {
		return
	}
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(resp); err != nil {
		slog.ErrorContext(ctx, "refresh rotation: failed to encode idempotent replay", "jti", logSafe(jti), "error", err)
		return
	}
	_ = store.StoreRefreshReplay(ctx, jti, buf.Bytes(), time.Duration(policy.RefreshTokenReuseIntervalSeconds)*time.Second)
}

// fetchRefreshReplay returns the cached token set for a consumed JTI while it is
// still inside the overlap window, or nil if none is cached / the backend can't
// store replays.
func (s *loginService) fetchRefreshReplay(ctx context.Context, jti string) *LoginResponseDTO {
	store, ok := s.jtiDenylist.(cache.RefreshReplayStore)
	if !ok {
		return nil
	}
	payload, found, err := store.GetRefreshReplay(ctx, jti)
	if err != nil || !found || len(payload) == 0 {
		return nil
	}
	var resp LoginResponseDTO
	if err := gob.NewDecoder(bytes.NewReader(payload)).Decode(&resp); err != nil { // #nosec G709 -- written by this server to its own Redis, never by a client
		slog.ErrorContext(ctx, "refresh rotation: failed to decode idempotent replay", "jti", logSafe(jti), "error", err)
		return nil
	}
	return &resp
}

// resolveRefreshSession reuses the caller's session when a valid session id is
// supplied (preserving idle/absolute limits), otherwise creates a new one. It
// returns the empty string when no session service is configured.
func (s *loginService) resolveRefreshSession(ctx context.Context, user *User, tenantID int64, sessionID string, policy secpolicy.EffectiveSessionPolicy) (string, error) {
	if s.sessionService == nil {
		return "", nil
	}

	// A refresh NEVER establishes a session.
	//
	// It used to: with no session id supplied it created a fresh one. That made
	// every session-revoking control ineffective against a stolen refresh token —
	// after "sign out everywhere" or a password reset the thief simply omitted
	// the access-token cookie and was issued a brand-new session, with acr
	// silently reset to 1. The refresh token now carries `sid` (see
	// jwt.RefreshTokenOptions), so a token that presents no session is either
	// pre-dating that change or forged; both must re-authenticate.
	if strings.TrimSpace(sessionID) == "" {
		return "", apperror.NewUnauthorized("refresh token is not bound to a session")
	}

	sessionUUID, err := uuid.Parse(sessionID)
	if err != nil {
		return "", apperror.NewUnauthorized("invalid session id")
	}
	if err := s.sessionService.ValidateAndTouch(ctx, sessionUUID, user.UserID); err != nil {
		// Session revoked or past its idle/absolute limit — require re-login. A
		// failed lookup is neither: the handler keeps the cookies on a 5xx.
		return "", apperror.OnMiss(err, apperror.NewUnauthorized("session is no longer valid"))
	}
	return sessionID, nil
}

// consumeRefreshToken marks the refresh token spent for its remaining lifetime
// and reports whether this request was the one that spent it.
func (s *loginService) consumeRefreshToken(ctx context.Context, claims jwtlib.MapClaims, policy secpolicy.EffectiveSessionPolicy) (bool, error) {
	jti, _ := claims["jti"].(string)
	ttl := jwtClaimTTL(claims["exp"])
	if s.jtiDenylist == nil || strings.TrimSpace(jti) == "" || ttl <= 0 {
		return true, nil
	}
	// Deliberately NOT the bare jti: that namespace is the generic access-token
	// denylist consulted by ValidateTokenWithContext, and writing to it made a
	// replayed refresh token fail validation before reuse detection could run.
	// The refresh-scoped key below is the one rejectRefreshReuse reads.
	//
	// The overlap window opens first, so a duplicate that already sees the token
	// as spent also sees that its set is on the way.
	if policy.RefreshTokenReuseIntervalSeconds > 0 {
		_ = s.jtiDenylist.DenyJTI(ctx, refreshGraceKey(jti), time.Duration(policy.RefreshTokenReuseIntervalSeconds)*time.Second)
	}
	return s.jtiDenylist.ClaimJTI(ctx, refreshUsedKey(jti), ttl)
}

// refreshReplayWait is how long a duplicate waits for the set that the request
// ahead of it is about to store.
const refreshReplayWait = 2 * time.Second

// awaitRefreshReplay returns the set minted when jti was spent, waiting for it
// while its overlap window is open, or nil.
func (s *loginService) awaitRefreshReplay(ctx context.Context, jti string) *LoginResponseDTO {
	for deadline := time.Now().Add(refreshReplayWait); ; time.Sleep(20 * time.Millisecond) {
		if replay := s.fetchRefreshReplay(ctx, jti); replay != nil {
			return replay
		}
		if open, err := s.jtiDenylist.IsJTIDenied(ctx, refreshGraceKey(jti)); err != nil || !open || time.Now().After(deadline) {
			return nil
		}
	}
}

// rejectRefreshReuse enforces single-use refresh-token rotation with an idempotent
// overlap window (RFC 9700 §4.14.2). It returns:
//
//   - (nil, err) when the family was already revoked, or when a consumed token is
//     replayed OUTSIDE the overlap window — genuine reuse, so the family is revoked;
//   - (cachedResponse, nil) when a consumed token is presented again INSIDE the
//     window and the set its rotation minted is still cached — the benign
//     concurrency case (two tabs, a retry, parallel requests racing on the shared
//     cookie), answered idempotently so the caller returns it verbatim;
//   - (nil, nil) when the token has not been consumed and the caller should proceed.
//
// Returning the SAME set on an in-window duplicate (rather than minting an
// independent one) means a stolen token replayed inside the window cannot fork a
// separate, undetectable session; reuse AFTER the window still revokes the family.
func (s *loginService) rejectRefreshReuse(ctx context.Context, refreshToken string) (*LoginResponseDTO, error) {
	if s.jtiDenylist == nil {
		return nil, nil
	}
	claims := unverifiedRefreshClaims(refreshToken)
	if len(claims) == 0 {
		return nil, nil
	}
	jti, _ := claims["jti"].(string)
	familyID, _ := claims["rfid"].(string)
	if familyID != "" {
		if denied, _ := s.jtiDenylist.IsJTIDenied(ctx, refreshFamilyKey(familyID)); denied {
			return nil, apperror.NewUnauthorized("refresh token family has been revoked")
		}
	}
	if strings.TrimSpace(jti) == "" {
		return nil, nil
	}
	used, _ := s.jtiDenylist.IsJTIDenied(ctx, refreshUsedKey(jti))
	if !used {
		used, _ = s.jtiDenylist.IsJTIDenied(ctx, jti)
	}
	if !used {
		return nil, nil
	}

	// Consumed. If the set its rotation minted is still cached, we are inside the
	// overlap window: this is a benign concurrent retry — answer idempotently with
	// that exact set so the client keeps one valid session.
	if replay := s.awaitRefreshReplay(ctx, jti); replay != nil {
		return replay, nil
	}

	// No cached set → the token was consumed OUTSIDE the overlap window (or replay
	// storage is unavailable). Treat as compromise and revoke the entire token family
	// (RFC 6819 §5.2.1.1 / OAuth 2.1 §6.1).
	if familyID != "" {
		ttl := jwtClaimTTL(claims["exp"])
		if ttl <= 0 {
			ttl = platformjwt.RefreshTokenTTL
		}
		_ = s.jtiDenylist.DenyJTI(ctx, refreshFamilyKey(familyID), ttl)
		security.LogSecurityEvent(ctx, security.SecurityEvent{
			EventType: "refresh_token_reuse",
			UserID:    middleware.StringClaim(claims, "sub"),
			ClientID:  middleware.StringClaim(claims, "client_id"),
			ClientIP:  middleware.ClientIPFromContext(ctx),
			UserAgent: middleware.UserAgentFromContext(ctx),
			Timestamp: clock.Now(s.clock),
			Details:   "Refresh token reuse detected outside the rotation overlap window; token family revoked",
			Severity:  "HIGH",
		})
	}
	return nil, apperror.NewUnauthorized("refresh token reuse detected")
}

func unverifiedRefreshClaims(tokenString string) jwtlib.MapClaims {
	token, _, err := jwtlib.NewParser().ParseUnverified(tokenString, jwtlib.MapClaims{})
	if err != nil {
		return nil
	}
	claims, ok := token.Claims.(jwtlib.MapClaims)
	if !ok {
		return nil
	}
	return claims
}

// logSafe strips CR/LF from a value that may originate from an UNVERIFIED token
// (e.g. a jti read before signature validation) so it cannot forge or split log
// lines (CWE-117 / go/log-injection).
func logSafe(s string) string {
	s = strings.ReplaceAll(s, "\n", "")
	s = strings.ReplaceAll(s, "\r", "")
	return s
}

func refreshUsedKey(jti string) string { return "rtused:" + strings.TrimSpace(jti) }

func refreshGraceKey(jti string) string { return "rtgrace:" + strings.TrimSpace(jti) }

func refreshFamilyKey(familyID string) string { return "rtfam:" + strings.TrimSpace(familyID) }

// sessionIDFromAccessToken extracts the sid claim from a (typically expired)
// access token without verifying its signature or expiry. This lets
// cookie-based clients preserve session continuity on refresh without sending
// an explicit X-Session-ID header.
func sessionIDFromAccessToken(accessToken string) string {
	if strings.TrimSpace(accessToken) == "" {
		return ""
	}
	token, _, err := jwtlib.NewParser().ParseUnverified(accessToken, jwtlib.MapClaims{})
	if err != nil {
		return ""
	}
	claims, ok := token.Claims.(jwtlib.MapClaims)
	if !ok {
		return ""
	}
	sid, _ := claims["sid"].(string)
	return sid
}
