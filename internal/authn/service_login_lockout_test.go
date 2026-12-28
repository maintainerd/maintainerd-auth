package authn

import (
	"context"
	"encoding/json"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/clock"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
)

type mockLockoutRepo struct {
	recordResult     LockoutResult
	recordCalled     bool
	lastRules        LockoutRules
	clearCalled      bool
	isLockedResponse bool
}

func (m *mockLockoutRepo) RecordFailure(_ context.Context, _ int64, _, _ string, rules LockoutRules) (LockoutResult, error) {
	m.recordCalled = true
	m.lastRules = rules
	return m.recordResult, nil
}
func (m *mockLockoutRepo) LockStatus(_ context.Context, _ int64, _ string) (LockStatus, error) {
	return LockStatus{Locked: m.isLockedResponse}, nil
}
func (m *mockLockoutRepo) ClearLockout(_ context.Context, _ int64, _ string) error {
	m.clearCalled = true
	return nil
}
func (m *mockLockoutRepo) ResetExpiredLockouts(_ context.Context) (int64, error) { return 0, nil }
func (m *mockLockoutRepo) DeleteStale(context.Context, time.Time) (int64, error) { return 0, nil }

// lockoutEvents keeps the security events the login service logs.
type lockoutEvents struct {
	mockAuthEventService
	logged []authevent.AuthEventInput
}

func (l *lockoutEvents) Log(_ context.Context, in authevent.AuthEventInput) {
	l.logged = append(l.logged, in)
}

// A lockout is recorded once, on the transition into a lock (JustLocked).
func TestRecordLockoutFailure_Notify(t *testing.T) {
	t.Run("fires once when a fresh lock is applied", func(t *testing.T) {
		events := &lockoutEvents{}
		repo := &mockLockoutRepo{recordResult: LockoutResult{Locked: true, JustLocked: true}}
		svc := &loginService{lockoutRepo: repo, authEventService: events}

		svc.recordLockoutFailure(context.Background(), 1, "user@x.test", nil,
			&security.RateLimitConfig{Enabled: true, NotifyUserOnLockout: true})

		assert.True(t, repo.recordCalled)
		require.Len(t, events.logged, 1)
		assert.Equal(t, authevent.AuthEventTypeLoginLock, events.logged[0].EventType)
		assert.Equal(t, int64(1), events.logged[0].TenantID)
	})

	t.Run("does not fire when the account was already locked", func(t *testing.T) {
		events := &lockoutEvents{}
		repo := &mockLockoutRepo{recordResult: LockoutResult{Locked: true, JustLocked: false}}
		svc := &loginService{lockoutRepo: repo, authEventService: events}

		svc.recordLockoutFailure(context.Background(), 1, "user@x.test", nil,
			&security.RateLimitConfig{Enabled: true, NotifyUserOnLockout: true})

		assert.Empty(t, events.logged, "no notification without a fresh lock transition")
	})

	t.Run("does nothing when lockout is disabled", func(t *testing.T) {
		repo := &mockLockoutRepo{}
		svc := &loginService{lockoutRepo: repo}

		svc.recordLockoutFailure(context.Background(), 1, "user@x.test", nil,
			&security.RateLimitConfig{Enabled: false})

		assert.False(t, repo.recordCalled)
	})
}

// reset_count_on_success=false must leave the accumulated failure count in place
// across a successful login; the default (true) clears it.
func TestClearLockout_RespectsResetCountOnSuccess(t *testing.T) {
	t.Run("clears when reset_count_on_success is true", func(t *testing.T) {
		repo := &mockLockoutRepo{}
		svc := &loginService{lockoutRepo: repo}
		svc.clearLockout(context.Background(), 1, "user@x.test",
			&security.RateLimitConfig{Enabled: true, ResetCountOnSuccess: true})
		assert.True(t, repo.clearCalled)
	})

	t.Run("does not clear when reset_count_on_success is false", func(t *testing.T) {
		repo := &mockLockoutRepo{}
		svc := &loginService{lockoutRepo: repo}
		svc.clearLockout(context.Background(), 1, "user@x.test",
			&security.RateLimitConfig{Enabled: true, ResetCountOnSuccess: false})
		assert.False(t, repo.clearCalled)
	})
}

