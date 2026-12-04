package app

import (
	"context"
	"time"

	"gorm.io/gorm"

	"github.com/maintainerd/maintainerd-auth/internal/authn"
	"github.com/maintainerd/maintainerd-auth/internal/invite"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/user"
)

// expiredRowPurges are the short-lived-table purges the oauth cleanup runner
// runs for other domains, each through the table owner's repository, so the
// runner no longer builds those domains' repositories itself (ARC-004).
func expiredRowPurges(r *repos, db *gorm.DB) []database.ExpiredRowPurge {
	trustedDevices := user.NewUserTrustedDeviceRepository(db)
	return []database.ExpiredRowPurge{
		{Table: "user_tokens", Purge: func(ctx context.Context, now time.Time) (int64, error) {
			return 0, r.userTokenRepo.DeleteExpiredTokens(ctx, now)
		}},
		{Table: "user_otps", Purge: r.smsOtpRepo.DeleteExpired},
		{Table: "invites", Purge: func(ctx context.Context, now time.Time) (int64, error) {
			return r.inviteRepo.DeleteExpired(ctx, now.Add(-invite.ExpiredInviteRetention))
		}},
		{Table: "webauthn_challenges", Purge: func(ctx context.Context, _ time.Time) (int64, error) {
			return r.webauthnChallengeRepo.DeleteExpired(ctx)
		}},
		{Table: "account_link_requests", Purge: func(ctx context.Context, now time.Time) (int64, error) {
			return r.accountLinkRequestRepo.ExpireStale(ctx, now)
		}},
		{Table: "user_sessions", Purge: func(ctx context.Context, _ time.Time) (int64, error) { return r.userSessionRepo.DeleteExpired(ctx) }},
		{Table: "user_trusted_devices", Purge: func(ctx context.Context, _ time.Time) (int64, error) { return trustedDevices.DeleteExpired(ctx) }},
		{Table: "user_lockouts (reset)", Purge: func(ctx context.Context, _ time.Time) (int64, error) {
			return r.userLockoutRepo.ResetExpiredLockouts(ctx)
		}},
		{Table: "user_lockouts (stale)", Purge: func(ctx context.Context, now time.Time) (int64, error) {
			return r.userLockoutRepo.DeleteStale(ctx, now.Add(-authn.StaleLockoutAge))
		}},
		{Table: "account_link_requests", Purge: func(ctx context.Context, now time.Time) (int64, error) {
			return r.accountLinkRequestRepo.DeleteExpired(ctx, now.Add(-authn.ExpiredLinkRequestRetention))
		}},
	}
}
