package webhook

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

// WebhookEndpointServiceDataResult is the service-layer representation of a
// webhook_endpoints record.
type WebhookEndpointServiceDataResult struct {
	WebhookEndpointUUID uuid.UUID
	TenantID            int64
	URL                 string
	SigningSecret       string // plaintext, only populated on create and on a secret rotation
	SubscribeAll        bool
	MaxRetries          int
	TimeoutSeconds      int
	Status              string
	Description         string
	LastTriggeredAt     *time.Time
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

// WebhookEndpointServiceListResult holds a paginated list of webhook endpoints.
type WebhookEndpointServiceListResult struct {
	Data       []WebhookEndpointServiceDataResult
	Total      int64
	Page       int
	Limit      int
	TotalPages int
}

// WebhookEndpointService defines business operations on webhook endpoints.
type WebhookEndpointService interface {
	GetAll(ctx context.Context, tenantID int64, status []string, url *string, page, limit int, sortBy, sortOrder string) (*WebhookEndpointServiceListResult, error)
	GetByUUID(ctx context.Context, tenantID int64, webhookEndpointUUID uuid.UUID) (*WebhookEndpointServiceDataResult, error)
	Create(ctx context.Context, tenantID int64, url string, subscribeAll bool, maxRetries, timeoutSeconds *int, description, status string) (*WebhookEndpointServiceDataResult, error)
	Update(ctx context.Context, tenantID int64, webhookEndpointUUID uuid.UUID, url string, rotateSecret bool, subscribeAll bool, maxRetries, timeoutSeconds *int, description, status string) (*WebhookEndpointServiceDataResult, error)
	UpdateStatus(ctx context.Context, tenantID int64, webhookEndpointUUID uuid.UUID, status string) (*WebhookEndpointServiceDataResult, error)
	Delete(ctx context.Context, tenantID int64, webhookEndpointUUID uuid.UUID) (*WebhookEndpointServiceDataResult, error)
}

type webhookEndpointService struct {
	webhookEndpointRepo WebhookEndpointRepository
	audit               *auditlog.Recorder
}

// NewWebhookEndpointService creates a new WebhookEndpointService. The audit
// recorder is required: every endpoint change records its own audit row.
func NewWebhookEndpointService(webhookEndpointRepo WebhookEndpointRepository, audit *auditlog.Recorder) (WebhookEndpointService, error) {
	if audit == nil {
		return nil, errors.New("webhook: endpoint service needs an audit recorder")
	}
	return &webhookEndpointService{webhookEndpointRepo: webhookEndpointRepo, audit: audit}, nil
}

// webhookEndpointSnapshot is the audited view of an endpoint: never the
// signing secret.
func webhookEndpointSnapshot(we *WebhookEndpoint) map[string]any {
	return map[string]any{
		"url": we.URL, "subscribe_all": we.SubscribeAll, "max_retries": we.MaxRetries,
		"timeout_seconds": we.TimeoutSeconds, "status": we.Status, "description": we.Description,
	}
}

func (s *webhookEndpointService) record(ctx context.Context, tenantID int64, action string, we *WebhookEndpoint, change auditlog.Change) {
	s.audit.Record(ctx, auditlog.Event{
		TenantID: tenantID, Action: "webhook_endpoint." + action, ResourceType: "webhook_endpoint",
		ResourceID: we.WebhookEndpointUUID.String(), ResourceUUID: &we.WebhookEndpointUUID, Change: change,
	})
}

func toWebhookEndpointServiceDataResult(we *WebhookEndpoint) WebhookEndpointServiceDataResult {
	return WebhookEndpointServiceDataResult{
		WebhookEndpointUUID: we.WebhookEndpointUUID,
		TenantID:            we.TenantID,
		URL:                 we.URL,
		SubscribeAll:        we.SubscribeAll,
		MaxRetries:          we.MaxRetries,
		TimeoutSeconds:      we.TimeoutSeconds,
		Status:              we.Status,
		Description:         we.Description,
		LastTriggeredAt:     we.LastTriggeredAt,
		CreatedAt:           we.CreatedAt,
		UpdatedAt:           we.UpdatedAt,
	}
}

// GetAll retrieves a paginated list of webhook endpoints for a tenant.
func (s *webhookEndpointService) GetAll(ctx context.Context, tenantID int64, status []string, url *string, page, limit int, sortBy, sortOrder string) (*WebhookEndpointServiceListResult, error) {
	ctx, span := tracer.Start(ctx, "webhookEndpoint.list")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", tenantID))

	result, err := s.webhookEndpointRepo.FindPaginated(ctx, WebhookEndpointRepositoryGetFilter{
		TenantID:  &tenantID,
		Status:    status,
		URL:       url,
		Page:      page,
		Limit:     limit,
		SortBy:    sortBy,
		SortOrder: sortOrder,
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "list webhook endpoints failed")
		return nil, err
	}

	data := make([]WebhookEndpointServiceDataResult, len(result.Data))
	for i, ep := range result.Data {
		data[i] = toWebhookEndpointServiceDataResult(&ep)
	}

	span.SetStatus(codes.Ok, "")
	return &WebhookEndpointServiceListResult{
		Data:       data,
		Total:      result.Total,
		Page:       result.Page,
		Limit:      result.Limit,
		TotalPages: result.TotalPages,
	}, nil
}

// GetByUUID retrieves a single webhook endpoint by UUID, verifying tenant ownership.
func (s *webhookEndpointService) GetByUUID(ctx context.Context, tenantID int64, webhookEndpointUUID uuid.UUID) (*WebhookEndpointServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "webhookEndpoint.get")
	defer span.End()
	span.SetAttributes(
		attribute.String("webhook.uuid", webhookEndpointUUID.String()),
		attribute.Int64("tenant.id", tenantID),
	)

	ep, err := s.webhookEndpointRepo.FindByUUIDAndTenantID(ctx, webhookEndpointUUID, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "get webhook endpoint failed")
		return nil, err
	}
	if ep == nil {
		span.SetStatus(codes.Error, "webhook endpoint not found")
		return nil, apperror.NewNotFoundWithReason("webhook endpoint not found")
	}

	span.SetStatus(codes.Ok, "")
	result := toWebhookEndpointServiceDataResult(ep)
	return &result, nil
}

