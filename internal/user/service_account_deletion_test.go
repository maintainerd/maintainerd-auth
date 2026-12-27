package user

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
)

// stubGraceSettings serves a registration config with the given grace period.
type stubGraceSettings struct {
	secpolicy.SecuritySettingRepository
	graceDays string
}

func (s stubGraceSettings) FindByTenantID(context.Context, int64) (*secpolicy.SecuritySetting, error) {
	return &secpolicy.SecuritySetting{RegistrationConfig: datatypes.JSON(`{"account_deletion_grace_days":` + s.graceDays + `}`)}, nil
}

type stubRefreshRevoker struct{ called bool }

func (s *stubRefreshRevoker) RevokeByUserID(context.Context, int64) (int64, error) {
	s.called = true
	return 1, nil
}

func eventTypes(r *recordingAuthEvents) []string {
	var out []string
	for _, e := range r.events {
		out = append(out, e.EventType)
	}
	return out
}

type deletionFixture struct {
	svc      *accountService
	mock     sqlmock.Sqlmock
	erasure  *mockErasureRepo
	tokens   *mockUserTokenRepo
	sessions *stubSessionRevoker
	refresh  *stubRefreshRevoker
	events   *recordingAuthEvents
	userUpd  []map[string]any
	created  *DataErasureRequest
	token    *UserToken
	erased   int64
}

const deletionUserID = int64(42)

// newDeletionFixture builds an accountService for a password account
// ("correctpass", or none when passwordless) under the given grace period.
func newDeletionFixture(t *testing.T, graceDays string, passwordless bool) *deletionFixture {
	t.Helper()
	db, mock := newMockGormDB(t)
	f := &deletionFixture{mock: mock, sessions: &stubSessionRevoker{}, refresh: &stubRefreshRevoker{}, events: &recordingAuthEvents{}}
	u := &User{UserID: deletionUserID, UserUUID: uuid.New(), TenantID: 1}
	if !passwordless {
		hashed, err := security.HashPassword(context.Background(), []byte("correctpass"))
		require.NoError(t, err)
		p := string(hashed)
		u.Password = &p
	}
	f.erasure = &mockErasureRepo{createFn: func(r *DataErasureRequest) (*DataErasureRequest, error) {
		r.DataErasureRequestID = 7
		f.created = r
		return r, nil
	}}
	f.tokens = &mockUserTokenRepo{createFn: func(tok *UserToken) (*UserToken, error) { f.token = tok; return tok, nil }}
	f.svc = &accountService{
		audit: discardAudit(),
		db:    db,
		userRepo: &mockUserRepo{
			findByIDFn: func(any, ...string) (*User, error) { return u, nil },
			updateByIDFn: func(_, data any) (*User, error) {
				f.userUpd = append(f.userUpd, data.(map[string]any))
				return u, nil
			},
		},
		userTokenRepo:       f.tokens,
		securitySettingRepo: stubGraceSettings{graceDays: graceDays},
		authEventService:    f.events,
		anonymizer:          &mockAnonymizer{fn: func(id int64) error { f.erased = id; return nil }},
		erasureRepo:         f.erasure,
		sessionRepo:         f.sessions,
		refreshRevoker:      f.refresh,
	}
	return f
}

func (f *deletionFixture) expectRequestTx() {
	f.mock.ExpectBegin()
	f.mock.ExpectExec(`DELETE FROM oauth_consent_grants WHERE user_id = \$1`).WithArgs(deletionUserID).
		WillReturnResult(sqlmock.NewResult(0, 2))
	f.mock.ExpectCommit()
}

