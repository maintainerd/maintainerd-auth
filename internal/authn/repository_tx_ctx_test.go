package authn

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
)

// Each query runs inside database.RunInTx: one Begin and one Commit around it
// prove the repository joined the transaction in ctx (ADR-0005) instead of
// opening its own.
func TestUserSessionRepository_JoinsTheTransactionInCtx(t *testing.T) {
	sessionUUID := uuid.New()
	cases := []struct {
		name   string
		expect func(sqlmock.Sqlmock)
		call   func(context.Context, UserSessionRepository) error
	}{
		{"FindActiveByUserID", func(m sqlmock.Sqlmock) {
			m.ExpectQuery(`SELECT \* FROM "user_sessions" WHERE user_id = \$1 AND revoked_at IS NULL`).
				WillReturnRows(sqlmock.NewRows([]string{"user_session_id"}).AddRow(1))
		}, func(ctx context.Context, r UserSessionRepository) error {
			s, err := r.FindActiveByUserID(ctx, 7)
			if err == nil && len(s) != 1 {
				err = errors.New("want one session")
			}
			return err
		}},
		{"FindActiveByUUID", func(m sqlmock.Sqlmock) {
			m.ExpectQuery(`SELECT \* FROM "user_sessions" WHERE user_session_uuid = \$1 AND user_id = \$2`).
				WillReturnRows(sqlmock.NewRows([]string{"user_session_id"}).AddRow(1))
		}, func(ctx context.Context, r UserSessionRepository) error {
			s, err := r.FindActiveByUUID(ctx, 7, sessionUUID)
			if err == nil && s == nil {
				err = errors.New("want a session")
			}
			return err
		}},
		{"CountActive", func(m sqlmock.Sqlmock) {
			m.ExpectQuery(`SELECT count\(\*\) FROM "user_sessions"`).
				WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
		}, func(ctx context.Context, r UserSessionRepository) error {
			_, err := r.CountActive(ctx, 7)
			return err
		}},
		{"Create", func(m sqlmock.Sqlmock) {
			m.ExpectQuery(`INSERT INTO "user_sessions"`).
				WillReturnRows(sqlmock.NewRows([]string{"user_session_id"}).AddRow(1))
		}, func(ctx context.Context, r UserSessionRepository) error {
			return r.Create(ctx, &UserSession{UserID: 7})
		}},
		{"Touch", func(m sqlmock.Sqlmock) {
			m.ExpectExec(`UPDATE "user_sessions" SET "last_active_at"`).WillReturnResult(sqlmock.NewResult(0, 1))
		}, func(ctx context.Context, r UserSessionRepository) error {
			return r.Touch(ctx, 1, time.Now())
		}},
		{"RevokeByUUID", func(m sqlmock.Sqlmock) {
			m.ExpectExec(`UPDATE "user_sessions" SET .*WHERE user_session_uuid = `).WillReturnResult(sqlmock.NewResult(0, 1))
		}, func(ctx context.Context, r UserSessionRepository) error {
			return r.RevokeByUUID(ctx, 7, sessionUUID, "admin")
		}},
		{"RevokeAllByUserID", func(m sqlmock.Sqlmock) {
			m.ExpectExec(`UPDATE "user_sessions" SET .*WHERE user_id = \$\d+ AND revoked_at IS NULL`).WillReturnResult(sqlmock.NewResult(0, 2))
		}, func(ctx context.Context, r UserSessionRepository) error {
			return r.RevokeAllByUserID(ctx, 7, "password_reset")
		}},
		{"EraseByUserID", func(m sqlmock.Sqlmock) {
			m.ExpectExec(`UPDATE "user_sessions" SET "ip_address"=\$\d+,"revoked_at"=COALESCE\(revoked_at, now\(\)\),"revoked_reason"=COALESCE\(revoked_reason, \$\d+\),"user_agent"=\$\d+ WHERE user_id = \$\d+$`).WillReturnResult(sqlmock.NewResult(0, 3))
		}, func(ctx context.Context, r UserSessionRepository) error {
			return r.EraseByUserID(ctx, 7, "user_revoke")
		}},
		{"RevokeAllExceptUUID", func(m sqlmock.Sqlmock) {
			m.ExpectExec(`UPDATE "user_sessions" SET .*user_session_uuid <> `).WillReturnResult(sqlmock.NewResult(0, 2))
		}, func(ctx context.Context, r UserSessionRepository) error {
			return r.RevokeAllExceptUUID(ctx, 7, sessionUUID, "password_change")
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock := newMockGormDBRegex(t)
			mock.ExpectBegin()
			tc.expect(mock)
			mock.ExpectCommit()

			repo := NewUserSessionRepository(db)
			require.NoError(t, database.RunInTx(context.Background(), db, func(ctx context.Context) error {
				return tc.call(ctx, repo)
			}))
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestUserSessionRepository_FindActiveByUUID(t *testing.T) {
	t.Run("not found returns nil", func(t *testing.T) {
		db, mock := newMockGormDBRegex(t)
		mock.ExpectQuery(`FROM "user_sessions"`).WillReturnRows(sqlmock.NewRows([]string{"user_session_id"}))

		s, err := NewUserSessionRepository(db).FindActiveByUUID(context.Background(), 7, uuid.New())
		require.NoError(t, err)
		assert.Nil(t, s)
	})
	t.Run("query error", func(t *testing.T) {
		db, mock := newMockGormDBRegex(t)
		mock.ExpectQuery(`FROM "user_sessions"`).WillReturnError(assert.AnError)

		s, err := NewUserSessionRepository(db).FindActiveByUUID(context.Background(), 7, uuid.New())
		require.ErrorIs(t, err, assert.AnError)
		assert.Nil(t, s)
	})
}

func TestUserSessionRepository_DeleteExpired_FirstBatchError(t *testing.T) {
	db, mock := newMockGormDBRegex(t)
	mock.ExpectBegin()
	mock.ExpectExec(`DELETE FROM "user_sessions"`).WillReturnError(assert.AnError)
	mock.ExpectRollback()

	_, err := NewUserSessionRepository(db).DeleteExpired(context.Background())
	require.ErrorIs(t, err, assert.AnError)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestAccountLinkRequestRepository_JoinsTheTransactionInCtx(t *testing.T) {
	update := func(m sqlmock.Sqlmock, rows int64) {
		m.ExpectExec(`UPDATE "account_link_requests" SET`).WillReturnResult(sqlmock.NewResult(0, rows))
	}
	cases := []struct {
		name   string
		expect func(sqlmock.Sqlmock)
		call   func(context.Context, AccountLinkRequestRepository) error
	}{
		{"FindByToken", func(m sqlmock.Sqlmock) {
			m.ExpectQuery(`SELECT \* FROM "account_link_requests" WHERE confirmation_token = \$1`).
				WillReturnRows(sqlmock.NewRows([]string{"account_link_request_id"}).AddRow(3))
		}, func(ctx context.Context, r AccountLinkRequestRepository) error {
			req, err := r.FindByToken(ctx, "tok")
			if err == nil && req == nil {
				err = errors.New("want a request")
			}
			return err
		}},
		{"ExpireStale", func(m sqlmock.Sqlmock) { update(m, 2) }, func(ctx context.Context, r AccountLinkRequestRepository) error {
			n, err := r.ExpireStale(ctx, time.Now())
			if err == nil && n != 2 {
				err = errors.New("want 2 rows")
			}
			return err
		}},
		{"DeleteExpired", func(m sqlmock.Sqlmock) {
			m.ExpectExec(`DELETE FROM "account_link_requests"`).WillReturnResult(sqlmock.NewResult(0, 1))
		}, func(ctx context.Context, r AccountLinkRequestRepository) error {
			_, err := r.DeleteExpired(ctx, time.Now())
			return err
		}},
		{"MarkConfirmed", func(m sqlmock.Sqlmock) { update(m, 1) }, func(ctx context.Context, r AccountLinkRequestRepository) error {
			_, err := r.MarkConfirmed(ctx, 3, time.Now())
			return err
		}},
		{"RevertConfirmed", func(m sqlmock.Sqlmock) { update(m, 1) }, func(ctx context.Context, r AccountLinkRequestRepository) error {
			return r.RevertConfirmed(ctx, 3)
		}},
		{"BindToBrowser", func(m sqlmock.Sqlmock) { update(m, 1) }, func(ctx context.Context, r AccountLinkRequestRepository) error {
			return r.BindToBrowser(ctx, "tok", "hash")
		}},
		{"MarkExpired", func(m sqlmock.Sqlmock) { update(m, 1) }, func(ctx context.Context, r AccountLinkRequestRepository) error {
			return r.MarkExpired(ctx, 3, time.Now())
		}},
		{"MarkUsed", func(m sqlmock.Sqlmock) { update(m, 1) }, func(ctx context.Context, r AccountLinkRequestRepository) error {
			_, err := r.MarkUsed(ctx, 3, time.Now())
			return err
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock := newMockGormDBRegex(t)
			mock.ExpectBegin()
			tc.expect(mock)
			mock.ExpectCommit()

			repo := NewAccountLinkRequestRepository(db)
			require.NoError(t, database.RunInTx(context.Background(), db, func(ctx context.Context) error {
				return tc.call(ctx, repo)
			}))
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestAccountLinkRequestRepository_ErrorPaths(t *testing.T) {
	t.Run("FindByToken not found returns nil", func(t *testing.T) {
		db, mock := newMockGormDBRegex(t)
		mock.ExpectQuery(`FROM "account_link_requests"`).WillReturnRows(sqlmock.NewRows([]string{"account_link_request_id"}))

		req, err := NewAccountLinkRequestRepository(db).FindByToken(context.Background(), "tok")
		require.NoError(t, err)
		assert.Nil(t, req)
	})
	t.Run("FindByToken query error", func(t *testing.T) {
		db, mock := newMockGormDBRegex(t)
		mock.ExpectQuery(`FROM "account_link_requests"`).WillReturnError(assert.AnError)

		_, err := NewAccountLinkRequestRepository(db).FindByToken(context.Background(), "tok")
		require.ErrorIs(t, err, assert.AnError)
	})
	t.Run("BindToBrowser update error", func(t *testing.T) {
		db, mock := newMockGormDBRegex(t)
		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE "account_link_requests"`).WillReturnError(assert.AnError)
		mock.ExpectRollback()

		require.ErrorIs(t, NewAccountLinkRequestRepository(db).BindToBrowser(context.Background(), "tok", "hash"), assert.AnError)
	})
	t.Run("BindToBrowser already bound", func(t *testing.T) {
		db, mock := newMockGormDBRegex(t)
		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE "account_link_requests"`).WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectCommit()

		require.EqualError(t, NewAccountLinkRequestRepository(db).BindToBrowser(context.Background(), "tok", "hash"),
			"account link request not found or already bound")
	})
}
