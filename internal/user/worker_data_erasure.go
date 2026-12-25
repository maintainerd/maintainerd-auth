package user

import (
	"context"
	"log/slog"
	"time"
)

// StartDataErasureWorker runs ProcessPendingErasureRequests on an interval until
// ctx is cancelled. It is a background worker distinct from the ephemeral-row
// cleanup runner.
func StartDataErasureWorker(ctx context.Context, svc DataErasureService, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := svc.ProcessPendingErasureRequests(ctx); err != nil {
				slog.WarnContext(ctx, "erasure worker: process pending failed", "error", err)
			}
		}
	}
}
