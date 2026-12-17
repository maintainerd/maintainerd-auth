//go:build integration

package repository_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/mfa"
	"github.com/maintainerd/maintainerd-auth/internal/notifier"
	"github.com/maintainerd/maintainerd-auth/internal/oauth"
)

type refreshRow struct {
	id      int64
	family  uuid.UUID
	session uuid.UUID
}

func insertRefresh(t *testing.T, tr tenantRows, user, client int64, family, session uuid.UUID, expires time.Time) refreshRow {
	t.Helper()
	var id int64
	require.NoError(t, env.DB.Raw(`INSERT INTO oauth_refresh_tokens (token_hash, family_id, client_id, user_id, tenant_id, expires_at, user_session_uuid)
		VALUES (?, ?, ?, ?, ?, ?, ?) RETURNING oauth_refresh_token_id`,
		uuid.NewString(), family, client, user, tr.tenant, expires, session).Scan(&id).Error)
	return refreshRow{id, family, session}
}

func revoked(t *testing.T, id int64) bool {
	t.Helper()
	var r bool
	require.NoError(t, env.DB.Raw(`SELECT is_revoked FROM oauth_refresh_tokens WHERE oauth_refresh_token_id = ?`, id).Scan(&r).Error)
	return r
}

// TestRefreshRevocation_ScopesToItsRows (TST-012 case 14): each bulk revoke
// touches only its own rows; other users, clients, sessions, families and
// tenants are untouched.
func TestRefreshRevocation_ScopesToItsRows(t *testing.T) {
	a, b := seedTenant(t), seedTenant(t)
	repo := oauth.NewOAuthRefreshTokenRepository(env.DB)
	later := time.Now().Add(time.Hour)
	var otherUser int64
	require.NoError(t, env.DB.Raw(`INSERT INTO users (user_uuid, tenant_id, username) VALUES (gen_random_uuid(), ?, ?) RETURNING user_id`,
		a.tenant, "u2-"+uuid.NewString()[:8]).Scan(&otherUser).Error)

	fam, sess := uuid.New(), uuid.New()
	target := insertRefresh(t, a, a.user, a.client, fam, sess, later)
	sameFamily := insertRefresh(t, a, a.user, a.client, fam, uuid.New(), later)
	otherSession := insertRefresh(t, a, a.user, a.client, uuid.New(), uuid.New(), later)
	otherUserRow := insertRefresh(t, a, otherUser, a.client, uuid.New(), uuid.New(), later)
	otherTenant := insertRefresh(t, b, b.user, b.client, uuid.New(), sess, later) // same session id, other tenant row

	n, err := repo.RevokeBySession(context.Background(), sess)
	require.NoError(t, err)
	assert.True(t, revoked(t, target.id))
	assert.False(t, revoked(t, sameFamily.id), "RevokeBySession leaves other sessions of the family")
	assert.False(t, revoked(t, otherSession.id))
	assert.False(t, revoked(t, otherUserRow.id))
	assert.Equal(t, int64(2), n, "the session's rows only (the other tenant's row shares the uuid by construction)")
	_ = otherTenant

	n, err = repo.RevokeByFamily(context.Background(), fam)
	require.NoError(t, err)
	assert.Equal(t, int64(1), n, "only the family's remaining live row")
	assert.True(t, revoked(t, sameFamily.id))
	assert.False(t, revoked(t, otherSession.id))

	_, err = repo.RevokeByUserAndClient(context.Background(), a.user, a.client)
	require.NoError(t, err)
	assert.True(t, revoked(t, otherSession.id))
	assert.False(t, revoked(t, otherUserRow.id), "another user of the same client is untouched")

	fresh := insertRefresh(t, b, b.user, b.client, uuid.New(), uuid.New(), later)
	_, err = repo.RevokeByUserID(context.Background(), a.user)
	require.NoError(t, err)
	assert.False(t, revoked(t, fresh.id), "another tenant's user is untouched")
}

