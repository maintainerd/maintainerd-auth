//go:build integration

package repository_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/authn"
	"github.com/maintainerd/maintainerd-auth/internal/invite"
	"github.com/maintainerd/maintainerd-auth/internal/oauth"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
)

func insertID(t *testing.T, sql string, args ...any) int64 {
	t.Helper()
	var id int64
	require.NoError(t, env.DB.Raw(sql, args...).Scan(&id).Error, sql)
	require.NotZero(t, id, sql)
	return id
}

func rowExists(t *testing.T, table, col string, id int64) bool {
	t.Helper()
	var n int64
	require.NoError(t, env.DB.Raw(`SELECT count(*) FROM `+table+` WHERE `+col+` = ?`, id).Scan(&n).Error)
	return n == 1
}

func seedIdP(t *testing.T, tenant int64) int64 {
	t.Helper()
	return insertID(t, `INSERT INTO identity_providers (identity_provider_uuid, tenant_id, name, display_name, provider, provider_type)
		VALUES (gen_random_uuid(), ?, 'up', 'Upstream', 'auth0', 'enterprise') RETURNING identity_provider_id`, tenant)
}

// TestCIBA_ConsumeApprovedOnce (TST-012 case 5, repository level): ten polls
// racing on one approved CIBA request redeem it exactly once; a request that
// was never approved cannot be redeemed at all. The HTTP poll race waits on
// the CIBA client bug tracked under TST-014.
func TestCIBA_ConsumeApprovedOnce(t *testing.T) {
	a := seedTenant(t)
	repo := oauth.NewOAuthCIBARequestRepository(env.DB)
	ciba := func(status string) int64 {
		return insertID(t, `INSERT INTO oauth_ciba_requests (auth_req_id_hash, client_id, tenant_id, user_id, status, expires_at)
			VALUES (?, ?, ?, ?, ?, now() + interval '5 minutes') RETURNING oauth_ciba_request_id`,
			"h-"+uuid.NewString(), a.client, a.tenant, a.user, status)
	}
	approved := ciba("approved")
	var wins, conflicts atomic.Int32
	race(10, func() {
		err := repo.ConsumeApproved(context.Background(), approved)
		var c *apperror.ConflictError
		switch {
		case err == nil:
			wins.Add(1)
		case errors.As(err, &c):
			conflicts.Add(1)
		}
	})
	assert.Equal(t, int32(1), wins.Load())
	assert.Equal(t, int32(9), conflicts.Load())

	var c *apperror.ConflictError
	assert.ErrorAs(t, repo.ConsumeApproved(context.Background(), ciba("pending")), &c, "a pending request is not redeemable")
}

// TestDPoPNonce_ConsumeOnce (TST-012 case 7, repository level): one server
// nonce presented by twenty requests at once is accepted exactly once; an
// expired or unknown nonce is never accepted.
func TestDPoPNonce_ConsumeOnce(t *testing.T) {
	a := seedTenant(t)
	repo := oauth.NewOAuthDPoPNonceRepository(env.DB)
	ctx := context.Background()
	live, expired := "n-"+uuid.NewString(), "n-"+uuid.NewString()
	require.NoError(t, repo.SaveNonce(ctx, a.tenant, a.client, live, time.Now().Add(time.Minute)))
	require.NoError(t, repo.SaveNonce(ctx, a.tenant, a.client, expired, time.Now().Add(-time.Second)))

	var wins, errs atomic.Int32
	race(20, func() {
		ok, err := repo.ConsumeNonce(ctx, live)
		if err != nil {
			errs.Add(1)
		}
		if ok {
			wins.Add(1)
		}
	})
	assert.Zero(t, errs.Load())
	assert.Equal(t, int32(1), wins.Load())

	for name, nonce := range map[string]string{"expired": expired, "unknown": "n-" + uuid.NewString()} {
		ok, err := repo.ConsumeNonce(ctx, nonce)
		require.NoError(t, err)
		assert.False(t, ok, "%s nonce must not be accepted", name)
	}
}