func TestAccountService_DeleteAccount(t *testing.T) {
	t.Run("user not found", func(t *testing.T) {
		f := newDeletionFixture(t, "14", false)
		f.svc.userRepo = &mockUserRepo{findByIDFn: func(any, ...string) (*User, error) { return nil, nil }}
		_, err := f.svc.DeleteAccount(context.Background(), deletionUserID, "correctpass")
		var nf *apperror.NotFoundError
		require.ErrorAs(t, err, &nf)
	})

	t.Run("wrong password schedules nothing", func(t *testing.T) {
		f := newDeletionFixture(t, "14", false)
		_, err := f.svc.DeleteAccount(context.Background(), deletionUserID, "wrongpass")
		var unauth *apperror.UnauthorizedError
		require.ErrorAs(t, err, &unauth)
		assert.Nil(t, f.created)
		assert.NoError(t, f.mock.ExpectationsWereMet())
	})

	t.Run("an owner hands the tenant over first", func(t *testing.T) {
		for name, c := range map[string]struct {
			owner bool
			err   error
			want  string
		}{
			"owner":      {owner: true, want: "Transfer the ownership"},
			"unreadable": {err: errors.New("db down"), want: "ownership"},
		} {
			f := newDeletionFixture(t, "14", false)
			f.svc.userRepo.(*mockUserRepo).isTenantOwnerFn = func(int64, int64) (bool, error) { return c.owner, c.err }
			_, err := f.svc.DeleteAccount(context.Background(), deletionUserID, "correctpass")
			require.ErrorContains(t, err, c.want, name)
			assert.Nil(t, f.created, name)
			assert.NoError(t, f.mock.ExpectationsWereMet(), name)
		}
	})

	t.Run("pipeline unavailable fails closed", func(t *testing.T) {
		f := newDeletionFixture(t, "14", false)
		f.svc.erasureRepo = nil
		_, err := f.svc.DeleteAccount(context.Background(), deletionUserID, "correctpass")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unavailable")
	})

	t.Run("grace period disables, revokes and files a pending request with a cancel token", func(t *testing.T) {
		f := newDeletionFixture(t, "14", false)
		f.expectRequestTx()
		before := time.Now()

		res, err := f.svc.DeleteAccount(context.Background(), deletionUserID, "correctpass")
		require.NoError(t, err)
		require.NoError(t, f.mock.ExpectationsWereMet())

		assert.False(t, res.Erased)
		assert.WithinDuration(t, before.AddDate(0, 0, 14), res.ScheduledFor, time.Minute)
		require.NotNil(t, f.created)
		assert.Equal(t, "pending", f.created.Status)
		assert.Equal(t, res.ScheduledFor, f.created.ScheduledAt)
		require.Len(t, f.userUpd, 1)
		assert.Equal(t, shared.StatusInactive, f.userUpd[0]["status"])
		assert.Equal(t, res.ScheduledFor, f.userUpd[0]["deletion_scheduled_for"])
		assert.True(t, f.sessions.revokeAllCalled)
		assert.True(t, f.refresh.called)
		require.NotNil(t, f.token)
		assert.Equal(t, shared.TokenTypeAccountDeletionCancel, f.token.TokenType)
		assert.Equal(t, res.ScheduledFor, *f.token.ExpiresAt, "the link works until the erasure")
		assert.Equal(t, 43, len(f.token.Token), "only the SHA-256 hash is stored")
		assert.Zero(t, f.erased, "nothing is erased during the grace period")
		assert.Equal(t, []string{authevent.AuthEventTypeUserDeletionRequested}, eventTypes(f.events))
	})

	t.Run("passwordless account relies on the recent-authentication gate", func(t *testing.T) {
		f := newDeletionFixture(t, "14", true)
		f.expectRequestTx()
		_, err := f.svc.DeleteAccount(context.Background(), deletionUserID, "")
		require.NoError(t, err)
		assert.NotNil(t, f.created)
	})

	t.Run("an already scheduled erasure conflicts", func(t *testing.T) {
		f := newDeletionFixture(t, "14", false)
		f.erasure.findActiveFn = func(int64) (*DataErasureRequest, error) { return &DataErasureRequest{Status: "pending"}, nil }
		f.mock.ExpectBegin()
		f.mock.ExpectRollback()
		_, err := f.svc.DeleteAccount(context.Background(), deletionUserID, "correctpass")
		var conflict *apperror.ConflictError
		require.ErrorAs(t, err, &conflict)
		assert.Empty(t, f.userUpd)
	})

	t.Run("grace 0 erases now through the pipeline and sends no cancel link", func(t *testing.T) {
		f := newDeletionFixture(t, "0", false)
		f.expectRequestTx()
		var completed int64
		f.erasure.markCompletedFn = func(id int64, _ time.Time) error { completed = id; return nil }

		res, err := f.svc.DeleteAccount(context.Background(), deletionUserID, "correctpass")
		require.NoError(t, err)
		assert.True(t, res.Erased)
		assert.Equal(t, "in_progress", f.created.Status, "claimed so the worker leaves it")
		assert.Equal(t, deletionUserID, f.erased)
		assert.Equal(t, int64(7), completed)
		assert.Nil(t, f.token)
		assert.Equal(t, []string{authevent.AuthEventTypeUserDeletionRequested, authevent.AuthEventTypeUserErased}, eventTypes(f.events))
	})

	t.Run("grace 0 erasure failure leaves the request to the worker", func(t *testing.T) {
		f := newDeletionFixture(t, "0", false)
		f.expectRequestTx()
		f.svc.anonymizer = &mockAnonymizer{fn: func(int64) error { return errors.New("db down") }}
		var reverted int64
		f.erasure.markPendingFn = func(id int64) error { reverted = id; return nil }

		res, err := f.svc.DeleteAccount(context.Background(), deletionUserID, "correctpass")
		require.NoError(t, err, "the request is accepted; the account stays disabled")
		assert.False(t, res.Erased)
		assert.Equal(t, int64(7), reverted)
	})
}

