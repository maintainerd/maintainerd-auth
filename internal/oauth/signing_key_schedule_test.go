package oauth

import (
	"context"
	"errors"
	"regexp"
	"sync/atomic"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
)

// elapse moves the key set d into the past, as if d had passed, and reloads
// it: syncSigningKeys and the retire guard read the real clock.
func elapse(t *testing.T, repo *fakeSigningKeyRepo, d time.Duration) {
	t.Helper()
	for i := range repo.keys {
		repo.keys[i].CreatedAt = repo.keys[i].CreatedAt.Add(-d)
	}
	require.NoError(t, syncSigningKeys(context.Background(), repo))
}

// PLT-039: scheduled rotation publishes the next key before it signs, and a
// superseded key stays published until every token it signed has expired.
func TestRotateIfDue_OverlapWindows(t *testing.T) {
	ctx := context.Background()
	const period = 30 * 24 * time.Hour
	env := envKeyRow(t, time.Now().Add(-period+time.Minute))
	repo := &fakeSigningKeyRepo{keys: []SigningKey{env}}
	require.NoError(t, syncSigningKeys(ctx, repo))
	beforeRotation := mintTestAccessToken(t)

	// Not due yet: nothing happens, however often the worker looks.
	kid, err := rotateIfDue(ctx, repo, period, time.Now())
	require.NoError(t, err)
	assert.Empty(t, kid)
	assert.Empty(t, repo.created)

	// Day 30: the next key is published, and does not sign yet.
	elapse(t, repo, time.Minute)
	next, err := rotateIfDue(ctx, repo, period, time.Now())
	require.NoError(t, err)
	require.NotEmpty(t, next)
	require.Len(t, repo.created, 1)
	assert.WithinDuration(t, time.Now().Add(signingKeyPublishLead), repo.created[0].CreatedAt, time.Minute)
	assert.True(t, jwksKIDs(t, repo)[next], "the next key must be in JWKS before it signs")
	assert.Equal(t, env.KID, tokenKID(t, mintTestAccessToken(t)), "a published key must not sign yet")
	signing, err := newKeyRotationSvc(t, KeyRotationServiceDeps{Repo: repo}).GetActiveSigningKey(ctx, 0)
	require.NoError(t, err)
	assert.Equal(t, env.KID, signing.KID)

	// While it waits, the worker does not publish another.
	kid, err = rotateIfDue(ctx, repo, period, time.Now())
	require.NoError(t, err)
	assert.Empty(t, kid)

	// Just before the lead it still does not sign; after it, it does.
	elapse(t, repo, signingKeyPublishLead-time.Minute)
	assert.Equal(t, env.KID, tokenKID(t, mintTestAccessToken(t)))
	elapse(t, repo, time.Minute)
	assert.Equal(t, next, tokenKID(t, mintTestAccessToken(t)), "the published key signs after the lead")

	// The old key keeps verifying and stays published, and the operator cannot
	// retire it while its tokens may be valid: the overlap the runbook promises.
	_, err = jwt.ValidateTokenWithContext(context.Background(), beforeRotation)
	require.NoError(t, err, "a token signed by the superseded key still validates")
	kids := jwksKIDs(t, repo)
	assert.True(t, kids[env.KID] && kids[next])
	err = newKeyRotationSvc(t, KeyRotationServiceDeps{Repo: repo}).Retire(ctx, env.KID)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "marked compromised")
	assert.Empty(t, repo.retired)

	// The next cycle: the first key stopped signing a period ago, longer than
	// the retention window, so publishing the third key retires it. The key
	// that signs until the third one takes over stays.
	elapse(t, repo, period)
	third, err := rotateIfDue(ctx, repo, period, time.Now())
	require.NoError(t, err)
	require.NotEmpty(t, third)
	assert.Equal(t, []string{env.KID}, repo.retired)
	kids = jwksKIDs(t, repo)
	assert.False(t, kids[env.KID], "a key whose tokens have all expired leaves JWKS")
	assert.True(t, kids[next] && kids[third])
	assert.Equal(t, next, tokenKID(t, mintTestAccessToken(t)))
}

