package app

import (
	"context"

	"github.com/google/uuid"

	"github.com/maintainerd/maintainerd-auth/internal/oauth"
)

// logoutNotifyingRefreshRepo is the refresh-token repository that also sends
// the back-channel logout (OAU-021). Every session end — authn logout,
// "sign out everywhere", password change and reset, account disable,
// RP-initiated logout — revokes the session's refresh tokens through
// RevokeBySession or RevokeByUserID, so that is where the relying parties of
// the ended session(s) are told.
type logoutNotifyingRefreshRepo struct {
	oauth.OAuthRefreshTokenRepository
	notifier oauth.BackchannelLogoutNotifier
}

func (r logoutNotifyingRefreshRepo) RevokeBySession(ctx context.Context, sessionUUID uuid.UUID) (int64, error) {
	r.notifier.SessionEnded(context.Background(), sessionUUID)
	return r.OAuthRefreshTokenRepository.RevokeBySession(ctx, sessionUUID)
}

func (r logoutNotifyingRefreshRepo) RevokeByUserID(ctx context.Context, userID int64) (int64, error) {
	r.notifier.UserSessionsEnded(context.Background(), userID)
	return r.OAuthRefreshTokenRepository.RevokeByUserID(ctx, userID)
}
