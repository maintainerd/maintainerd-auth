package oauth

import (
	"context"
	"log/slog"
	"time"

	"gorm.io/gorm"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
)

// cleanupLockKey is the advisory lock that keeps cleanup on one replica.
const cleanupLockKey int64 = 0x6d61696e74636c6e // "maintcln"

// CleanupLock runs fn only on the replica that wins the cleanup lock; it
// reports whether fn ran.
type CleanupLock func(ctx context.Context, fn func()) (bool, error)

// NewCleanupLock is the advisory lock that keeps cleanup on one replica
// (DAT-008), built by the composition root so the runner takes no *gorm.DB.
func NewCleanupLock(db *gorm.DB) CleanupLock {
	return func(ctx context.Context, fn func()) (bool, error) {
		return database.RunExclusive(ctx, db, cleanupLockKey, fn)
	}
}

// defaultRefreshReuseWindow backs up an unset window; keep it equal to the
// REFRESH_TOKEN_REUSE_WINDOW default in platform/config (a domain may not import it, R20).
const defaultRefreshReuseWindow = 24 * time.Hour

// ExpiredRowPurges are the purges of oauth's own short-lived tables, each
// through oauth's own repository. The composition root builds them and hands
// them to the cleanup runner with the other domains' purges (ARC-004, ARC-014).
// reuseWindow is how long a revoked refresh token stays for reuse detection
// (DAT-022); zero or less means defaultRefreshReuseWindow, never
// "delete at once".
func ExpiredRowPurges(db *gorm.DB, reuseWindow time.Duration) []database.ExpiredRowPurge {
	if reuseWindow <= 0 {
		reuseWindow = defaultRefreshReuseWindow
	}
	authCodeRepo := NewOAuthAuthorizationCodeRepository(db)
	refreshTokenRepo := NewOAuthRefreshTokenRepository(db)
	consentChallengeRepo := NewOAuthConsentChallengeRepository(db)
	parRequestRepo := NewOAuthPARRequestRepository(db)
	cibaRequestRepo := NewOAuthCIBARequestRepository(db)
	deviceCodeRepo := NewOAuthDeviceCodeRepository(db)
	authorizeRequestRepo := NewOAuthAuthorizeRequestRepository(db)
	brokerSessionRepo := NewOAuthBrokerSessionRepository(db)
	revocationRepo := NewOAuthTokenRevocationRepository(db)
	dpopNonceRepo := NewOAuthDPoPNonceRepository(db)
	return []database.ExpiredRowPurge{
		{Table: "oauth_authorization_codes", Purge: func(ctx context.Context, now time.Time) (int64, error) { return authCodeRepo.DeleteExpired(ctx, now) }},
		{Table: "oauth_refresh_tokens", Purge: func(ctx context.Context, now time.Time) (int64, error) {
			return refreshTokenRepo.DeleteExpired(ctx, now, now.Add(-reuseWindow))
		}},
		{Table: "oauth_consent_challenges", Purge: func(ctx context.Context, now time.Time) (int64, error) {
			return consentChallengeRepo.DeleteExpired(ctx, now)
		}},
		{Table: "oauth_par_requests", Purge: func(ctx context.Context, now time.Time) (int64, error) { return parRequestRepo.DeleteExpired(ctx, now) }},
		{Table: "oauth_ciba_requests", Purge: func(ctx context.Context, now time.Time) (int64, error) {
			return cibaRequestRepo.DeleteExpired(ctx, now)
		}},
		{Table: "oauth_device_codes", Purge: func(ctx context.Context, now time.Time) (int64, error) { return deviceCodeRepo.DeleteExpired(ctx, now) }},
		{Table: "oauth_authorize_requests", Purge: func(ctx context.Context, now time.Time) (int64, error) {
			return authorizeRequestRepo.DeleteExpired(ctx, now)
		}},
		{Table: "oauth_token_revocations", Purge: func(ctx context.Context, _ time.Time) (int64, error) { return revocationRepo.DeleteExpired(ctx) }},
		{Table: "oauth_dpop_nonces", Purge: func(ctx context.Context, _ time.Time) (int64, error) { return dpopNonceRepo.DeleteExpired(ctx) }},
		{Table: "oauth_broker_sessions", Purge: func(ctx context.Context, now time.Time) (int64, error) {
			return brokerSessionRepo.DeleteExpired(ctx, now)
		}},
	}
}

// StartCleanupRunner runs purges on every interval until ctx is cancelled,
// on one replica at a time. The composition root supplies oauth's purges and
// the other domains', each through the table owner's repository (ARC-004). It
// blocks; run it in its own goroutine.
func StartCleanupRunner(ctx context.Context, lock CleanupLock, interval time.Duration, purges []database.ExpiredRowPurge) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			// One replica per tick: N replicas ran every delete N times (DAT-008).
			ran, err := lock(ctx, func() {
				now := time.Now()
				for _, p := range purges {
					n, err := p.Purge(ctx, now)
					logCleanup(ctx, p.Table, n, err)
				}
			})
			if err != nil {
				slog.WarnContext(ctx, "cleanup runner: advisory lock failed", "error", err)
			} else if !ran {
				slog.DebugContext(ctx, "cleanup runner: another replica holds the cleanup lock")
			}
		}
	}
}

func logCleanup(ctx context.Context, table string, deleted int64, err error) {
	if err != nil {
		slog.WarnContext(ctx, "cleanup runner: delete failed", "table", table, "error", err)
	} else if deleted > 0 {
		slog.InfoContext(ctx, "cleanup runner: cleaned expired rows", "table", table, "count", deleted)
	}
}
