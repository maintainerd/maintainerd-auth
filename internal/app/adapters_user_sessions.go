package app

import (
	"context"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/maintainerd/maintainerd-auth/internal/authn"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/maintainerd/maintainerd-auth/internal/user"
)

// sessionRevokerAdapter satisfies user.SessionRevoker over the authn session
// repository. It exists for WithTx: the repository returns its own concrete
// type, which cannot satisfy an interface method declared to return
// user.SessionRevoker, so the conversion happens here rather than widening
// either domain's contract.
type sessionRevokerAdapter struct {
	sessions authn.UserSessionRepository
}

func (a sessionRevokerAdapter) WithTx(tx *gorm.DB) user.SessionRevoker {
	return sessionRevokerAdapter{sessions: a.sessions.WithTx(tx)}
}

func (a sessionRevokerAdapter) RevokeAllByUserID(ctx context.Context, userID int64, reason string) error {
	return a.sessions.RevokeAllByUserID(ctx, userID, reason)
}

func (a sessionRevokerAdapter) RevokeAllExceptUUID(ctx context.Context, userID int64, keepSessionUUID uuid.UUID, reason string) error {
	return a.sessions.RevokeAllExceptUUID(ctx, userID, keepSessionUUID, reason)
}

// recoveryLoginAdapter satisfies user.RecoveryLoginIssuer over authn's login
// service. The user package cannot import authn (authn already depends on it),
// so the adapter lives here and copies the response into user's DTO.
type recoveryLoginAdapter struct {
	login authn.LoginService
}

func (a recoveryLoginAdapter) IssueRecoveryCodeSession(ctx context.Context, sub string, userID int64, clientID string) (*user.LoginResponseDTO, error) {
	r, err := a.login.IssueRecoveryCodeSession(ctx, sub, userID, clientID)
	if err != nil || r == nil {
		return nil, err
	}
	return &user.LoginResponseDTO{
		AccessToken:             r.AccessToken,
		IDToken:                 r.IDToken,
		RefreshToken:            r.RefreshToken,
		ExpiresIn:               r.ExpiresIn,
		TokenType:               r.TokenType,
		IssuedAt:                r.IssuedAt,
		RequirePasswordChange:   r.RequirePasswordChange,
		SessionID:               r.SessionID,
		CookieSecure:            r.CookieSecure,
		CookieHTTPOnly:          r.CookieHTTPOnly,
		CookieSameSite:          r.CookieSameSite,
		RefreshTokenMaxAge:      r.RefreshTokenMaxAge,
		AccessTokenCookieMaxAge: r.AccessTokenCookieMaxAge,
	}, nil
}

// userSessionBackedTokenRepo makes the user service's session-admin operations
// (list/revoke a user's active sessions) read and write the canonical
// user_sessions store — owned by authn — instead of the legacy user_tokens
// session rows, which are no longer written by the login flow (so the admin
// "Sessions" view was always empty). All non-session token methods delegate to
// the real user_tokens repository via the embedded interface.
type userSessionBackedTokenRepo struct {
	user.UserTokenRepository // token methods + WithTx delegate here
	sessions                 authn.UserSessionRepository
}

func newUserSessionBackedTokenRepo(
	tokens user.UserTokenRepository,
	sessions authn.UserSessionRepository,
) user.UserTokenRepository {
	return &userSessionBackedTokenRepo{UserTokenRepository: tokens, sessions: sessions}
}

// sessionToUserToken projects a canonical user_sessions row onto the UserToken
// shape the user service consumes for its admin session views.
func sessionToUserToken(s authn.UserSession) user.UserToken {
	expires := s.ExpiresAt
	lastActive := s.LastActiveAt
	idle := s.IdleTimeoutSeconds
	return user.UserToken{
		UserTokenUUID:      s.UserSessionUUID,
		UserID:             s.UserID,
		TokenType:          "session",
		UserAgent:          s.UserAgent,
		IPAddress:          s.IPAddress,
		IsRevoked:          s.RevokedAt != nil,
		ExpiresAt:          &expires,
		LastUsedAt:         &lastActive,
		IdleTimeoutSeconds: &idle,
		AbsoluteExpiresAt:  &expires,
		CreatedAt:          s.CreatedAt,
	}
}

