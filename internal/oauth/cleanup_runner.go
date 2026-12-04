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

// oauthExpiredRowPurges are the purges of oauth's own short-lived tables.
func oauthExpiredRowPurges(db *gorm.DB) []database.ExpiredRowPurge {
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
			return refreshTokenRepo.DeleteExpired(ctx, now)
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

// StartCleanupRunner deletes expired short-lived rows on every interval until
// ctx is cancelled: oauth's own tables, then the purges other domains supply
// from their own repositories through the composition root (ARC-004). It
// blocks; run it in its own goroutine.
func StartCleanupRunner(ctx context.Context, db *gorm.DB, interval time.Duration, others []database.ExpiredRowPurge) {
	purges := append(oauthExpiredRowPurges(db), others...)

	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			// One replica per tick: N replicas ran every delete N times (DAT-008).
			ran, err := database.RunExclusive(ctx, db, cleanupLockKey, func() {
				now := time.Now()
				for _, p := range purges {
					n, err := p.Purge(ctx, now)
					logCleanup(p.Table, n, err)
				}
			})
			if err != nil {
				slog.Warn("cleanup runner: advisory lock failed", "err", err)
			} else if !ran {
				slog.Debug("cleanup runner: another replica holds the cleanup lock")
			}
		}
	}
}

func logCleanup(table string, deleted int64, err error) {
	if err != nil {
		slog.Warn("cleanup runner: delete failed", "table", table, "err", err)
	} else if deleted > 0 {
		slog.Info("cleanup runner: cleaned expired rows", "table", table, "count", deleted)
	}
}
