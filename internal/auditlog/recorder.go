package auditlog

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
)

// Change is what an audited mutation changed: Before is nil for a create,
// After is nil for a delete. Each side is a snapshot the service builds from
// non-secret fields only, so nothing sensitive can reach the audit row.
type Change struct {
	Before any `json:"before,omitempty"`
	After  any `json:"after,omitempty"`
	// Reason is the caller's stated why, for actions that require one (IAM-033).
	Reason string `json:"reason,omitempty"`
}

// Event is one audited service mutation. A non-nil Err records the outcome
// "failure"; the error text itself is never stored.
type Event struct {
	TenantID     int64
	Action       string
	ResourceType string
	ResourceID   string
	ResourceUUID *uuid.UUID
	Change       Change
	Err          error
}

// Recorder is how a service records its management audit rows (R17,
// ARC-002). It is a required constructor dependency: NewRecorder refuses a nil
// logger, so a forgotten wiring fails at boot instead of silently recording
// nothing. The actor comes from the verified request context, so every
// transport that calls the service is audited the same way.
type Recorder struct {
	logger ManagementAuditLogger
	db     *gorm.DB
}

// NewRecorder wraps the management audit logger. db is where InTx opens its
// transactions; a nil db (unit tests) runs the change without one.
func NewRecorder(l ManagementAuditLogger, db *gorm.DB) (*Recorder, error) {
	if l == nil {
		return nil, errors.New("auditlog: a recorder needs a management audit logger")
	}
	return &Recorder{logger: l, db: db}, nil
}

// InTx runs change in one transaction, joining the one ctx may carry. A
// service makes its write and calls Record with change's ctx, so the write and
// its audit row commit together (ARC-002). Work that must see the committed
// row, such as dropping a cache, comes after InTx returns.
func (r *Recorder) InTx(ctx context.Context, change func(ctx context.Context) error) error {
	if r.db == nil {
		return change(ctx)
	}
	return database.RunInTx(ctx, r.db, change)
}

// Record writes e. A failed write never fails the mutation: the logger already
// counts and logs it (telemetry.RecordAuditWriteFailure). Called inside
// database.RunInTx, the row commits or rolls back with the change, so a
// failure row (e.Err set) belongs outside the transaction it reports on.
func (r *Recorder) Record(ctx context.Context, e Event) {
	var actor *int64
	if auth := middleware.AuthFromContext(ctx); auth.User != nil {
		id := auth.User.UserID
		actor = &id
	}
	// A gRPC service principal has no user id; the caller names it instead.
	caller := middleware.AuditTrailFromContext(ctx).Caller()
	changes := ""
	if e.Change.Before != nil || e.Change.After != nil || e.Change.Reason != "" || caller != nil {
		b, err := json.Marshal(struct {
			Change
			Caller *middleware.AuditCaller `json:"caller,omitempty"`
		}{e.Change, caller})
		if err != nil {
			// A snapshot is plain fields; failing to encode one is a programming
			// error, and the row is still worth more without its payload.
			b = []byte("{}")
		}
		changes = string(b)
	}
	outcome := outcomeSuccess
	if e.Err != nil {
		outcome = outcomeFailure
	}
	_ = r.logger.Log(ctx, LogEntry{
		TenantID:     e.TenantID,
		ActorUserID:  actor,
		Action:       e.Action,
		ResourceType: e.ResourceType,
		ResourceID:   e.ResourceID,
		ResourceUUID: e.ResourceUUID,
		Changes:      changes,
		Outcome:      outcome,
	})
}
