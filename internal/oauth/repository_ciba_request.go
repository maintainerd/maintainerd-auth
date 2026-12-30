package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

// OAuthCIBARequestRepository defines data access operations for
// Client-Initiated Backchannel Authentication requests.
type OAuthCIBARequestRepository interface {
	BaseRepositoryMethods[OAuthCIBARequest]
	FindByAuthReqIDHash(ctx context.Context, hash string) (*OAuthCIBARequest, error)
	UpdateStatus(ctx context.Context, id int64, status string) error
	// ConsumeApproved atomically spends an approved request so its auth_req_id
	// cannot mint a second token.
	ConsumeApproved(ctx context.Context, id int64) error
	UpdateApproval(ctx context.Context, id int64, userID int64) error
	UpdateApprovalContext(ctx context.Context, id int64, userID int64, acr string, amr []string) error
	UpdateLastPollAt(ctx context.Context, id int64) error
	// CountUnanswered counts the requests sent to a user in a tenant since a
	// time that the user has not approved.
	CountUnanswered(ctx context.Context, tenantID, userID int64, since time.Time) (int64, error)
	MarkNotificationSent(ctx context.Context, id int64) error
	DeleteExpired(ctx context.Context, before time.Time) (int64, error)
}

type oauthCIBARequestRepository struct {
	*BaseRepository[OAuthCIBARequest]
}

// NewOAuthCIBARequestRepository creates a new OAuthCIBARequestRepository.
func NewOAuthCIBARequestRepository(db *gorm.DB) OAuthCIBARequestRepository {
	return &oauthCIBARequestRepository{
		BaseRepository: database.NewBaseRepository[OAuthCIBARequest](db, "oauth_ciba_request_uuid", "oauth_ciba_request_id"),
	}
}

// FindByAuthReqIDHash looks up a CIBA request by the SHA-256 hash of the
// auth_req_id. Returns nil, nil when not found.
func (r *oauthCIBARequestRepository) FindByAuthReqIDHash(ctx context.Context, hash string) (*OAuthCIBARequest, error) {
	var req OAuthCIBARequest
	err := r.Conn(ctx).
		Preload("Client").
		Preload("Client.Tenant").
		Where("auth_req_id_hash = ?", hash).
		First(&req).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &req, nil
}

// UpdateStatus moves a still-pending CIBA request to status (denied, expired).
// Returns apperror.Conflict when it is no longer pending (DAT-005).
func (r *oauthCIBARequestRepository) UpdateStatus(ctx context.Context, id int64, status string) error {
	result := r.Conn(ctx).Model(&OAuthCIBARequest{}).
		Where("oauth_ciba_request_id = ? AND status = ?", id, CIBAStatusPending).
		Update("status", status)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return apperror.NewConflict("CIBA request is no longer pending")
	}
	return nil
}

// ConsumeApproved atomically transitions an approved CIBA request out of the
// redeemable state. Returns apperror.Conflict when a concurrent poll already
// spent it.
//
// The terminal status is 'expired' rather than 'consumed' because
// chk_oauth_ciba_requests_status (067_create_oauth_ciba_requests_table.go) only admits
// pending/approved/denied/expired; 'expired' is the one value in that set that
// means "no longer redeemable", and ExchangeToken already maps it to the RFC's
// expired_token response.
func (r *oauthCIBARequestRepository) ConsumeApproved(ctx context.Context, id int64) error {
	result := r.Conn(ctx).Model(&OAuthCIBARequest{}).
		Where("oauth_ciba_request_id = ? AND status = ?", id, CIBAStatusApproved).
		Update("status", CIBAStatusExpired)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return apperror.NewConflict("CIBA request already redeemed")
	}
	return nil
}

// UpdateApproval sets status=approved and records the approving user.
func (r *oauthCIBARequestRepository) UpdateApproval(ctx context.Context, id int64, userID int64) error {
	return r.UpdateApprovalContext(ctx, id, userID, "", nil)
}

func (r *oauthCIBARequestRepository) UpdateApprovalContext(ctx context.Context, id int64, userID int64, acr string, amr []string) error {
	updates := map[string]any{
		"status":  CIBAStatusApproved,
		"user_id": userID,
	}
	if acr != "" {
		updates["auth_acr"] = acr
	}
	if len(amr) > 0 {
		amrJSON, _ := json.Marshal(amr)
		updates["auth_amr"] = amrJSON
	}
	// Only a pending, unexpired request can be approved: a redeemed one is
	// 'expired', and approving it again would let the client poll a second
	// token (DAT-005).
	result := r.Conn(ctx).Model(&OAuthCIBARequest{}).
		Where("oauth_ciba_request_id = ? AND status = ? AND expires_at > ?", id, CIBAStatusPending, time.Now()).
		Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return apperror.NewConflict("CIBA request is no longer pending")
	}
	return nil
}

// CountUnanswered implements OAuthCIBARequestRepository. An approved request
// carries its acr, also after it was redeemed.
func (r *oauthCIBARequestRepository) CountUnanswered(ctx context.Context, tenantID, userID int64, since time.Time) (int64, error) {
	var n int64
	err := r.Conn(ctx).Model(&OAuthCIBARequest{}).
		Where("user_id = ? AND created_at > ? AND status <> ? AND auth_acr IS NULL", userID, since, CIBAStatusApproved).
		Scopes(database.TenantScope(tenantID)).
		Count(&n).Error
	return n, err
}

// UpdateLastPollAt records when the client last polled.
func (r *oauthCIBARequestRepository) UpdateLastPollAt(ctx context.Context, id int64) error {
	now := time.Now()
	return r.Conn(ctx).Model(&OAuthCIBARequest{}).
		Where("oauth_ciba_request_id = ?", id).
		Update("last_poll_at", now).Error
}

// MarkNotificationSent sets the notification_sent_at timestamp.
func (r *oauthCIBARequestRepository) MarkNotificationSent(ctx context.Context, id int64) error {
	now := time.Now()
	return r.Conn(ctx).Model(&OAuthCIBARequest{}).
		Where("oauth_ciba_request_id = ?", id).
		Update("notification_sent_at", now).Error
}

// DeleteExpired removes CIBA requests that expired before the given cutoff.
func (r *oauthCIBARequestRepository) DeleteExpired(ctx context.Context, before time.Time) (int64, error) {
	// Hard delete in bounded batches: GORM drops LIMIT on a Postgres DELETE,
	// and on soft-delete models it only set deleted_at, so rows stayed (DAT-008).
	return database.DeleteInBatches(r.Conn(ctx), &OAuthCIBARequest{}, "oauth_ciba_request_id", database.CleanupBatchSize,
		"expires_at < ?", before)
}
