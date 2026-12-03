package webhook

import (
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

// DeliveryHistoryRepository defines persistence for webhook_delivery_history.
type DeliveryHistoryRepository interface {
	BaseRepositoryMethods[DeliveryHistory]
	FindByEventID(eventID uuid.UUID, endpointID int64) ([]DeliveryHistory, error)
	FindPendingRetries() ([]DeliveryHistory, error)
	FindByEndpointID(endpointID int64, limit int) ([]DeliveryHistory, error)
	FindByTenantID(tenantID int64, page, limit int) (*PaginationResult[DeliveryHistory], error)
	MoveToDeadLetter(deliveryHistoryID int64, errorReason string) error
	// DeadLetterPendingByEndpoint transitions all still-pending deliveries for an
	// endpoint to dead_letter. Called when an endpoint is quarantined so its
	// orphaned pending rows (which the retrier would skip as inactive) are not
	// left pending until purge. Returns the number of rows transitioned.
	DeadLetterPendingByEndpoint(endpointID int64, errorReason string) (int64, error)
	UpdateAttempt(deliveryHistoryID int64, attemptCount int, responseStatus *int, responseSummary string, errorReason string, nextRetry *time.Time, finalStatus string) error
	DeleteOlderThan(cutoff time.Time) (int64, error)
	DeleteBySubjectUUID(subjectUUID uuid.UUID) (int64, error)
	WithTx(tx *gorm.DB) DeliveryHistoryRepository
}

type deliveryHistoryRepository struct {
	*BaseRepository[DeliveryHistory]
}

func NewDeliveryHistoryRepository(db *gorm.DB) DeliveryHistoryRepository {
	return &deliveryHistoryRepository{
		BaseRepository: database.NewBaseRepository[DeliveryHistory](db, "delivery_history_uuid", "delivery_history_id"),
	}
}

func (r *deliveryHistoryRepository) WithTx(tx *gorm.DB) DeliveryHistoryRepository {
	return &deliveryHistoryRepository{
		BaseRepository: r.BaseRepository.WithTx(tx),
	}
}

func (r *deliveryHistoryRepository) FindByEventID(eventID uuid.UUID, endpointID int64) ([]DeliveryHistory, error) {
	var history []DeliveryHistory
	query := r.DB().Where("event_id = ?", eventID)
	if endpointID > 0 {
		query = query.Where("webhook_endpoint_id = ?", endpointID)
	}
	err := query.Order("created_at DESC").Find(&history).Error
	return history, err
}

// retryClaimLease is how far a claimed retry's next_retry_time is pushed, hiding
// it from other replicas' retriers while this one attempts it. The attempt then
// sets the real next_retry_time or a final status; if the replica dies first,
// the row becomes due again after the lease.
const retryClaimLease = "5 minutes"

// FindPendingRetries CLAIMS up to 100 due retries, mirroring the outbox relay's
// ClaimUnpublished. Every replica runs a retrier, and a plain SELECT handed the
// same row to all of them: each retry was POSTed N times and the endpoint's
// failure counter (and quarantine) advanced N times per dead letter (PLT-015).
func (r *deliveryHistoryRepository) FindPendingRetries() ([]DeliveryHistory, error) {
	var history []DeliveryHistory
	err := r.DB().Raw(`
		UPDATE webhook_delivery_history SET next_retry_time = now() + interval '` + retryClaimLease + `'
		WHERE delivery_history_id IN (
			SELECT delivery_history_id FROM webhook_delivery_history
			WHERE final_status = 'pending' AND next_retry_time <= now()
			ORDER BY next_retry_time ASC
			LIMIT 100
			FOR UPDATE SKIP LOCKED
		)
		RETURNING *
	`).Scan(&history).Error
	return history, err
}

func (r *deliveryHistoryRepository) FindByEndpointID(endpointID int64, limit int) ([]DeliveryHistory, error) {
	var history []DeliveryHistory
	err := r.DB().Where("webhook_endpoint_id = ?", endpointID).
		Order("created_at DESC").
		Limit(limit).
		Find(&history).Error
	return history, err
}

func (r *deliveryHistoryRepository) FindByTenantID(tenantID int64, page, limit int) (*PaginationResult[DeliveryHistory], error) {
	query := r.DB().Model(&DeliveryHistory{}).Scopes(database.TenantScope(tenantID)).Order("created_at DESC")
	return database.PaginateQuery[DeliveryHistory](query, page, limit)
}

func (r *deliveryHistoryRepository) MoveToDeadLetter(deliveryHistoryID int64, errorReason string) error {
	return r.DB().Model(&DeliveryHistory{}).
		Where("delivery_history_id = ?", deliveryHistoryID).
		Updates(map[string]any{
			"final_status": "dead_letter",
			"error_reason": errorReason,
			"updated_at":   time.Now().UTC(),
		}).Error
}

func (r *deliveryHistoryRepository) DeadLetterPendingByEndpoint(endpointID int64, errorReason string) (int64, error) {
	res := r.DB().Model(&DeliveryHistory{}).
		Where("webhook_endpoint_id = ? AND final_status = ?", endpointID, "pending").
		Updates(map[string]any{
			"final_status": "dead_letter",
			"error_reason": errorReason,
			"updated_at":   time.Now().UTC(),
		})
	return res.RowsAffected, res.Error
}

func (r *deliveryHistoryRepository) UpdateAttempt(deliveryHistoryID int64, attemptCount int, responseStatus *int, responseSummary string, errorReason string, nextRetry *time.Time, finalStatus string) error {
	updates := map[string]any{
		"attempt_count":    attemptCount,
		"response_status":  responseStatus,
		"response_summary": responseSummary,
		"error_reason":     errorReason,
		"final_status":     finalStatus,
		"updated_at":       time.Now().UTC(),
	}
	if nextRetry != nil {
		updates["next_retry_time"] = nextRetry
	}
	return r.DB().Model(&DeliveryHistory{}).
		Where("delivery_history_id = ?", deliveryHistoryID).
		Updates(updates).Error
}

func (r *deliveryHistoryRepository) DeleteOlderThan(cutoff time.Time) (int64, error) {
	// Every status ages out: retries end long before the retention window, and
	// keeping failed or abandoned pending rows grew the table forever (DAT-010).
	return database.DeleteInBatches(r.DB(), &DeliveryHistory{}, "delivery_history_id", database.CleanupBatchSize,
		"created_at < ?", cutoff)
}

func (r *deliveryHistoryRepository) DeleteBySubjectUUID(subjectUUID uuid.UUID) (int64, error) {
	result := r.DB().Where("event_id IN (SELECT event_id FROM integration_event_outbox WHERE subject_uuid = ?)", subjectUUID).Delete(&DeliveryHistory{})
	return result.RowsAffected, result.Error
}