func (r *userSessionBackedTokenRepo) FindActiveSessions(ctx context.Context, userID int64) ([]user.UserToken, error) {
	ss, err := r.sessions.FindActiveByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]user.UserToken, len(ss))
	for i := range ss {
		out[i] = sessionToUserToken(ss[i])
	}
	return out, nil
}

func (r *userSessionBackedTokenRepo) FindActiveSessionByUUID(ctx context.Context, userID int64, sessionUUID uuid.UUID) (*user.UserToken, error) {
	s, err := r.sessions.FindActiveByUUID(ctx, userID, sessionUUID)
	if err != nil || s == nil {
		return nil, err
	}
	t := sessionToUserToken(*s)
	return &t, nil
}

func (r *userSessionBackedTokenRepo) RevokeSessionByUUID(ctx context.Context, userID int64, sessionUUID uuid.UUID) error {
	return r.sessions.RevokeByUUID(ctx, userID, sessionUUID, shared.SessionRevokeAdmin)
}

func (r *userSessionBackedTokenRepo) RevokeAllSessionsByUserID(ctx context.Context, userID int64) error {
	return r.sessions.RevokeAllByUserID(ctx, userID, shared.SessionRevokeRoleChange)
}

// userSessionServiceAdapter is the authn session service seen through the user
// domain's SessionService port (account session listing and revocation).
type userSessionServiceAdapter struct {
	sessionService authn.SessionService
}

func newUserSessionServiceAdapter(sessionService authn.SessionService) user.SessionService {
	return &userSessionServiceAdapter{sessionService: sessionService}
}

func (a *userSessionServiceAdapter) ListSessions(ctx context.Context, userID int64) ([]*user.SessionDataResult, error) {
	sessions, err := a.sessionService.ListSessions(ctx, userID)
	if err != nil {
		return nil, err
	}
	result := make([]*user.SessionDataResult, len(sessions))
	for i, session := range sessions {
		result[i] = &user.SessionDataResult{
			SessionID:         session.SessionID,
			IPAddress:         session.IPAddress,
			UserAgent:         session.UserAgent,
			LastUsedAt:        session.LastActiveAt,
			ExpiresAt:         session.ExpiresAt,
			AbsoluteExpiresAt: session.ExpiresAt,
			CreatedAt:         session.CreatedAt,
		}
	}
	return result, nil
}

func (a *userSessionServiceAdapter) RevokeSession(ctx context.Context, userID int64, sessionUUID uuid.UUID) error {
	return a.sessionService.RevokeSession(ctx, userID, sessionUUID)
}

func (a *userSessionServiceAdapter) RevokeAllSessions(ctx context.Context, userID int64, reason string) error {
	return a.sessionService.RevokeAllSessions(ctx, userID, reason)
}

func (a *userSessionServiceAdapter) CreateSession(ctx context.Context, userID, tenantID int64, ipAddress, userAgent string) (*user.UserToken, error) {
	session, err := a.sessionService.CreateSession(ctx, userID, tenantID, ipAddress, userAgent)
	if err != nil || session == nil {
		return nil, err
	}
	return &user.UserToken{
		UserTokenUUID:      session.UserSessionUUID,
		UserID:             session.UserID,
		TokenType:          "user:session",
		ExpiresAt:          &session.ExpiresAt,
		IsRevoked:          false,
		IPAddress:          session.IPAddress,
		UserAgent:          session.UserAgent,
		LastUsedAt:         &session.LastActiveAt,
		IdleTimeoutSeconds: &session.IdleTimeoutSeconds,
		AbsoluteExpiresAt:  &session.ExpiresAt,
		CreatedAt:          session.CreatedAt,
	}, nil
}

func (a *userSessionServiceAdapter) EnforceConcurrentLimit(ctx context.Context, userUUID uuid.UUID, userID int64) error {
	return a.sessionService.EnforceConcurrentLimit(ctx, userUUID, userID)
}

func (a *userSessionServiceAdapter) ValidateAndTouch(ctx context.Context, sessionUUID uuid.UUID, userID int64) error {
	return a.sessionService.ValidateAndTouch(ctx, sessionUUID, userID)
}