// require_phone_verification is enforced at login for methods that do not
// themselves prove the phone (password, magic-link). Default is false, so only
// tenants that opt in are affected.
func TestEnforceLoginPhoneVerification(t *testing.T) {
	repo := func(cfg string) *mockSecuritySettingRepo {
		return &mockSecuritySettingRepo{
			findDefaultByTenantIDFn: func(int64) (*secpolicy.SecuritySetting, error) {
				return &secpolicy.SecuritySetting{RegistrationConfig: datatypes.JSON([]byte(cfg))}, nil
			},
		}
	}

	t.Run("blocks an unverified phone when the tenant requires it", func(t *testing.T) {
		svc := &loginService{securitySettingRepo: repo(`{"require_phone_verification":true}`)}
		err := svc.enforceLoginPhoneVerification(context.Background(), &User{IsPhoneVerified: false}, 1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "phone is not verified")
		// UIX-104: the SPA routes on the code, not the sentence.
		var unauthorized *apperror.UnauthorizedError
		require.ErrorAs(t, err, &unauthorized)
		assert.Equal(t, "phone_not_verified", unauthorized.Code)
	})

	t.Run("allows a verified phone", func(t *testing.T) {
		svc := &loginService{securitySettingRepo: repo(`{"require_phone_verification":true}`)}
		assert.NoError(t, svc.enforceLoginPhoneVerification(context.Background(), &User{IsPhoneVerified: true}, 1))
	})

	t.Run("does not block when the tenant does not require phone verification", func(t *testing.T) {
		svc := &loginService{securitySettingRepo: repo(`{"require_phone_verification":false}`)}
		assert.NoError(t, svc.enforceLoginPhoneVerification(context.Background(), &User{IsPhoneVerified: false}, 1))
	})
}

// countingLockoutRepo is a tiny in-memory lockout store: an identifier locks
// once it has max failures.
type countingLockoutRepo struct {
	max     int
	fails   map[string]int
	cleared []string
}

func (m *countingLockoutRepo) RecordFailure(_ context.Context, _ int64, id, _ string, _ LockoutRules) (LockoutResult, error) {
	m.fails[id]++
	return LockoutResult{Locked: m.fails[id] >= m.max, JustLocked: m.fails[id] == m.max}, nil
}
func (m *countingLockoutRepo) LockStatus(_ context.Context, _ int64, id string) (LockStatus, error) {
	return LockStatus{Locked: m.fails[id] >= m.max}, nil
}
func (m *countingLockoutRepo) ClearLockout(_ context.Context, _ int64, id string) error {
	delete(m.fails, id)
	m.cleared = append(m.cleared, id)
	return nil
}
func (m *countingLockoutRepo) ResetExpiredLockouts(_ context.Context) (int64, error) { return 0, nil }
func (m *countingLockoutRepo) DeleteStale(context.Context, time.Time) (int64, error) { return 0, nil }

// AUN-013: failures typed as the username and as the email are one account's
// failures, so they share one max_failed_attempts budget.
func TestLoginPublic_LockoutBudgetSharedAcrossUsernameAndEmail(t *testing.T) {
	const password = "S3cur3P@ss!"
	const username, email = "lock-alias-user", "lock-alias-user@example.com"
	initTestJWTKeysService(t)
	max := secpolicy.LoadLockoutPolicy(context.Background(), nil, 0).MaxFailedAttempts
	require.Greater(t, max, 1)

	gormDB, mock := newMockGormDB(t)
	mock.MatchExpectationsInOrder(false)
	for i := 0; i <= max; i++ {
		mock.ExpectBegin()
		mock.ExpectCommit()
	}
	user := buildActiveUser(t, password)
	userRepo := &mockUserRepo{
		findByUsernameFn: func(u string) (*User, error) {
			if u == username {
				return user, nil
			}
			return nil, nil
		},
		findByEmailAndTenantIDFn: func(e string, _ int64) (*User, error) {
			if e == email {
				return user, nil
			}
			return nil, nil
		},
	}
	lockouts := &countingLockoutRepo{max: max, fails: map[string]int{}}
	svc := &loginService{
		db:               gormDB,
		clientRepo:       &mockClientRepo{findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return buildActiveClient(), nil }},
		userRepo:         userRepo,
		userTokenRepo:    &mockUserTokenRepo{},
		userIdentityRepo: &mockUserIdentityRepo{findByUserIDAndClientIDFn: func(_, _ int64) (*UserIdentity, error) { return &UserIdentity{Sub: "sub-1"}, nil }},
		authEventService: &mockAuthEventService{},
		minter:           jwt.Minter{},
		lockoutRepo:      lockouts,
	}

	for i := 0; i < max; i++ {
		alias := username
		if i%2 == 1 {
			alias = email
		}
		_, err := svc.LoginPublic(context.Background(), alias, "wrong-password", strPtr("client-1"), nil)
		require.Error(t, err)
	}

	// Neither alias alone reached max, but the account did.
	_, err := svc.LoginPublic(context.Background(), username, password, strPtr("client-1"), nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "locked")
}

// keyedLockoutRepo reports a lock for the listed identifiers only and records
// every failure write.
type keyedLockoutRepo struct {
	locked   map[string]bool
	recorded []string
}