func TestAccountService_CancelAccountDeletion(t *testing.T) {
	const raw = "the-emailed-token"
	live := &UserToken{UserTokenUUID: uuid.New(), UserID: deletionUserID}

	setup := func(t *testing.T) *deletionFixture {
		f := newDeletionFixture(t, "14", false)
		f.tokens.findLiveByTokenFn = func(tokenType, hash string) (*UserToken, error) {
			if tokenType == shared.TokenTypeAccountDeletionCancel && hash == crypto.HashAuthorizationCode(raw) {
				return live, nil
			}
			return nil, nil
		}
		return f
	}

	t.Run("valid token re-enables the account", func(t *testing.T) {
		f := setup(t)
		f.mock.ExpectBegin()
		f.mock.ExpectCommit()
		require.NoError(t, f.svc.CancelAccountDeletion(context.Background(), raw))
		require.Len(t, f.userUpd, 1)
		assert.Equal(t, shared.StatusActive, f.userUpd[0]["status"])
		assert.Nil(t, f.userUpd[0]["deletion_scheduled_for"])
		assert.Equal(t, []string{authevent.AuthEventTypeUserDeletionCancelled}, eventTypes(f.events))
	})

	// Unknown, expired (FindLiveByToken filters expires_at), reused and
	// too-late tokens all answer the same error: no oracle.
	cases := map[string]func(f *deletionFixture){
		"unknown or expired": func(f *deletionFixture) {
			f.tokens.findLiveByTokenFn = func(string, string) (*UserToken, error) { return nil, nil }
		},
		"reused (lost the consume race)": func(f *deletionFixture) {
			f.tokens.consumeByUUIDFn = func(uuid.UUID) (bool, error) { return false, nil }
		},
	}
	for name, arrange := range cases {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			arrange(f)
			f.mock.ExpectBegin()
			f.mock.ExpectRollback()
			err := f.svc.CancelAccountDeletion(context.Background(), raw)
			assert.ErrorIs(t, err, errDeletionCancelInvalid)
			assert.Empty(t, f.userUpd)
		})
	}

	t.Run("too late: the worker already claimed the request", func(t *testing.T) {
		f := setup(t)
		f.erasure.cancelPendingFn = func(int64) (int64, error) { return 0, nil }
		f.mock.ExpectBegin()
		f.mock.ExpectRollback()
		err := f.svc.CancelAccountDeletion(context.Background(), raw)
		var conflict *apperror.ConflictError
		require.ErrorAs(t, err, &conflict)
		assert.Empty(t, f.userUpd)
	})

	t.Run("blank token", func(t *testing.T) {
		f := setup(t)
		assert.ErrorIs(t, f.svc.CancelAccountDeletion(context.Background(), "  "), errDeletionCancelInvalid)
	})
}

