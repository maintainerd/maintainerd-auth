package auditlog

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"

	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
)

// Change is what an audited mutation changed: Before is nil for a create,
// After is nil for a delete. Each side is a snapshot the service builds from
// non-secret fields only, so nothing sensitive can reach the audit row.
type Change struct {
	Before any `json:"before,omitempty"`
	After  any `json:"after,omitempty"`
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
}

// NewRecorder wraps the management audit logger.
func NewRecorder(l ManagementAuditLogger) (*Recorder, error) {
	if l == nil {
		return nil, errors.New("auditlog: a recorder needs a management audit logger")
	}
	return &Recorder{logger: l}, nil
}

// Record writes e. A failed write never fails the mutation: the logger already
// counts and logs it (telemetry.RecordAuditWriteFailure).
func (r *Recorder) Record(ctx context.Context, e Event) {
	var actor *int64
	if auth := middleware.AuthFromContext(ctx); auth.User != nil {
		id := auth.User.UserID
		actor = &id
	}
	changes := ""
	if e.Change.Before != nil || e.Change.After != nil {
		b, err := json.Marshal(e.Change)
		if err != nil {
			// A snapshot is plain fields; failing to encode one is a programming
			// error, and the row is still worth more without its payload.
			b = []byte("{}")
		}
		changes = string(b)
	}
	outcome := "success"
	if e.Err != nil {
		outcome = "failure"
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
