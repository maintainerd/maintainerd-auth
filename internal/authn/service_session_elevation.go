package authn

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// SessionElevationService raises a browser session after a completed step-up
// (UIX-103). It is separate from SessionRecordService, whose readers and enders
// never write the session's authentication facts (ADR-0005, ARC-004 row 13).
type SessionElevationService interface {
	// ElevateSession sets the user's live session sessionUUID to acr and
	// authTime and adds amr to its recorded methods. A session that is
	// revoked or not the user's is left alone, without an error.
	ElevateSession(ctx context.Context, userID int64, sessionUUID uuid.UUID, acr string, authTime time.Time, amr []string) error
}

type sessionElevationService struct {
	sessionRepo UserSessionRepository
}

// NewSessionElevationService builds the session elevation service.
func NewSessionElevationService(sessionRepo UserSessionRepository) SessionElevationService {
	return &sessionElevationService{sessionRepo: sessionRepo}
}

func (s *sessionElevationService) ElevateSession(ctx context.Context, userID int64, sessionUUID uuid.UUID, acr string, authTime time.Time, amr []string) error {
	if sessionUUID == uuid.Nil {
		return nil
	}
	return s.sessionRepo.Elevate(ctx, userID, sessionUUID, acr, authTime, amr)
}