func TestAccountService_CancelAccountDeletionByAdmin(t *testing.T) {
	targetUUID := uuid.New()
	scheduled := time.Now().AddDate(0, 0, 3)

	setup := func(t *testing.T, target *User) *deletionFixture {
		f := newDeletionFixture(t, "14", false)
		repo := f.svc.userRepo.(*mockUserRepo)
		repo.findByUUIDFn = func(any, ...string) (*User, error) { return target, nil }
		return f
	}

	t.Run("cancels a pending deletion and spends the emailed link", func(t *testing.T) {
		f := setup(t, &User{UserID: deletionUserID, UserUUID: targetUUID, TenantID: 1, DeletionScheduledFor: &scheduled})
		revoked := false
		f.tokens.revokeAllByUserIDFn = func(int64) error { revoked = true; return nil }
		f.mock.ExpectBegin()
		f.mock.ExpectCommit()
		require.NoError(t, f.svc.CancelAccountDeletionByAdmin(context.Background(), targetUUID, 1, deletionUserID))
		assert.True(t, revoked)
		assert.Equal(t, shared.StatusActive, f.userUpd[0]["status"])
	})

	t.Run("user in another tenant is not found", func(t *testing.T) {
		f := setup(t, &User{UserID: deletionUserID, TenantID: 2, DeletionScheduledFor: &scheduled})
		var nf *apperror.NotFoundError
		require.ErrorAs(t, f.svc.CancelAccountDeletionByAdmin(context.Background(), targetUUID, 1, deletionUserID), &nf)
	})

	t.Run("no pending deletion is not found", func(t *testing.T) {
		f := setup(t, &User{UserID: deletionUserID, TenantID: 1})
		err := f.svc.CancelAccountDeletionByAdmin(context.Background(), targetUUID, 1, deletionUserID)
		var nf *apperror.NotFoundError
		require.ErrorAs(t, err, &nf)
		assert.True(t, strings.Contains(err.Error(), "pending account deletion"))
	})
}

func TestAccountDeletionCancelURL(t *testing.T) {
	got := accountDeletionCancelURL("acme", false, "a+b/c")
	assert.True(t, strings.HasPrefix(got, "https://acme."), got)
	assert.True(t, strings.HasSuffix(got, "/account/deletion/cancel?token=a%2Bb%2Fc"), got)
}

// D1 review: re-enabling a pending-deletion account through an admin status
// change would leave the erasure scheduled; every path that sets a user
// active refuses with 409 so Cancel stays the only way back. REST and gRPC
// reach these through the same two service methods.
func TestUserService_ActivationRefusedWhileDeletionPending(t *testing.T) {
	scheduled := time.Now().AddDate(0, 0, 3)
	pendingTarget := func() *User {
		return &User{UserID: 1, Username: "u", Status: shared.StatusInactive, DeletionScheduledFor: &scheduled,
			UserIdentities: []UserIdentity{{TenantID: 1, Tenant: &Tenant{TenantID: 1}}}}
	}
	repo := func(setStatus *bool) *mockUserRepo {
		ur, _, _, _, _, _, _ := defaultMocks()
		calls := 0
		ur.findByUUIDFn = func(any, ...string) (*User, error) {
			calls++
			if calls == 1 {
				return pendingTarget(), nil
			}
			return userWithAccess(2, 1), nil
		}
		ur.setStatusFn = func(uuid.UUID, string) error { *setStatus = true; return nil }
		return ur
	}

	t.Run("SetStatus (PATCH /users/{uuid}/status, gRPC SetStatus)", func(t *testing.T) {
		var wrote bool
		_, ui, urr, rr, tr, idp, cr := defaultMocks()
		_, svc := fullUserSvc(t, repo(&wrote), ui, urr, rr, tr, idp, cr)
		_, err := svc.SetStatus(context.Background(), uuid.New(), 1, shared.StatusActive, uuid.New())
		var conflict *apperror.ConflictError
		require.ErrorAs(t, err, &conflict)
		assert.Contains(t, err.Error(), "a deletion is scheduled for this account; cancel it first")
		assert.False(t, wrote)
	})

	t.Run("Update (PUT /users/{uuid}, gRPC Update)", func(t *testing.T) {
		var wrote bool
		_, ui, urr, rr, tr, idp, cr := defaultMocks()
		_, mock, svc := fullUserSvcWithMock(t, repo(&wrote), ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.Update(context.Background(), uuid.New(), 1, "u", nil, nil, shared.StatusActive, nil, uuid.New())
		var conflict *apperror.ConflictError
		require.ErrorAs(t, err, &conflict)
		assert.Contains(t, err.Error(), "cancel it first")
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("a non-active status is still allowed", func(t *testing.T) {
		assert.NoError(t, refuseActivationWhileDeletionPending(pendingTarget(), shared.StatusSuspended))
		assert.NoError(t, refuseActivationWhileDeletionPending(&User{}, shared.StatusActive))
	})
}
