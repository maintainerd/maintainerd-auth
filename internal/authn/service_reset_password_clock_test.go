package authn

import (
	"context"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/clock"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TST-027 case 1: a reset link expires on the service clock, to the second.
// At expires_at the link is still checked further (this fixture is revoked, so
// the next check refuses it as revoked); one second later it is expired.
func TestResetPasswordService_ExpiryBoundaryOnTheInjectedClock(t *testing.T) {
	exp := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name string
		at   time.Time
		want string
	}{
		{"T-1s", exp.Add(-time.Second), "reset token has been revoked"},
		{"T", exp, "reset token has been revoked"},
		{"T+1s", exp.Add(time.Second), "reset token has expired"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock := newMockGormDB(t)
			mock.ExpectBegin()
			mock.ExpectQuery(`SELECT \* FROM "user_tokens"`).WillReturnRows(sqlmock.NewRows(tokenColumns).AddRow(
				int64(1), uuid.New(), int64(7), shared.TokenTypePasswordReset, "h", nil, nil, true, &exp, exp, nil))
			mock.ExpectRollback()
			svc := NewResetPasswordService(ResetPasswordServiceDeps{
				DB:            db,
				Clock:         clock.NewFake(tc.at),
				UserRepo:      &mockUserRepo{},
				UserTokenRepo: &mockUserTokenRepo{},
				ClientRepo: &mockClientRepo{
					findSystemFn: func() (*Client, error) { return &Client{ClientID: 1}, nil },
				},
				SessionRepo: &mockUserSessionRepo{},
			})

			_, err := svc.ResetPassword(context.Background(), "raw-token", strongPassword, nil, nil)

			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.want)
		})
	}
}
