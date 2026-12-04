package event

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

// OutboxRepository defines persistence operations for integration_event_outbox.
type OutboxRepository interface {
	BaseRepositoryMethods[Outbox]
	FindUnpublished(ctx context.Context, batchSize int) ([]Outbox, error)
	ClaimUnpublished(ctx context.Context, batchSize int) ([]Outbox, error)
	FindByTenantID(ctx context.Context, tenantID int64) ([]Outbox, error)
	FindByEventID(ctx context.Context, eventID uuid.UUID) (*Outbox, error)
	// MarkWebhookDelivered / MarkBrokerPublished record per-arm completion so the
	// relay never re-runs an arm that already succeeded (decouples the arms).
	MarkWebhookDelivered(ctx context.Context, outboxID int64) error
	MarkBrokerPublished(ctx context.Context, outboxID int64) error
	MarkPublished(ctx context.Context, outboxID int64) error
	DeleteOlderThan(ctx context.Context, cutoff time.Time) (int64, error)
	DeleteBySubjectUUID(ctx context.Context, subjectUUID uuid.UUID) (int64, error)
	WithTx(tx *gorm.DB) OutboxRepository
}

type outboxRepository struct {
	*BaseRepository[Outbox]
}

func NewOutboxRepository(db *gorm.DB) OutboxRepository {
	return &outboxRepository{
		BaseRepository: database.NewBaseRepository[Outbox](db, "outbox_uuid", "outbox_id"),
	}
}

func (r *outboxRepository) WithTx(tx *gorm.DB) OutboxRepository {
	return &outboxRepository{
		BaseRepository: r.BaseRepository.WithTx(tx),
	}
}

func (r *outboxRepository) FindUnpublished(ctx context.Context, batchSize int) ([]Outbox, error) {
	var rows []Outbox
	err := r.DB().WithContext(ctx).Where("is_published = ?", false).
		Order("created_at ASC").
		Limit(batchSize).
		Find(&rows).Error
	return rows, err
}

// claimVisibilityTimeout is how long a claimed-but-unpublished row stays
// invisible to other relay workers before it can be re-claimed.
const claimVisibilityTimeout = "5 minutes"

// ClaimUnpublished atomically claims a batch of unpublished outbox rows using
// FOR UPDATE SKIP LOCKED so that concurrent relay workers (multiple replicas)
// never process the same row. A claimed row is hidden for claimVisibilityTimeout;
// if delivery hand-off fails and the row is never marked published, the claim
// expires and the row becomes re-claimable.
func (r *outboxRepository) ClaimUnpublished(ctx context.Context, batchSize int) ([]Outbox, error) {
	var rows []Outbox
	err := r.DB().WithContext(ctx).Raw(`
		UPDATE integration_event_outbox SET claimed_at = now()
		WHERE outbox_id IN (
			SELECT outbox_id FROM integration_event_outbox
			WHERE is_published = false
			  AND (claimed_at IS NULL OR claimed_at < now() - interval '`+claimVisibilityTimeout+`')
			ORDER BY created_at ASC
			LIMIT ?
			FOR UPDATE SKIP LOCKED
		)
		RETURNING *
	`, batchSize).Scan(&rows).Error
	return rows, err
}

func (r *outboxRepository) FindByTenantID(ctx context.Context, tenantID int64) ([]Outbox, error) {
	var rows []Outbox
	err := r.DB().WithContext(ctx).Scopes(database.TenantScope(tenantID)).
		Order("created_at ASC").
		Find(&rows).Error
	return rows, err
}

func (r *outboxRepository) FindByEventID(ctx context.Context, eventID uuid.UUID) (*Outbox, error) {
	var row Outbox
	err := r.DB().WithContext(ctx).Where("event_id = ?", eventID).First(&row).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

func (r *outboxRepository) MarkWebhookDelivered(ctx context.Context, outboxID int64) error {
	return r.DB().WithContext(ctx).Model(&Outbox{}).
		Where("outbox_id = ?", outboxID).
		Update("webhook_delivered_at", time.Now().UTC()).Error
}

func (r *outboxRepository) MarkBrokerPublished(ctx context.Context, outboxID int64) error {
	return r.DB().WithContext(ctx).Model(&Outbox{}).
		Where("outbox_id = ?", outboxID).
		Update("broker_published_at", time.Now().UTC()).Error
}

func (r *outboxRepository) MarkPublished(ctx context.Context, outboxID int64) error {
	now := time.Now().UTC()
	return r.DB().WithContext(ctx).Model(&Outbox{}).
		Where("outbox_id = ?", outboxID).
		Updates(map[string]any{
			"is_published": true,
			"published_at": now,
		}).Error
}

func (r *outboxRepository) DeleteOlderThan(ctx context.Context, cutoff time.Time) (int64, error) {
	result := r.DB().WithContext(ctx).Where("created_at < ? AND is_published = ?", cutoff, true).Delete(&Outbox{})
	return result.RowsAffected, result.Error
}

func (r *outboxRepository) DeleteBySubjectUUID(ctx context.Context, subjectUUID uuid.UUID) (int64, error) {
	result := r.DB().WithContext(ctx).Where("subject_uuid = ?", subjectUUID).Delete(&Outbox{})
	return result.RowsAffected, result.Error
}
