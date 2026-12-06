package notifier

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
)

// One Begin and one Commit around each query prove the repository joined the
// transaction in ctx (ADR-0005) instead of opening its own.
func TestUserOTPRepository_JoinsTheTransactionInCtx(t *testing.T) {
	otpRow := func() *sqlmock.Rows { return sqlmock.NewRows([]string{"user_otp_id"}).AddRow(5) }
	cases := []struct {
		name   string
		expect func(sqlmock.Sqlmock)
		call   func(context.Context, UserOTPRepository) error
	}{
		{"FindValid", func(m sqlmock.Sqlmock) { expectNotifierSelect(m, "user_otps").WillReturnRows(otpRow()) },
			func(ctx context.Context, r UserOTPRepository) error {
				otp, err := r.FindValid(ctx, 1, "sms_login", "+15550100")
				if err == nil && otp == nil {
					err = errors.New("want an otp")
				}
				return err
			}},
		{"FindValidByUserAndChannel", func(m sqlmock.Sqlmock) { expectNotifierSelect(m, "user_otps").WillReturnRows(otpRow()) },
			func(ctx context.Context, r UserOTPRepository) error {
				otp, err := r.FindValidByUserAndChannel(ctx, 1, "email_change")
				if err == nil && otp == nil {
					err = errors.New("want an otp")
				}
				return err
			}},
		{"RecordFailure", func(m sqlmock.Sqlmock) {
			expectNotifierUpdate(m, "user_otps").WillReturnResult(sqlmock.NewResult(0, 1))
		},
			func(ctx context.Context, r UserOTPRepository) error { return r.RecordFailure(ctx, 5, 3) }},
		{"MarkUsed", func(m sqlmock.Sqlmock) {
			expectNotifierUpdate(m, "user_otps").WillReturnResult(sqlmock.NewResult(0, 1))
		},
			func(ctx context.Context, r UserOTPRepository) error { return r.MarkUsed(ctx, 5) }},
		{"DeleteExpired", func(m sqlmock.Sqlmock) {
			m.ExpectExec(`DELETE FROM "user_otps"`).WillReturnResult(sqlmock.NewResult(0, 0))
		}, func(ctx context.Context, r UserOTPRepository) error {
			_, err := r.DeleteExpired(ctx, time.Now())
			return err
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock := newMockGormDB(t)
			mock.ExpectBegin()
			tc.expect(mock)
			mock.ExpectCommit()

			repo := NewUserOTPRepository(db)
			require.NoError(t, database.RunInTx(context.Background(), db, func(ctx context.Context) error {
				return tc.call(ctx, repo)
			}))
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestUserOTPRepository_FindValidByUserAndChannel_ErrorPaths(t *testing.T) {
	t.Run("not found returns nil", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		expectNotifierSelect(mock, "user_otps").WillReturnRows(sqlmock.NewRows([]string{"user_otp_id"}))

		otp, err := NewUserOTPRepository(db).FindValidByUserAndChannel(context.Background(), 1, "email_change")
		require.NoError(t, err)
		assert.Nil(t, otp)
	})
	t.Run("query error", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		expectNotifierSelect(mock, "user_otps").WillReturnError(assert.AnError)

		_, err := NewUserOTPRepository(db).FindValidByUserAndChannel(context.Background(), 1, "email_change")
		require.ErrorIs(t, err, assert.AnError)
	})
}