// A period shorter than the retention window keeps every key whose tokens may
// still be valid, however many rotations happen in between.
func TestRotateIfDue_ShortPeriodKeepsKeysForTheRetentionWindow(t *testing.T) {
	ctx := context.Background()
	const period = 24 * time.Hour
	repo := &fakeSigningKeyRepo{keys: []SigningKey{envKeyRow(t, time.Now().Add(-period))}}
	require.NoError(t, syncSigningKeys(ctx, repo))

	for range 3 { // three daily rotations; a period counts from when a key starts signing
		kid, err := rotateIfDue(ctx, repo, period, time.Now())
		require.NoError(t, err)
		require.NotEmpty(t, kid)
		elapse(t, repo, signingKeyPublishLead+period)
	}
	assert.Empty(t, repo.retired, "every superseded key stopped signing less than the retention window ago")
	assert.Len(t, jwksKIDs(t, repo), 4)
}

func TestRotateIfDue_Errors(t *testing.T) {
	ctx := context.Background()
	t.Run("the key set cannot be read", func(t *testing.T) {
		_, err := rotateIfDue(ctx, &fakeSigningKeyRepo{findErr: errors.New("db down")}, time.Hour, time.Now())
		require.ErrorContains(t, err, "query DB")
	})
	t.Run("the next key cannot be stored", func(t *testing.T) {
		repo := &fakeSigningKeyRepo{keys: []SigningKey{envKeyRow(t, time.Now().Add(-2*time.Hour))}, createErr: errors.New("db down")}
		kid, err := rotateIfDue(ctx, repo, time.Hour, time.Now())
		require.ErrorContains(t, err, "store rotated key")
		assert.Empty(t, kid)
	})
}

// A key published ahead verifies on every replica but does not sign, even
// though it is the newest row and its private key is readable.
func TestSyncSigningKeys_KeyPublishedAheadVerifiesOnly(t *testing.T) {
	env := envKeyRow(t, time.Now().Add(-time.Hour))
	ahead, _ := signingKeyRow(t, "next", time.Now().Add(time.Hour))
	require.NoError(t, syncSigningKeys(context.Background(), &fakeSigningKeyRepo{keys: []SigningKey{ahead, env}}))

	assert.Equal(t, env.KID, tokenKID(t, mintTestAccessToken(t)))
	verifies := false
	for _, k := range jwt.GetAllPublicKeys() {
		verifies = verifies || k.KID == "next"
	}
	assert.True(t, verifies, "replicas must verify with a published key")
}

// PLT-039: an operator's retire is refused until the key's tokens have expired.
func TestKeyRotationService_RetireWaitsForTokensToExpire(t *testing.T) {
	ctx := context.Background()
	envKeyRow(t, time.Now())
	stopsAt := func(ago time.Duration) *fakeSigningKeyRepo {
		newer, _ := signingKeyRow(t, "new", time.Now().Add(-ago))
		older, _ := signingKeyRow(t, "old", time.Now().Add(-60*24*time.Hour))
		repo := &fakeSigningKeyRepo{keys: []SigningKey{newer, older}}
		require.NoError(t, syncSigningKeys(ctx, repo))
		return repo
	}

	t.Run("refused inside the window", func(t *testing.T) {
		repo := stopsAt(signingKeyRetentionWindow)
		err := newKeyRotationSvc(t, KeyRotationServiceDeps{Repo: repo}).Retire(ctx, "old")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "tokens may still be valid")
		assert.Empty(t, repo.retired)
	})
	t.Run("allowed after the window and the clock skew", func(t *testing.T) {
		repo := stopsAt(signingKeyRetentionWindow + signingKeyClockSkew + time.Minute)
		require.NoError(t, newKeyRotationSvc(t, KeyRotationServiceDeps{Repo: repo}).Retire(ctx, "old"))
		assert.Equal(t, []string{"old"}, repo.retired)
	})
	t.Run("a key published ahead never signed and can go at once", func(t *testing.T) {
		repo := stopsAt(time.Hour)
		next, _ := signingKeyRow(t, "next", time.Now().Add(time.Hour))
		repo.keys = append([]SigningKey{next}, repo.keys...)
		require.NoError(t, newKeyRotationSvc(t, KeyRotationServiceDeps{Repo: repo}).Retire(ctx, "next"))
		assert.Equal(t, []string{"next"}, repo.retired)
	})
}