// Create creates a new webhook endpoint for a tenant.
// The signing secret is generated server-side and returned in the result.
func (s *webhookEndpointService) Create(ctx context.Context, tenantID int64, url string, subscribeAll bool, maxRetries, timeoutSeconds *int, description, status string) (*WebhookEndpointServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "webhookEndpoint.create")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", tenantID))

	if err := s.assertBelowEndpointCap(ctx, tenantID); err != nil {
		span.SetStatus(codes.Error, "webhook endpoint cap")
		return nil, err
	}

	rawSecret, secretErr := crypto.GenerateRandomString(48)
	if secretErr != nil {
		span.RecordError(secretErr)
		span.SetStatus(codes.Error, "generate webhook secret failed")
		return nil, apperror.NewInternal("failed to generate webhook signing secret", secretErr)
	}
	encrypted, encErr := crypto.EncryptAtRest(rawSecret, crypto.AtRestContext(crypto.PurposeWebhookSecret, tenantID))
	if encErr != nil {
		span.RecordError(encErr)
		span.SetStatus(codes.Error, "encrypt webhook secret failed")
		return nil, encErr
	}

	ep := &WebhookEndpoint{
		TenantID:        tenantID,
		URL:             url,
		SecretEncrypted: encrypted,
		SubscribeAll:    subscribeAll,
		Status:          status,
		Description:     description,
		MaxRetries:      3,
		TimeoutSeconds:  30,
	}
	if maxRetries != nil {
		ep.MaxRetries = *maxRetries
	}
	if timeoutSeconds != nil {
		ep.TimeoutSeconds = *timeoutSeconds
	}

	var created *WebhookEndpoint
	err := s.audit.InTx(ctx, func(ctx context.Context) error {
		var err error
		if created, err = s.webhookEndpointRepo.Create(ctx, ep); err != nil {
			return err
		}
		s.record(ctx, tenantID, "create", created, auditlog.Change{After: webhookEndpointSnapshot(created)})
		return nil
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "create webhook endpoint failed")
		return nil, err
	}

	result := toWebhookEndpointServiceDataResult(created)
	result.SigningSecret = rawSecret

	span.SetStatus(codes.Ok, "")
	return &result, nil
}