// TestInvite_MarkAsUsedOnce (TST-012 case 10, invite): ten acceptances of one
// invite race; exactly one wins, the rest get ErrInviteAlreadyUsed, and a
// revoked invite cannot be accepted.
func TestInvite_MarkAsUsedOnce(t *testing.T) {
	a := seedTenant(t)
	repo := invite.NewInviteRepository(env.DB)
	newInvite := func(status string) uuid.UUID {
		id := uuid.New()
		require.NoError(t, env.DB.Exec(`INSERT INTO invites (invite_uuid, tenant_id, client_id, invited_email, invite_token, status, expires_at)
			VALUES (?, ?, ?, 'x@invite.test', ?, ?, now() + interval '1 day')`, id, a.tenant, a.client, "tok-"+uuid.NewString(), status).Error)
		return id
	}
	pending := newInvite("pending")
	var wins, used atomic.Int32
	race(10, func() {
		err := repo.MarkAsUsed(context.Background(), pending)
		switch {
		case err == nil:
			wins.Add(1)
		case errors.Is(err, invite.ErrInviteAlreadyUsed):
			used.Add(1)
		}
	})
	assert.Equal(t, int32(1), wins.Load())
	assert.Equal(t, int32(9), used.Load())
	var status string
	require.NoError(t, env.DB.Raw(`SELECT status FROM invites WHERE invite_uuid = ? AND used_at IS NOT NULL`, pending).Scan(&status).Error)
	assert.Equal(t, "accepted", status)

	assert.ErrorIs(t, repo.MarkAsUsed(context.Background(), newInvite("revoked")), invite.ErrInviteAlreadyUsed)
}

// TestAccountLink_MarkUsedOnce (TST-012 case 10, account link): ten
// confirmations of one confirmed link request race; exactly one transitions
// it to used. A pending (unconfirmed) request cannot be used.
func TestAccountLink_MarkUsedOnce(t *testing.T) {
	a := seedTenant(t)
	idp := seedIdP(t, a.tenant)
	repo := authn.NewAccountLinkRequestRepository(env.DB)
	link := func(status string) int64 {
		return insertID(t, `INSERT INTO account_link_requests (tenant_id, existing_user_id, identity_provider_id, provider_name, provider_subject, status, confirmation_token, expires_at)
			VALUES (?, ?, ?, 'up', 'sub-1', ?, ?, now() + interval '10 minutes') RETURNING account_link_request_id`,
			a.tenant, a.user, idp, status, "ct-"+uuid.NewString())
	}
	confirmed := link("confirmed")
	var wins, errs atomic.Int32
	race(10, func() {
		n, err := repo.MarkUsed(context.Background(), confirmed, time.Now())
		if err != nil {
			errs.Add(1)
		}
		if n == 1 {
			wins.Add(1)
		}
	})
	assert.Zero(t, errs.Load())
	assert.Equal(t, int32(1), wins.Load())

	n, err := repo.MarkUsed(context.Background(), link("pending"), time.Now())
	require.NoError(t, err)
	assert.Zero(t, n, "an unconfirmed request is not usable")
}

// TestBrokerSession_ConsumeOnceAndSweep (TST-012 case 13, broker sessions):
// concurrent upstream callbacks consume one broker session once, and the
// sweeper deletes only expired sessions, idempotently.
func TestBrokerSession_ConsumeOnceAndSweep(t *testing.T) {
	a := seedTenant(t)
	idp := seedIdP(t, a.tenant)
	repo := oauth.NewOAuthBrokerSessionRepository(env.DB)
	session := func(expires string) int64 {
		return insertID(t, `INSERT INTO oauth_broker_sessions (tenant_id, client_id, identity_provider_id, identity_provider_identifier,
			app_redirect_uri, idp_state, idp_pkce_verifier, expires_at)
			VALUES (?, ?, ?, 'up', 'https://app.example/cb', ?, 'verifier', now() + ?::interval) RETURNING oauth_broker_session_id`,
			a.tenant, a.client, idp, "st-"+uuid.NewString(), expires)
	}
	live := session("10 minutes")
	var wins, consumed atomic.Int32
	race(10, func() {
		err := repo.Consume(context.Background(), live, time.Now())
		switch {
		case err == nil:
			wins.Add(1)
		case errors.Is(err, oauth.ErrAlreadyConsumed):
			consumed.Add(1)
		}
	})
	assert.Equal(t, int32(1), wins.Load())
	assert.Equal(t, int32(9), consumed.Load())

	dead := session("-1 minute")
	for pass := 0; pass < 2; pass++ {
		_, err := repo.DeleteExpired(context.Background(), time.Now())
		require.NoError(t, err)
		assert.True(t, rowExists(t, "oauth_broker_sessions", "oauth_broker_session_id", live), "pass %d: a live session survives", pass)
		assert.False(t, rowExists(t, "oauth_broker_sessions", "oauth_broker_session_id", dead), "pass %d: the expired one is gone", pass)
	}
}

