package app

import (
	"context"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/maintainerd/maintainerd-auth/internal/oauth"
	"github.com/maintainerd/maintainerd-auth/internal/user"
)

// refreshRevokerAdapter binds the OAuth refresh-token store to the authn and
// user packages.
//
// Those packages cannot import internal/oauth — oauth already imports both, so
// the edge would be a cycle. Each declares its own minimal RefreshTokenRevoker
// interface and this adapter, in internal/app (which imports everything),
// supplies the real repository.
//
// It exists at all because revoking sessions was never enough: a refresh token
// is a long-lived credential that survives its session, so logout, password
// change, password reset and "sign out everywhere" all dropped session rows
// while the refresh token kept minting fresh access tokens. Which tokens go is
// deliberately scoped by the caller — RevokeBySession for an ordinary logout
// (one browser), RevokeByUserID only for an explicit "everywhere" act or a
// credential change.
type refreshRevokerAdapter struct {
	tokens oauth.OAuthRefreshTokenRepository
}

func (a refreshRevokerAdapter) RevokeByUserID(ctx context.Context, userID int64) (int64, error) {
	return a.tokens.RevokeByUserID(ctx, userID)
}

func (a refreshRevokerAdapter) RevokeBySession(ctx context.Context, sessionUUID uuid.UUID) (int64, error) {
	return a.tokens.RevokeBySession(ctx, sessionUUID)
}

// WithTx lets a password change and its revocation commit or roll back
// together. The repository returns its own concrete type, which cannot satisfy
// an interface method declared to return user.RefreshTokenRevoker, so the
// conversion happens here rather than widening the oauth contract.
func (a refreshRevokerAdapter) WithTx(tx *gorm.DB) user.RefreshTokenRevoker {
	return refreshRevokerAdapter{tokens: a.tokens.WithTx(tx)}
}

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

func (r logoutNotifyingRefreshRepo) WithTx(tx *gorm.DB) oauth.OAuthRefreshTokenRepository {
	return logoutNotifyingRefreshRepo{OAuthRefreshTokenRepository: r.OAuthRefreshTokenRepository.WithTx(tx), notifier: r.notifier}
}
