package dashboard

import (
	"context"
	"time"
)

// StatusCounter counts one domain's live rows in a tenant, served by the
// owning service; status "" counts them all.
type StatusCounter interface {
	CountByStatus(ctx context.Context, tenantID int64, status string) (int64, error)
}

// AuthEventCounter counts a tenant's auth events of one type since a time,
// served by authevent.AuthEventService.
type AuthEventCounter interface {
	CountByEventTypeSince(ctx context.Context, eventType string, tenantID int64, since time.Time) (int64, error)
}