func (m *keyedLockoutRepo) RecordFailure(_ context.Context, _ int64, id, _ string, _ LockoutRules) (LockoutResult, error) {
	m.recorded = append(m.recorded, id)
	return LockoutResult{}, nil
}
func (m *keyedLockoutRepo) LockStatus(_ context.Context, _ int64, id string) (LockStatus, error) {
	return LockStatus{Locked: m.locked[id]}, nil
}
func (m *keyedLockoutRepo) ClearLockout(context.Context, int64, string) error     { return nil }
func (m *keyedLockoutRepo) DeleteStale(context.Context, time.Time) (int64, error) { return 0, nil }
func (m *keyedLockoutRepo) ResetExpiredLockouts(_ context.Context) (int64, error) { return 0, nil }

// TST-001 case 1: the identifier as typed is checked before any lookup or
// password work, so a locked identifier is refused even with the CORRECT
// password, no transaction is opened, and nothing more is recorded against it.
func TestLoginPublic_LockedIdentifierRefusedBeforePasswordCheck(t *testing.T) {
	const password = "S3cur3P@ss!"
	initTestJWTKeysService(t)
	gormDB, mock := newMockGormDB(t) // no Begin expected: the gate is pre-transaction

	user := buildActiveUser(t, password)
	lockouts := &keyedLockoutRepo{locked: map[string]bool{"locked-typed-id": true}}
	svc := &loginService{
		db:               gormDB,
		clientRepo:       &mockClientRepo{findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return buildActiveClient(), nil }},
		userRepo:         &mockUserRepo{findByUsernameFn: func(string) (*User, error) { return user, nil }},
		userTokenRepo:    &mockUserTokenRepo{},
		userIdentityRepo: &mockUserIdentityRepo{findByUserIDAndClientIDFn: func(_, _ int64) (*UserIdentity, error) { return &UserIdentity{Sub: "sub-1"}, nil }},
		authEventService: &mockAuthEventService{},
		minter:           jwt.Minter{},
		lockoutRepo:      lockouts,
	}

	resp, err := svc.LoginPublic(context.Background(), "locked-typed-id", password, strPtr("client-1"), nil)

	require.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "temporarily locked")
	assert.Empty(t, lockouts.recorded)
	assert.NoError(t, mock.ExpectationsWereMet())
}

// AUN-025: a lockout is one answer, 429 + code account_locked + Retry-After,
// whether the DB lockout or the limiter's identifier lock noticed it.
func TestAccountLockedAnswer(t *testing.T) {
	policy := &security.RateLimitConfig{Enabled: true, LockoutDuration: 15 * time.Minute}

	t.Run("DB lockout", func(t *testing.T) {
		now := time.Now()
		until := now.Add(15 * time.Minute)
		svc := &loginService{lockoutRepo: &untilLockoutRepo{status: LockStatus{Locked: true, Until: &until}}, clock: clock.NewFake(now)}
		err := svc.checkLockout(context.Background(), 1, "uid:7", policy)
		var locked *apperror.TooManyRequestsError
		require.ErrorAs(t, err, &locked)
		assert.Equal(t, "account_locked", locked.Code)
		assert.Equal(t, 15*time.Minute, locked.RetryAfter)
		assert.Equal(t, accountLockedMessage, locked.Error())
	})

	t.Run("answer renders as 429 with the code and Retry-After", func(t *testing.T) {
		svc := &loginService{lockoutRepo: &mockLockoutRepo{}}
		for _, err := range []error{
			svc.limiterLocked(context.Background(), 1, "u", policy),
			svc.limiterLocked(context.Background(), 1, "u", nil),
		} {
			w := httptest.NewRecorder()
			resp.HandleServiceError(w, httptest.NewRequest(http.MethodPost, "/login", nil), "Login failed", err)
			assert.Equal(t, http.StatusTooManyRequests, w.Code)
			assert.NotEmpty(t, w.Header().Get("Retry-After"))
			var body map[string]any
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
			assert.Equal(t, "account_locked", body["code"])
			assert.Equal(t, accountLockedMessage, body["error"], "same text for either store: nothing tells the two apart")
		}
	})
}

