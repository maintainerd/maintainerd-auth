package oauth

import (
	"context"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/cache"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/telemetry"
)

// JTIRevocations is the authoritative revocation store the checker asks.
type JTIRevocations interface {
	IsRevokedByJTI(ctx context.Context, jti string) (bool, error)
}

// jtiFallbackLogEvery spaces the outage warning out; the counter counts every
// fallback, the log only says an outage is on.
const jtiFallbackLogEvery = time.Minute

// NewJTIChecker is the revocation check behind every access-token validation
// (PLT-034). A Redis hit answers at once; a miss or a Redis error asks
// Postgres, which holds every access-token revocation. A Redis outage therefore
// neither refuses every token nor lets a revoked one through, and a flushed
// Redis revives nothing. If Postgres fails too, the check fails closed.
func NewJTIChecker(denylist cache.JTIDenylister, revocations JTIRevocations) jwt.JTIDenylistChecker {
	var lastLog atomic.Int64
	return func(ctx context.Context, jti string) (bool, error) {
		denied, err := denylist.IsJTIDenied(ctx, jti)
		if err == nil && denied {
			return true, nil
		}
		if err != nil {
			telemetry.RecordJTIDenylistFallback(ctx)
			now := time.Now().UnixNano()
			if last := lastLog.Load(); now-last >= int64(jtiFallbackLogEvery) && lastLog.CompareAndSwap(last, now) {
				slog.WarnContext(ctx, "jti denylist unavailable; checking token revocation in Postgres", "error", err)
			}
		}
		return revocations.IsRevokedByJTI(ctx, jti)
	}
}