// TestCleanupRunner_PurgesOnlyExpired (TST-012 case 13, CleanupRunner): the
// real runner, on its ticker and advisory lock, removes expired PAR requests,
// DPoP nonces, CIBA requests and broker sessions and leaves the live ones.
func TestCleanupRunner_PurgesOnlyExpired(t *testing.T) {
	a := seedTenant(t)
	idp := seedIdP(t, a.tenant)
	type row struct{ table, col string }
	rows := map[row][2]int64{} // [live, expired]
	for _, interval := range []string{"10 minutes", "-1 minute"} {
		par := insertID(t, `INSERT INTO oauth_par_requests (request_uri_hash, client_id, tenant_id, redirect_uri, code_challenge, expires_at)
			VALUES (?, ?, ?, 'https://app.example/cb', 'c', now() + ?::interval) RETURNING oauth_par_request_id`, "h-"+uuid.NewString(), a.client, a.tenant, interval)
		nonce := insertID(t, `INSERT INTO oauth_dpop_nonces (tenant_id, client_id, nonce, expires_at)
			VALUES (?, ?, ?, now() + ?::interval) RETURNING oauth_dpop_nonce_id`, a.tenant, a.client, "n-"+uuid.NewString(), interval)
		ciba := insertID(t, `INSERT INTO oauth_ciba_requests (auth_req_id_hash, client_id, tenant_id, expires_at)
			VALUES (?, ?, ?, now() + ?::interval) RETURNING oauth_ciba_request_id`, "h-"+uuid.NewString(), a.client, a.tenant, interval)
		broker := insertID(t, `INSERT INTO oauth_broker_sessions (tenant_id, client_id, identity_provider_id, identity_provider_identifier,
			app_redirect_uri, idp_state, idp_pkce_verifier, expires_at)
			VALUES (?, ?, ?, 'up', 'https://app.example/cb', ?, 'v', now() + ?::interval) RETURNING oauth_broker_session_id`,
			a.tenant, a.client, idp, "st-"+uuid.NewString(), interval)
		i := 0
		if interval != "10 minutes" {
			i = 1
		}
		for r, id := range map[row]int64{
			{"oauth_par_requests", "oauth_par_request_id"}:       par,
			{"oauth_dpop_nonces", "oauth_dpop_nonce_id"}:         nonce,
			{"oauth_ciba_requests", "oauth_ciba_request_id"}:     ciba,
			{"oauth_broker_sessions", "oauth_broker_session_id"}: broker,
		} {
			v := rows[r]
			v[i] = id
			rows[r] = v
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		oauth.StartCleanupRunner(ctx, oauth.NewCleanupLock(env.DB), 20*time.Millisecond, oauth.ExpiredRowPurges(env.DB, 0))
	}()
	require.Eventually(t, func() bool {
		for r, ids := range rows {
			if rowExists(t, r.table, r.col, ids[1]) {
				return false
			}
		}
		return true
	}, 10*time.Second, 50*time.Millisecond, "the runner purges every expired row")
	cancel()
	<-done
	for r, ids := range rows {
		assert.True(t, rowExists(t, r.table, r.col, ids[0]), "%s: a live row survives the runner", r.table)
	}
}