// A sign-in shed because the server's password-hashing slots stayed taken is
// a 503: the password was never compared, so it is not a failure for the
// lockout (or a wrong-password answer), for a known or an unknown user.
func TestLoginPublic_ShedHashingIsUnavailableNotAFailure(t *testing.T) {
	const password = "S3cur3P@ss!"
	initTestJWTKeysService(t)
	prev := comparePasswordForLogin
	comparePasswordForLogin = func(context.Context, []byte, []byte) (bool, error) {
		return false, security.ErrPasswordHashingBusy
	}
	t.Cleanup(func() { comparePasswordForLogin = prev })

	gormDB, mock := newMockGormDB(t)
	mock.MatchExpectationsInOrder(false)
	for i := 0; i < 2; i++ {
		mock.ExpectBegin()
		mock.ExpectCommit()
	}
	user := buildActiveUser(t, password)
	lockouts := &countingLockoutRepo{max: 5, fails: map[string]int{}}
	svc := &loginService{
		db:         gormDB,
		clientRepo: &mockClientRepo{findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return buildActiveClient(), nil }},
		userRepo: &mockUserRepo{findByUsernameFn: func(u string) (*User, error) {
			if u == "known" {
				return user, nil
			}
			return nil, nil
		}},
		userTokenRepo:    &mockUserTokenRepo{},
		userIdentityRepo: &mockUserIdentityRepo{findByUserIDAndClientIDFn: func(_, _ int64) (*UserIdentity, error) { return &UserIdentity{Sub: "sub-1"}, nil }},
		authEventService: &mockAuthEventService{},
		minter:           jwt.Minter{},
		lockoutRepo:      lockouts,
	}
	for _, who := range []string{"known", "nobody"} {
		_, err := svc.LoginPublic(context.Background(), who, password, strPtr("client-1"), nil)
		var unavailable *apperror.ServiceUnavailableError
		require.ErrorAs(t, err, &unavailable, who)
	}
	assert.Empty(t, lockouts.fails, "a shed sign-in must not count toward the lockout")
}

// untilLockoutRepo holds one lock, with or without an end.
type untilLockoutRepo struct {
	mockLockoutRepo
	status LockStatus
}

func (m *untilLockoutRepo) LockStatus(context.Context, int64, string) (LockStatus, error) {
	return m.status, nil
}

// AUN-036: the wait is what is left of the lock, not its full length, and a lock
// that only an administrator lifts promises no wait at all.
func TestLockedAnswerSaysWhatIsLeft(t *testing.T) {
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	policy := &security.RateLimitConfig{Enabled: true, LockoutDuration: 30 * time.Minute}
	at := func(d time.Duration) *time.Time { t := now.Add(d); return &t }
	for name, c := range map[string]struct {
		status LockStatus
		want   time.Duration
	}{
		"four minutes left": {LockStatus{Locked: true, Until: at(4 * time.Minute)}, 4 * time.Minute},
		"ending right now":  {LockStatus{Locked: true, Until: at(0)}, time.Second},
		"without an end":    {LockStatus{Locked: true}, 0},
	} {
		svc := &loginService{lockoutRepo: &untilLockoutRepo{status: c.status}, clock: clock.NewFake(now)}
		for from, err := range map[string]error{
			"stored lock": svc.checkLockout(context.Background(), 1, "u", policy),
			"limiter":     svc.limiterLocked(context.Background(), 1, "u", policy),
		} {
			var locked *apperror.TooManyRequestsError
			require.ErrorAs(t, err, &locked, name+", "+from)
			assert.Equal(t, c.want, locked.RetryAfter, name+", "+from)
		}
	}
	var locked *apperror.TooManyRequestsError
	unknown := &loginService{lockoutRepo: &mockLockoutRepo{}}
	require.ErrorAs(t, unknown.limiterLocked(context.Background(), 1, "u", policy), &locked)
	assert.Equal(t, 30*time.Minute, locked.RetryAfter, "a lock the store does not know takes the configured time")
}

// AUN-036: "Notify User On Lockout" sends an email; the event is logged either way.
func TestLockoutNotice(t *testing.T) {
	verified := &User{UserID: 9, Email: "ann@x.test", IsEmailVerified: true}
	for name, c := range map[string]struct {
		user   *User
		notify bool
		want   string
	}{
		"the holder is told":    {verified, true, "ann@x.test"},
		"switched off":          {verified, false, ""},
		"no such account":       {nil, true, ""},
		"an unverified address": {&User{Email: "victim@x.test"}, true, ""},
	} {
		t.Run(name, func(t *testing.T) {
			sent := make(chan string, 1)
			events := &lockoutEvents{}
			svc := &loginService{
				lockoutRepo: &mockLockoutRepo{recordResult: LockoutResult{Locked: true, JustLocked: true}}, authEventService: events,
				notify: func(_ context.Context, _ int64, to, _ string) { sent <- to },
			}
			svc.recordLockoutFailure(context.Background(), 1, "ann", c.user, &security.RateLimitConfig{Enabled: true, NotifyUserOnLockout: c.notify})
			require.Len(t, events.logged, 1, "the lockout is always in the log")
			got := ""
			select {
			case got = <-sent:
			case <-time.After(50 * time.Millisecond):
			}
			assert.Equal(t, c.want, got)
		})
	}
}
