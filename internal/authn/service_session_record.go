package authn

import (
	"context"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// SessionRecordService is what other domains read from, or end on, a
// user_sessions row (ADR-0005). Unlike SessionService it has no side effects:
// ending a row here revokes no refresh token, so the caller keeps that choice.
type SessionRecordService interface {
	// ResolveSessionAuthContext returns the unrevoked session's recorded
	// acr/amr/auth_time, or nil when there is no such session.
	ResolveSessionAuthContext(ctx context.Context, sessionUUID uuid.UUID) (*shared.SessionAuthContext, error)
	// EndSessions revokes the user's live session sessionUUID, or every live
	// session of the user when sessionUUID is nil.
	EndSessions(ctx context.Context, userID int64, sessionUUID *uuid.UUID, reason string) error
}

type sessionRecordService struct {
	sessionRepo UserSessionRepository
}

// NewSessionRecordService builds the session record service.
func NewSessionRecordService(sessionRepo UserSessionRepository) SessionRecordService {
	return &sessionRecordService{sessionRepo: sessionRepo}
}

func (s *sessionRecordService) ResolveSessionAuthContext(ctx context.Context, sessionUUID uuid.UUID) (*shared.SessionAuthContext, error) {
	if sessionUUID == uuid.Nil {
		return nil, nil
	}
	// The session uuid is globally unique, so the read needs no tenant.
	session, err := s.sessionRepo.FindByUUID(ctx, sessionUUID)
	if err != nil || session == nil || session.IsRevoked() {
		return nil, err
	}
	return &shared.SessionAuthContext{
		ACR:      session.ACR,
		AMR:      []string(session.AMR),
		AuthTime: session.AuthTime,
	}, nil
}

func (s *sessionRecordService) EndSessions(ctx context.Context, userID int64, sessionUUID *uuid.UUID, reason string) error {
	if sessionUUID == nil {
		return s.sessionRepo.RevokeAllByUserID(ctx, userID, reason)
	}
	// Only a live session is revoked, so an earlier revocation keeps its time
	// and reason (as SessionService.RevokeSession does).
	session, err := s.sessionRepo.FindActiveByUUID(ctx, userID, *sessionUUID)
	if err != nil || session == nil {
		return err
	}
	return s.sessionRepo.RevokeByUUID(ctx, userID, *sessionUUID, reason)
}