// RotateIfDue runs a step only on the replica holding the rotation lock and
// audits what it did as a system action.
func TestKeyRotationService_RotateIfDue(t *testing.T) {
	ctx := context.Background()
	mockDB := func(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
		sqlDB, mock, err := sqlmock.New()
		require.NoError(t, err)
		db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
		require.NoError(t, err)
		return db, mock
	}
	tryLock := regexp.QuoteMeta("SELECT pg_try_advisory_lock($1)")
	unlock := regexp.QuoteMeta("SELECT pg_advisory_unlock($1)")

	t.Run("the lock holder publishes the next key and audits it", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectQuery(tryLock).WithArgs(signingKeyRotationLockKey).WillReturnRows(sqlmock.NewRows([]string{"ok"}).AddRow(true))
		mock.ExpectExec(unlock).WithArgs(signingKeyRotationLockKey).WillReturnResult(sqlmock.NewResult(0, 0))
		logs := &captureAuditLogger{}
		rec, err := auditlog.NewRecorder(logs, nil)
		require.NoError(t, err)
		repo := &fakeSigningKeyRepo{keys: []SigningKey{envKeyRow(t, time.Now().Add(-2*time.Hour))}}

		require.NoError(t, newKeyRotationSvc(t, KeyRotationServiceDeps{Repo: repo, DB: db, Audit: rec}).RotateIfDue(ctx, time.Hour))

		require.Len(t, repo.created, 1)
		require.Len(t, logs.entries, 1)
		assert.Equal(t, "signing_key.scheduled_rotate", logs.entries[0].Action)
		assert.Equal(t, repo.created[0].KID, logs.entries[0].ResourceID)
		assert.Contains(t, logs.entries[0].Changes, "signs_from")
		assert.Zero(t, logs.entries[0].TenantID, "a scheduled rotation is a system action")
		require.NoError(t, mock.ExpectationsWereMet())
	})
	t.Run("another replica holds the lock", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectQuery(tryLock).WithArgs(signingKeyRotationLockKey).WillReturnRows(sqlmock.NewRows([]string{"ok"}).AddRow(false))
		repo := &fakeSigningKeyRepo{keys: []SigningKey{envKeyRow(t, time.Now().Add(-2*time.Hour))}}

		require.NoError(t, newKeyRotationSvc(t, KeyRotationServiceDeps{Repo: repo, DB: db}).RotateIfDue(ctx, time.Hour))
		assert.Empty(t, repo.created)
		require.NoError(t, mock.ExpectationsWereMet())
	})
	t.Run("the lock cannot be taken", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectQuery(tryLock).WillReturnError(errors.New("db down"))
		err := newKeyRotationSvc(t, KeyRotationServiceDeps{Repo: &fakeSigningKeyRepo{}, DB: db}).RotateIfDue(ctx, time.Hour)
		require.ErrorContains(t, err, "rotation lock")
	})
	t.Run("a failed step is reported", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectQuery(tryLock).WillReturnRows(sqlmock.NewRows([]string{"ok"}).AddRow(true))
		mock.ExpectExec(unlock).WillReturnResult(sqlmock.NewResult(0, 0))
		repo := &fakeSigningKeyRepo{findErr: errors.New("db down")}
		err := newKeyRotationSvc(t, KeyRotationServiceDeps{Repo: repo, DB: db}).RotateIfDue(ctx, time.Hour)
		require.ErrorContains(t, err, "scheduled signing key rotation")
	})
	t.Run("without a database handle it fails rather than pretending", func(t *testing.T) {
		require.Error(t, newKeyRotationSvc(t, KeyRotationServiceDeps{Repo: &fakeSigningKeyRepo{}}).RotateIfDue(ctx, time.Hour))
	})
}

type countingScheduler struct {
	calls  atomic.Int32
	period atomic.Int64
}

func (s *countingScheduler) RotateIfDue(_ context.Context, period time.Duration) error {
	s.calls.Add(1)
	s.period.Store(int64(period))
	return errors.New("db down")
}

// The worker steps on every tick, keeps going after a failure and returns
// once ctx is cancelled.
func TestStartSigningKeyRotation(t *testing.T) {
	keys := &countingScheduler{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { StartSigningKeyRotation(ctx, keys, 7*24*time.Hour, time.Millisecond); close(done) }()

	require.Eventually(t, func() bool { return keys.calls.Load() >= 2 }, 5*time.Second, time.Millisecond)
	assert.Equal(t, int64(7*24*time.Hour), keys.period.Load())
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("did not return after ctx was cancelled")
	}

	// Off (period 0) and without a service it returns at once.
	off := &countingScheduler{}
	StartSigningKeyRotation(context.Background(), off, 0, time.Millisecond)
	assert.Zero(t, off.calls.Load())
	StartSigningKeyRotation(context.Background(), nil, time.Hour, time.Millisecond)
}