// TestSweepers_DeleteOnlyExpired (TST-012 case 13): the cleanup sweepers
// delete expired rows only and are idempotent.
func TestSweepers_DeleteOnlyExpired(t *testing.T) {
	a := seedTenant(t)
	refresh := oauth.NewOAuthRefreshTokenRepository(env.DB)
	live := insertRefresh(t, a, a.user, a.client, uuid.New(), uuid.New(), time.Now().Add(time.Hour))
	dead := insertRefresh(t, a, a.user, a.client, uuid.New(), uuid.New(), time.Now().Add(-time.Hour))
	exists := func(table, col string, id int64) bool {
		var n int64
		require.NoError(t, env.DB.Raw(`SELECT count(*) FROM `+table+` WHERE `+col+` = ?`, id).Scan(&n).Error)
		return n == 1
	}
	for i := 0; i < 2; i++ { // the second pass finds nothing more to do
		_, err := refresh.DeleteExpired(context.Background(), time.Now(), time.Now().Add(-24*time.Hour))
		require.NoError(t, err)
		assert.True(t, exists("oauth_refresh_tokens", "oauth_refresh_token_id", live.id))
		assert.False(t, exists("oauth_refresh_tokens", "oauth_refresh_token_id", dead.id))
	}

	otps := notifier.NewUserOTPRepository(env.DB)
	liveOTP := insertOTP(t, a.user, "sms", "+15555550150", time.Now().Add(time.Hour))
	deadOTP := insertOTP(t, a.user, "sms", "+15555550150", time.Now().Add(-time.Hour))
	for i := 0; i < 2; i++ {
		_, err := otps.DeleteExpired(context.Background(), time.Now())
		require.NoError(t, err)
		assert.True(t, exists("user_otps", "user_otp_id", liveOTP))
		assert.False(t, exists("user_otps", "user_otp_id", deadOTP))
	}
}

// TestWebAuthnChallenge_ConcurrentConsume (TST-012 case 9): many requests
// consuming one challenge at once, exactly one wins.
func TestWebAuthnChallenge_ConcurrentConsume(t *testing.T) {
	a := seedTenant(t)
	repo := mfa.NewWebAuthnChallengeRepository(env.DB)
	c := uuid.NewString()
	require.NoError(t, env.DB.Exec(`INSERT INTO webauthn_challenges (tenant_id, user_id, challenge, operation, rp_id, expires_at)
		VALUES (?, ?, ?, 'authentication', 'example.test', now() + interval '5 minutes')`, a.tenant, a.user, c).Error)
	var wins atomic.Int32
	race(20, func() {
		if repo.Consume(context.Background(), c, "authentication") == nil {
			wins.Add(1)
		}
	})
	assert.Equal(t, int32(1), wins.Load())
}

// TestRefreshPurge_RevokedRowsPastTheReuseWindow (DAT-022): the purge removes
// revoked rows older than the window and keeps recent revoked rows, the live
// (newest) row of a family, and revoked rows without a revoked_at.
func TestRefreshPurge_RevokedRowsPastTheReuseWindow(t *testing.T) {
	a := seedTenant(t)
	repo := oauth.NewOAuthRefreshTokenRepository(env.DB)
	later := time.Now().Add(time.Hour)
	fam := uuid.New()
	old1 := insertRefresh(t, a, a.user, a.client, fam, uuid.New(), later)
	old2 := insertRefresh(t, a, a.user, a.client, fam, uuid.New(), later)
	recent := insertRefresh(t, a, a.user, a.client, fam, uuid.New(), later)
	live := insertRefresh(t, a, a.user, a.client, fam, uuid.New(), later)
	noStamp := insertRefresh(t, a, a.user, a.client, uuid.New(), uuid.New(), later)
	unrevokedOld := insertRefresh(t, a, a.user, a.client, uuid.New(), uuid.New(), later)
	revokeAt := func(id int64, at any) {
		require.NoError(t, env.DB.Exec(`UPDATE oauth_refresh_tokens SET is_revoked = true, revoked_at = ? WHERE oauth_refresh_token_id = ?`, at, id).Error)
	}
	revokeAt(old1.id, time.Now().Add(-48*time.Hour))
	revokeAt(old2.id, time.Now().Add(-25*time.Hour))
	revokeAt(recent.id, time.Now().Add(-time.Hour))
	revokeAt(noStamp.id, nil)
	require.NoError(t, env.DB.Exec(`UPDATE oauth_refresh_tokens SET created_at = now() - interval '30 days' WHERE oauth_refresh_token_id = ?`, unrevokedOld.id).Error)

	n, err := repo.DeleteExpired(context.Background(), time.Now().Add(-100*24*time.Hour), time.Now().Add(-24*time.Hour))
	require.NoError(t, err)
	assert.GreaterOrEqual(t, n, int64(2))

	exists := func(id int64) bool {
		var c int64
		require.NoError(t, env.DB.Raw(`SELECT count(*) FROM oauth_refresh_tokens WHERE oauth_refresh_token_id = ?`, id).Scan(&c).Error)
		return c == 1
	}
	assert.False(t, exists(old1.id))
	assert.False(t, exists(old2.id))
	assert.True(t, exists(recent.id), "revoked inside the window")
	assert.True(t, exists(live.id), "newest, unrevoked row of the family")
	assert.True(t, exists(noStamp.id), "no revoked_at: left to the expiry purge")
	assert.True(t, exists(unrevokedOld.id), "an unrevoked, unexpired row is never purged")
}
