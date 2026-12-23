package oauth

import (
	"context"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

// SessionParticipant is one (client, user, session) a browser session minted a
// code or a refresh token for.
type SessionParticipant struct {
	ClientID    int64     `gorm:"column:client_id"`
	UserID      int64     `gorm:"column:user_id"`
	SessionUUID uuid.UUID `gorm:"column:user_session_uuid"`
}

// SessionParticipantRepository lists the relying parties a session
// authenticated to: those holding a code or refresh token minted from it. It
// reads only oauth's own tables; which of those clients can be told is the
// client domain's answer. Sessions and users are keyed by the owner's key (the
// session uuid, the user id), so the reads carry no tenant.
type SessionParticipantRepository interface {
	// FindBySession lists the participants of one browser session.
	FindBySession(ctx context.Context, sessionUUID uuid.UUID) ([]SessionParticipant, error)
	// FindByUser lists the participants of every session of the user.
	FindByUser(ctx context.Context, userID int64) ([]SessionParticipant, error)
}

type sessionParticipantRepository struct {
	db *gorm.DB
}

// NewSessionParticipantRepository creates a SessionParticipantRepository.
func NewSessionParticipantRepository(db *gorm.DB) SessionParticipantRepository {
	return &sessionParticipantRepository{db: db}
}

// Each query is one session filter over both tables; UNION drops duplicates.
const (
	participantsBySessionQuery = `SELECT client_id, user_id, user_session_uuid FROM oauth_refresh_tokens WHERE user_session_uuid = ?
UNION
SELECT client_id, user_id, user_session_uuid FROM oauth_authorization_codes WHERE user_session_uuid = ?`
	participantsByUserQuery = `SELECT client_id, user_id, user_session_uuid FROM oauth_refresh_tokens WHERE user_id = ? AND user_session_uuid IS NOT NULL
UNION
SELECT client_id, user_id, user_session_uuid FROM oauth_authorization_codes WHERE user_id = ? AND user_session_uuid IS NOT NULL`
)

func (r *sessionParticipantRepository) FindBySession(ctx context.Context, sessionUUID uuid.UUID) ([]SessionParticipant, error) {
	return r.find(ctx, participantsBySessionQuery, sessionUUID)
}

func (r *sessionParticipantRepository) FindByUser(ctx context.Context, userID int64) ([]SessionParticipant, error) {
	return r.find(ctx, participantsByUserQuery, userID)
}

func (r *sessionParticipantRepository) find(ctx context.Context, query string, arg any) ([]SessionParticipant, error) {
	var out []SessionParticipant
	if err := database.Conn(ctx, r.db).Raw(query, arg, arg).Scan(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}
