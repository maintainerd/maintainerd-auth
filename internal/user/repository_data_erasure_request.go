package user

import (
	"context"
	"errors"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

// DataErasureRequestRepository defines persistence operations for the
// data_erasure_requests entity.
type DataErasureRequestRepository interface {
	BaseRepositoryMethods[DataErasureRequest]
	WithTx(tx *gorm.DB) DataErasureRequestRepository
	// FindActiveByUserID returns the most recent pending/in_progress request for
	// a user (used to make erasure requests idempotent). Returns nil, nil when
	// none exists.
	FindActiveByUserID(ctx context.Context, userID int64) (*DataErasureRequest, error)
	// FindDueForProcessing returns requests not under legal hold whose
	// scheduled_at has passed and that are pending, or in_progress with a
	// started_at before staleBefore (a worker died mid-run), up to limit rows.
	FindDueForProcessing(ctx context.Context, now, staleBefore time.Time, limit int) ([]DataErasureRequest, error)
	// MarkInProgress claims a request with a compare-and-set: it flips a pending
	// (or stale in_progress) row to in_progress and reports the rows changed.
	// 0 means another worker holds it (IDP-019).
	MarkInProgress(ctx context.Context, id int64, startedAt, staleBefore time.Time) (int64, error)
	// MarkCompleted flips a request to completed and records completed_at.
	MarkCompleted(ctx context.Context, id int64, completedAt time.Time) error
	// MarkPending reverts a request to pending (used when processing fails so the
	// worker retries on the next tick). 'failed' is intentionally not used — it
	// is not an allowed status per chk_data_erasure_requests_status.
	MarkPending(ctx context.Context, id int64) error
	// CancelPendingByUserID cancels the user's pending requests and reports the
	// rows changed. A request the worker already claimed is not touched: 0
	// means it is too late to cancel.
	CancelPendingByUserID(ctx context.Context, tenantID, userID int64) (int64, error)
}

type dataErasureRequestRepository struct {
	*BaseRepository[DataErasureRequest]
}

// NewDataErasureRequestRepository creates a new repository backed by db.
func NewDataErasureRequestRepository(db *gorm.DB) DataErasureRequestRepository {
	return &dataErasureRequestRepository{
		BaseRepository: database.NewBaseRepository[DataErasureRequest](
			db, "data_erasure_request_uuid", "data_erasure_request_id",
		),
	}
}

// WithTx returns a copy of the repository bound to the supplied transaction.
func (r *dataErasureRequestRepository) WithTx(tx *gorm.DB) DataErasureRequestRepository {
	return &dataErasureRequestRepository{BaseRepository: r.BaseRepository.WithTx(tx)}
}

func (r *dataErasureRequestRepository) FindActiveByUserID(ctx context.Context, userID int64) (*DataErasureRequest, error) {
	var req DataErasureRequest
	err := r.DB().WithContext(ctx).
		Where("user_id = ? AND status IN ?", userID, []string{"pending", "in_progress"}).
		Order("created_at DESC").
		First(&req).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &req, nil
}

func (r *dataErasureRequestRepository) FindDueForProcessing(ctx context.Context, now, staleBefore time.Time, limit int) ([]DataErasureRequest, error) {
	var requests []DataErasureRequest
	err := r.DB().WithContext(ctx).
		Where("(status = ? OR (status = ? AND started_at < ?)) AND scheduled_at <= ? AND legal_hold = ?",
			"pending", "in_progress", staleBefore, now, false).
		Order("scheduled_at ASC").
		Limit(limit).
		Find(&requests).Error
	if err != nil {
		return nil, err
	}
	return requests, nil
}

func (r *dataErasureRequestRepository) MarkInProgress(ctx context.Context, id int64, startedAt, staleBefore time.Time) (int64, error) {
	res := r.DB().WithContext(ctx).Model(&DataErasureRequest{}).
		Where("data_erasure_request_id = ? AND (status = ? OR (status = ? AND started_at < ?))",
			id, "pending", "in_progress", staleBefore).
		Updates(map[string]any{"status": "in_progress", "started_at": startedAt})
	return res.RowsAffected, res.Error
}

func (r *dataErasureRequestRepository) MarkCompleted(ctx context.Context, id int64, completedAt time.Time) error {
	return r.DB().WithContext(ctx).Model(&DataErasureRequest{}).
		Where("data_erasure_request_id = ?", id).
		Updates(map[string]any{"status": "completed", "completed_at": completedAt}).Error
}

func (r *dataErasureRequestRepository) MarkPending(ctx context.Context, id int64) error {
	return r.DB().WithContext(ctx).Model(&DataErasureRequest{}).
		Where("data_erasure_request_id = ?", id).
		Update("status", "pending").Error
}

func (r *dataErasureRequestRepository) CancelPendingByUserID(ctx context.Context, tenantID, userID int64) (int64, error) {
	res := r.DB().WithContext(ctx).Model(&DataErasureRequest{}).Scopes(database.TenantScope(tenantID)).
		Where("user_id = ? AND status = ?", userID, "pending").
		Update("status", "cancelled")
	return res.RowsAffected, res.Error
}