// maxEndpointsPerTenant bounds how many endpoints one tenant event fans out to.
const maxEndpointsPerTenant = 50

// assertBelowEndpointCap refuses another endpoint at the cap, and when the
// tenant's endpoints cannot be counted.
func (s *webhookEndpointService) assertBelowEndpointCap(ctx context.Context, tenantID int64) error {
	count, err := s.webhookEndpointRepo.CountByTenantID(ctx, tenantID)
	if err != nil {
		slog.ErrorContext(ctx, "webhook endpoint cap: failed to count endpoints", "tenant_id", tenantID, "error", err)
		return apperror.NewServiceUnavailable("Unable to verify webhook endpoint quota, try again later")
	}
	if count >= maxEndpointsPerTenant {
		return apperror.NewTooManyRequests("Maximum number of webhook endpoints reached for this tenant")
	}
	return nil
}

// Update updates an existing webhook endpoint, verifying tenant ownership.
// When rotateSecret is true, a new signing secret is generated server-side.
func (s *webhookEndpointService) Update(ctx context.Context, tenantID int64, webhookEndpointUUID uuid.UUID, url string, rotateSecret bool, subscribeAll bool, maxRetries, timeoutSeconds *int, description, status string) (*WebhookEndpointServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "webhookEndpoint.update")
	defer span.End()
	span.SetAttributes(
		attribute.String("webhook.uuid", webhookEndpointUUID.String()),
		attribute.Int64("tenant.id", tenantID),
	)

	ep, err := s.webhookEndpointRepo.FindByUUIDAndTenantID(ctx, webhookEndpointUUID, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "find webhook endpoint for update failed")
		return nil, err
	}
	if ep == nil {
		span.SetStatus(codes.Error, "webhook endpoint not found")
		return nil, apperror.NewNotFoundWithReason("webhook endpoint not found")
	}

	// Reactivating a quarantined/inactive endpoint must clear the failure counter,
	// otherwise the counter is still at the quarantine threshold and the endpoint
	// re-quarantines on the very next failed delivery — a no-op re-arm.
	reactivating := status == shared.StatusActive && ep.Status != shared.StatusActive
	before := webhookEndpointSnapshot(ep)
	ep.URL = url
	ep.SubscribeAll = subscribeAll
	ep.Description = description
	ep.Status = status
	var rotatedSecret string
	if rotateSecret {
		rawSecret, secretErr := crypto.GenerateRandomString(48)
		if secretErr != nil {
			span.RecordError(secretErr)
			span.SetStatus(codes.Error, "generate webhook secret failed")
			return nil, apperror.NewInternal("failed to generate webhook signing secret", secretErr)
		}
		enc, encErr := crypto.EncryptAtRest(rawSecret, crypto.AtRestContext(crypto.PurposeWebhookSecret, ep.TenantID))
		if encErr != nil {
			span.RecordError(encErr)
			span.SetStatus(codes.Error, "encrypt webhook secret failed")
			return nil, encErr
		}
		ep.SecretEncrypted = enc
		rotatedSecret = rawSecret
	}
	if maxRetries != nil {
		ep.MaxRetries = *maxRetries
	}
	if timeoutSeconds != nil {
		ep.TimeoutSeconds = *timeoutSeconds
	}

	updated, err := s.save(ctx, ep, reactivating, "update", func(updated *WebhookEndpoint) auditlog.Change {
		after := webhookEndpointSnapshot(updated)
		after["secret_rotated"] = rotateSecret
		return auditlog.Change{Before: before, After: after}
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "update webhook endpoint failed")
		return nil, err
	}
	span.SetStatus(codes.Ok, "")
	result := toWebhookEndpointServiceDataResult(updated)
	// The rotated secret is shown once, as on create (PLT-049); it is "" (and so
	// absent from the response) when the secret was not rotated.
	result.SigningSecret = rotatedSecret
	return &result, nil
}

