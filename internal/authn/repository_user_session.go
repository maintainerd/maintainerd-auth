package authn

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

type UserSessionRepository interface {
	// FindByUUID finds a session by its globally unique uuid, revoked or not;
	// nil when there is none (BaseRepository).
	FindByUUID(ctx context.Context, sessionUUID any, preloads ...string) (*UserSession, error)
	FindActiveByUserID(ctx context.Context, userID int64) ([]UserSession, error)
	FindActiveByUUID(ctx context.Context, userID int64, sessionUUID uuid.UUID) (*UserSession, error)
	CountActive(ctx context.Context, userID int64) (int64, error)
	Create(ctx context.Context, session *UserSession) error
	Touch(ctx context.Context, sessionID int64, now time.Time) error
	RevokeByUUID(ctx context.Context, userID int64, sessionUUID uuid.UUID, reason string) error
	RevokeAllByUserID(ctx context.Context, userID int64, reason string) error
	// EraseByUserID scrubs the network data (IP address, user agent) of every
	// session of the user, revoked ones included, and revokes the live ones
	// with reason; an earlier revocation keeps its time and reason.
	EraseByUserID(ctx context.Context, userID int64, reason string) error
	// RevokeAllExceptUUID revokes every active session for the user except the
	// one given. Used by self-service password change, where revoking the
	// caller's own session would log them out for doing the right thing.
	RevokeAllExceptUUID(ctx context.Context, userID int64, keepSessionUUID uuid.UUID, reason string) error
	DeleteExpired(ctx context.Context) (int64, error)
	// Elevate records a completed step-up on the user's live session: acr, a
	// fresh auth_time, and the session's amr with amr added (distinct).
	Elevate(ctx context.Context, userID int64, sessionUUID uuid.UUID, acr string, authTime time.Time, amr []string) error
	// FindLiveBrokered lists the tenant's live sessions brokered through the
	// identity provider: those recording the upstream session idpSessionID
	// when it is set, otherwise every one of userID's.
	FindLiveBrokered(ctx context.Context, tenantID, identityProviderID int64, idpSessionID string, userID int64) ([]UserSession, error)
}

type userSessionRepository struct {
	*BaseRepository[UserSession]
}

func NewUserSessionRepository(db *gorm.DB) UserSessionRepository {
	return &userSessionRepository{
		BaseRepository: database.NewBaseRepository[UserSession](db, "user_session_uuid", "user_session_id"),
	}
}

func (r *userSessionRepository) FindActiveByUserID(ctx context.Context, userID int64) ([]UserSession, error) {
	var sessions []UserSession
	err := r.Conn(ctx).
		Where("user_id = ? AND revoked_at IS NULL AND expires_at > ?", userID, time.Now()).
		Order("created_at DESC").
		Find(&sessions).Error
	return sessions, err
}

func (r *userSessionRepository) FindActiveByUUID(ctx context.Context, userID int64, sessionUUID uuid.UUID) (*UserSession, error) {
	var session UserSession
	err := r.Conn(ctx).
		Where("user_session_uuid = ? AND user_id = ? AND revoked_at IS NULL", sessionUUID, userID).
		First(&session).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &session, nil
}

func (r *userSessionRepository) CountActive(ctx context.Context, userID int64) (int64, error) {
	var count int64
	err := r.Conn(ctx).Model(&UserSession{}).
		Where("user_id = ? AND revoked_at IS NULL AND expires_at > ?", userID, time.Now()).
		Count(&count).Error
	return count, err
}

func (r *userSessionRepository) Create(ctx context.Context, session *UserSession) error {
	return r.Conn(ctx).Create(session).Error
}

func (r *userSessionRepository) Touch(ctx context.Context, sessionID int64, now time.Time) error {
	return r.Conn(ctx).Model(&UserSession{}).
		Where("user_session_id = ?", sessionID).
		Update("last_active_at", now).Error
}

func (r *userSessionRepository) RevokeByUUID(ctx context.Context, userID int64, sessionUUID uuid.UUID, reason string) error {
	now := time.Now()
	return r.Conn(ctx).Model(&UserSession{}).
		Where("user_session_uuid = ? AND user_id = ?", sessionUUID, userID).
		Updates(map[string]interface{}{
			"revoked_at":     &now,
			"revoked_reason": &reason,
		}).Error
}

func (r *userSessionRepository) Elevate(ctx context.Context, userID int64, sessionUUID uuid.UUID, acr string, authTime time.Time, amr []string) error {
	return r.Conn(ctx).Exec(
		`UPDATE user_sessions SET acr = ?, auth_time = ?,
		   amr = ARRAY(SELECT DISTINCT unnest(amr || ?::text[]))
		 WHERE user_session_uuid = ? AND user_id = ? AND revoked_at IS NULL`,
		acr, authTime, pq.StringArray(amr), sessionUUID, userID,
	).Error
}

func (r *userSessionRepository) RevokeAllByUserID(ctx context.Context, userID int64, reason string) error {
	now := time.Now()
	return r.Conn(ctx).Model(&UserSession{}).
		Where("user_id = ? AND revoked_at IS NULL", userID).
		Updates(map[string]interface{}{
			"revoked_at":     &now,
			"revoked_reason": &reason,
		}).Error
}

func (r *userSessionRepository) EraseByUserID(ctx context.Context, userID int64, reason string) error {
	return r.Conn(ctx).Model(&UserSession{}).
		Where("user_id = ?", userID).
		Updates(map[string]interface{}{
			"ip_address":     nil,
			"user_agent":     nil,
			"revoked_at":     gorm.Expr("COALESCE(revoked_at, now())"),
			"revoked_reason": gorm.Expr("COALESCE(revoked_reason, ?)", reason),
		}).Error
}

func (r *userSessionRepository) RevokeAllExceptUUID(ctx context.Context, userID int64, keepSessionUUID uuid.UUID, reason string) error {
	now := time.Now()
	return r.Conn(ctx).Model(&UserSession{}).
		Where("user_id = ? AND revoked_at IS NULL AND user_session_uuid <> ?", userID, keepSessionUUID).
		Updates(map[string]interface{}{
			"revoked_at":     &now,
			"revoked_reason": &reason,
		}).Error
}

func (r *userSessionRepository) FindLiveBrokered(ctx context.Context, tenantID, identityProviderID int64, idpSessionID string, userID int64) ([]UserSession, error) {
	query := r.Conn(ctx).Model(&UserSession{}).Select("user_id, user_session_uuid").
		Scopes(database.TenantScope(tenantID)).
		Where("identity_provider_id = ? AND revoked_at IS NULL", identityProviderID)
	if idpSessionID != "" {
		query = query.Where("idp_session_id = ?", idpSessionID)
	} else {
		query = query.Where("user_id = ?", userID)
	}
	var sessions []UserSession
	err := query.Find(&sessions).Error
	return sessions, err
}

func (r *userSessionRepository) DeleteExpired(ctx context.Context) (int64, error) {
	// Two index-backed batched deletes instead of one unbounded OR (DAT-008).
	now := time.Now()
	expired, err := database.DeleteInBatches(r.Conn(ctx), &UserSession{}, "user_session_id", database.CleanupBatchSize,
		"expires_at < ?", now)
	if err != nil {
		return expired, err
	}
	revoked, err := database.DeleteInBatches(r.Conn(ctx), &UserSession{}, "user_session_id", database.CleanupBatchSize,
		"revoked_at IS NOT NULL AND revoked_at < ?", now.AddDate(0, 0, -30))
	return expired + revoked, err
}
