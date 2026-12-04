package authn

import (
	"context"
	"errors"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

// AccountLinkRequestRepository defines persistence operations for the
// account_link_requests entity.
type AccountLinkRequestRepository interface {
	BaseRepositoryMethods[AccountLinkRequest]
	WithTx(tx *gorm.DB) AccountLinkRequestRepository
	// FindByToken looks up a single request by its confirmation_token regardless
	// of status (used by the confirm handler + Initiate collision check).
	FindByToken(ctx context.Context, token string) (*AccountLinkRequest, error)
	// MarkConfirmed flips a PENDING request to confirmed and records
	// confirmed_at. It returns the rows changed: 0 means another confirm (or an
	// expiry) won the race, so the caller must not link (IDP-003).
	MarkConfirmed(ctx context.Context, id int64, at time.Time) (int64, error)
	// RevertConfirmed flips a confirmed request back to pending when the link
	// itself failed, so confirm-and-link is all or nothing (IDP-003).
	RevertConfirmed(ctx context.Context, id int64) error
	// BindToBrowser records the binding hash on a pending, still unbound request.
	BindToBrowser(ctx context.Context, token, bindingHash string) error
	// MarkExpired flips a pending request to expired and records rejected_at.
	MarkExpired(ctx context.Context, id int64, at time.Time) error
	// MarkUsed flips a confirmed request to used so its confirmation token cannot
	// be redeemed again. The guard is on status = 'confirmed' so it is a no-op
	// (RowsAffected 0) for a token that was already used or never confirmed.
	MarkUsed(ctx context.Context, id int64, at time.Time) (int64, error)
	// ExpireStale marks pending requests whose expires_at has passed as expired.
	ExpireStale(ctx context.Context, now time.Time) (int64, error)
	// DeleteExpired hard-deletes requests (any status) that expired before
	// the cutoff; they hold the upstream email and claims (DAT-010).
	DeleteExpired(ctx context.Context, before time.Time) (int64, error)
}

type accountLinkRequestRepository struct {
	*BaseRepository[AccountLinkRequest]
}

// NewAccountLinkRequestRepository creates a new repository backed by db.
func NewAccountLinkRequestRepository(db *gorm.DB) AccountLinkRequestRepository {
	return &accountLinkRequestRepository{
		BaseRepository: database.NewBaseRepository[AccountLinkRequest](
			db, "account_link_request_uuid", "account_link_request_id",
		),
	}
}

// WithTx returns a copy of the repository bound to the supplied transaction.
func (r *accountLinkRequestRepository) WithTx(tx *gorm.DB) AccountLinkRequestRepository {
	return &accountLinkRequestRepository{BaseRepository: r.BaseRepository.WithTx(tx)}
}

func (r *accountLinkRequestRepository) FindByToken(ctx context.Context, token string) (*AccountLinkRequest, error) {
	var req AccountLinkRequest
	err := r.DB().WithContext(ctx).Where("confirmation_token = ?", hashUserBearerToken(token)).First(&req).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &req, nil
}

func (r *accountLinkRequestRepository) ExpireStale(ctx context.Context, now time.Time) (int64, error) {
	result := r.DB().WithContext(ctx).Model(&AccountLinkRequest{}).
		Where("status = ? AND expires_at < ?", "pending", now).
		Update("status", "expired")
	return result.RowsAffected, result.Error
}

// ExpiredLinkRequestRetention is how long after expiry the cleanup runner keeps
// an account_link_requests row; it carries third-party email and claims.
const ExpiredLinkRequestRetention = 7 * 24 * time.Hour

func (r *accountLinkRequestRepository) DeleteExpired(ctx context.Context, before time.Time) (int64, error) {
	return database.DeleteInBatches(r.DB().WithContext(ctx), &AccountLinkRequest{}, "account_link_request_id", database.CleanupBatchSize,
		"expires_at < ?", before)
}

func (r *accountLinkRequestRepository) MarkConfirmed(ctx context.Context, id int64, at time.Time) (int64, error) {
	res := r.DB().WithContext(ctx).Model(&AccountLinkRequest{}).
		Where("account_link_request_id = ? AND status = ?", id, "pending").
		Updates(map[string]any{"status": "confirmed", "confirmed_at": at})
	return res.RowsAffected, res.Error
}

func (r *accountLinkRequestRepository) RevertConfirmed(ctx context.Context, id int64) error {
	return r.DB().WithContext(ctx).Model(&AccountLinkRequest{}).
		Where("account_link_request_id = ? AND status = ?", id, "confirmed").
		Updates(map[string]any{"status": "pending", "confirmed_at": nil}).Error
}

func (r *accountLinkRequestRepository) BindToBrowser(ctx context.Context, token, bindingHash string) error {
	res := r.DB().WithContext(ctx).Model(&AccountLinkRequest{}).
		Where("confirmation_token = ? AND status = ? AND browser_binding_hash IS NULL", hashUserBearerToken(token), "pending").
		Update("browser_binding_hash", bindingHash)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return errors.New("account link request not found or already bound")
	}
	return nil
}

func (r *accountLinkRequestRepository) MarkExpired(ctx context.Context, id int64, at time.Time) error {
	return r.DB().WithContext(ctx).Model(&AccountLinkRequest{}).
		Where("account_link_request_id = ?", id).
		Updates(map[string]any{"status": "expired", "rejected_at": at}).Error
}

func (r *accountLinkRequestRepository) MarkUsed(ctx context.Context, id int64, _ time.Time) (int64, error) {
	// Only status transitions (there is no used_at column); guard on confirmed so
	// a replay of an already-used token is a no-op rather than a re-mint.
	result := r.DB().WithContext(ctx).Model(&AccountLinkRequest{}).
		Where("account_link_request_id = ? AND status = ?", id, "confirmed").
		Update("status", "used")
	return result.RowsAffected, result.Error
}
