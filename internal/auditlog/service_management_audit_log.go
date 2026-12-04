package auditlog

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/maintainerd/maintainerd-auth/internal/platform/telemetry"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"gorm.io/datatypes"
)

// LogEntry holds the data needed to record a single management audit event.
type LogEntry struct {
	TenantID      int64
	ActorUserID   *int64
	ActorClientID *int64
	// ActorTenantID is the actor's own tenant. 0 takes it from the request's
	// tenancy scope. When it differs from TenantID (root IT acting on another
	// tenant) the row is also written to the actor's tenant (MTN-013).
	ActorTenantID int64
	Action        string
	ResourceType  string
	ResourceID    string
	ResourceUUID  *uuid.UUID
	Changes       string
	Outcome       string
	ErrorMessage  *string
}

// ManagementAuditLogger is the service interface for writing audit log entries.
type ManagementAuditLogger interface {
	Log(ctx context.Context, entry LogEntry) error
}

// Record is the one way a handler writes a management audit entry. A nil
// logger records nothing, and a failed write never fails the request: the
// logger already counts and logs it (telemetry.RecordAuditWriteFailure).
func Record(r *http.Request, l ManagementAuditLogger, tenantID int64, actorUserID *int64, action, resourceType, resourceID string, resourceUUID *uuid.UUID, changes, outcome string) {
	if l == nil {
		return
	}
	_ = l.Log(r.Context(), LogEntry{
		TenantID:     tenantID,
		ActorUserID:  actorUserID,
		Action:       action,
		ResourceType: resourceType,
		ResourceID:   resourceID,
		ResourceUUID: resourceUUID,
		Changes:      changes,
		Outcome:      outcome,
	})
}

type managementAuditLogger struct {
	repo ManagementAuditLogRepository
}

// NewManagementAuditLogger creates a ManagementAuditLogger backed by repo.
func NewManagementAuditLogger(repo ManagementAuditLogRepository) ManagementAuditLogger {
	return &managementAuditLogger{repo: repo}
}

func (l *managementAuditLogger) Log(ctx context.Context, entry LogEntry) error {
	ctx, span := tracer.Start(ctx, "auditlog.log")
	defer span.End()

	if entry.Outcome == "" {
		entry.Outcome = "success"
	}

	record := &ManagementAuditLog{
		ActorUserID:   entry.ActorUserID,
		ActorClientID: entry.ActorClientID,
		Action:        entry.Action,
		ResourceType:  entry.ResourceType,
		ResourceID:    entry.ResourceID,
		ResourceUUID:  entry.ResourceUUID,
		Outcome:       entry.Outcome,
		ErrorMessage:  entry.ErrorMessage,
		IPAddress:     ptr.PtrOrNil(middleware.ClientIPFromContext(ctx)),
		UserAgent:     ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
	}

	// TenantID 0 means "no tenant": tenant PKs start at 1, and the setup-window
	// bootstrap mutations happen before the system tenant exists, so those rows
	// record NULL rather than a dangling FK value the insert would reject.
	if entry.TenantID != 0 {
		record.TenantID = &entry.TenantID
	}
	actorTenant := entry.ActorTenantID
	if scope := tenancy.FromContext(ctx); actorTenant == 0 && scope != nil {
		actorTenant = scope.ActorTenant
	}
	crossTenant := actorTenant != 0 && entry.TenantID != 0 && actorTenant != entry.TenantID
	if crossTenant {
		record.ActorTenantID = &actorTenant
	}

	// Populate TraceID from OTel span context.
	sc := trace.SpanFromContext(ctx).SpanContext()
	if sc.IsValid() {
		tid := sc.TraceID().String()
		record.TraceID = &tid
	}

	// Populate RequestID from security middleware context.
	rid, _ := ctx.Value(middleware.RequestIDKey).(string)
	record.RequestID = ptr.PtrOrNil(rid)

	// Validate and set Changes; default to empty object when omitted.
	if entry.Changes == "" {
		record.Changes = datatypes.JSON("{}")
	} else {
		if !json.Valid([]byte(entry.Changes)) {
			return fmt.Errorf("auditlog: Changes is not valid JSON")
		}
		record.Changes = datatypes.JSON(entry.Changes)
	}

	// The action already succeeded; its audit row must not be lost to a
	// cancelled request, so only the trace parent is kept (DAT-012).
	ctx = context.WithoutCancel(ctx)
	err := l.repo.Create(ctx, record)
	if err == nil && crossTenant {
		// The twin in the actor's tenant: root IT keeps a complete trail of its
		// operators, which the target tenant's retention cannot shorten.
		twin := *record
		twin.ManagementAuditLogID, twin.ManagementAuditLogUUID = 0, uuid.Nil
		twin.TenantID = &actorTenant
		err = l.repo.Create(ctx, &twin)
	}
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "audit log write failed")
		// Audit writes are best-effort (the business action already succeeded), so
		// this metric is the only reliable signal that the audit trail has a gap.
		telemetry.RecordAuditWriteFailure(ctx)
		slog.ErrorContext(ctx, "failed to write management audit log",
			"action", entry.Action,
			"resource_type", entry.ResourceType,
			"error", err,
		)
		return err
	}
	// Tells the backstop (Backstop) that this request has its own audit row.
	middleware.AuditTrailFromContext(ctx).MarkWritten()

	span.SetStatus(codes.Ok, "")
	return nil
}

// ManagementAuditLogReader serves the management audit log read endpoints,
// always scoped to one tenant.
type ManagementAuditLogReader interface {
	List(ctx context.Context, tenantID int64, filter ManagementAuditLogFilter) ([]ManagementAuditLog, int64, error)
	// Get returns nil and no error when the entry does not exist in the tenant.
	Get(ctx context.Context, tenantID int64, auditLogUUID uuid.UUID) (*ManagementAuditLog, error)
}

type managementAuditLogReader struct {
	repo ManagementAuditLogRepository
}

// NewManagementAuditLogReader creates a ManagementAuditLogReader backed by repo.
func NewManagementAuditLogReader(repo ManagementAuditLogRepository) ManagementAuditLogReader {
	return &managementAuditLogReader{repo: repo}
}

func (s *managementAuditLogReader) List(ctx context.Context, tenantID int64, filter ManagementAuditLogFilter) ([]ManagementAuditLog, int64, error) {
	return s.repo.FindPaginated(ctx, tenantID, filter)
}

func (s *managementAuditLogReader) Get(ctx context.Context, tenantID int64, auditLogUUID uuid.UUID) (*ManagementAuditLog, error) {
	return s.repo.FindByUUIDAndTenantID(ctx, auditLogUUID, tenantID)
}