// save writes ep and its audit row in one transaction. Reactivating clears the
// failure counter too: a re-armed endpoint still at the quarantine threshold
// would be quarantined again on its next failure.
func (s *webhookEndpointService) save(ctx context.Context, ep *WebhookEndpoint, reactivating bool, action string, change func(updated *WebhookEndpoint) auditlog.Change) (*WebhookEndpoint, error) {
	var updated *WebhookEndpoint
	err := s.audit.InTx(ctx, func(ctx context.Context) error {
		var err error
		if updated, err = s.webhookEndpointRepo.UpdateByUUID(ctx, ep.WebhookEndpointUUID, ep); err != nil {
			return err
		}
		if reactivating {
			if err := s.webhookEndpointRepo.ResetConsecutiveFailures(ctx, updated.WebhookEndpointID); err != nil {
				return err
			}
		}
		s.record(ctx, ep.TenantID, action, updated, change(updated))
		return nil
	})
	return updated, err
}

// UpdateStatus updates only the status field of a webhook endpoint.
func (s *webhookEndpointService) UpdateStatus(ctx context.Context, tenantID int64, webhookEndpointUUID uuid.UUID, status string) (*WebhookEndpointServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "webhookEndpoint.updateStatus")
	defer span.End()
	span.SetAttributes(
		attribute.String("webhook.uuid", webhookEndpointUUID.String()),
		attribute.Int64("tenant.id", tenantID),
	)

	ep, err := s.webhookEndpointRepo.FindByUUIDAndTenantID(ctx, webhookEndpointUUID, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "find webhook endpoint for status update failed")
		return nil, err
	}
	if ep == nil {
		span.SetStatus(codes.Error, "webhook endpoint not found")
		return nil, apperror.NewNotFoundWithReason("webhook endpoint not found")
	}

	reactivating := status == shared.StatusActive && ep.Status != shared.StatusActive
	previous := ep.Status
	ep.Status = status

	updated, err := s.save(ctx, ep, reactivating, "set_status", func(updated *WebhookEndpoint) auditlog.Change {
		return auditlog.Change{Before: map[string]any{"status": previous}, After: map[string]any{"status": updated.Status}}
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "update webhook endpoint status failed")
		return nil, err
	}
	span.SetStatus(codes.Ok, "")
	result := toWebhookEndpointServiceDataResult(updated)
	return &result, nil
}

// Delete deletes a webhook endpoint, verifying tenant ownership first.
func (s *webhookEndpointService) Delete(ctx context.Context, tenantID int64, webhookEndpointUUID uuid.UUID) (*WebhookEndpointServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "webhookEndpoint.delete")
	defer span.End()
	span.SetAttributes(
		attribute.String("webhook.uuid", webhookEndpointUUID.String()),
		attribute.Int64("tenant.id", tenantID),
	)

	ep, err := s.webhookEndpointRepo.FindByUUIDAndTenantID(ctx, webhookEndpointUUID, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "find webhook endpoint for delete failed")
		return nil, err
	}
	if ep == nil {
		span.SetStatus(codes.Error, "webhook endpoint not found")
		return nil, apperror.NewNotFoundWithReason("webhook endpoint not found")
	}

	err = s.audit.InTx(ctx, func(ctx context.Context) error {
		if err := s.webhookEndpointRepo.DeleteByUUID(ctx, webhookEndpointUUID); err != nil {
			return err
		}
		s.record(ctx, tenantID, "delete", ep, auditlog.Change{Before: webhookEndpointSnapshot(ep)})
		return nil
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "delete webhook endpoint failed")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	result := toWebhookEndpointServiceDataResult(ep)
	return &result, nil
}
