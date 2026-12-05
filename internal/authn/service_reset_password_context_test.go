package authn

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// UIX-113: the reset form learns which account a live link resets. The lookup
// never spends the token (sqlmock fails on any write it did not expect), and
// every unusable link answers with the same error.
func TestResetPasswordService_ResetPasswordContext(t *testing.T) {
	tok := "ctx-token"
	userID := int64(42)
	clientID := "cid"
	client := &mockClientRepo{findByIdentifierFn: func(string) (*Client, error) { return &Client{ClientID: 1, TenantID: 7}, nil }}
	activeUser := func(_ any, _ ...string) (*User, error) {
		return &User{UserID: userID, TenantID: 7, Username: "jdoe", Email: "jdoe@example.com", Status: shared.StatusActive}, nil
	}

	t.Run("live link: username and email, token untouched", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(`SELECT \* FROM "user_tokens"`).WillReturnRows(validTokenRow(tok, userID, uuid.New()))
		svc := NewResetPasswordService(ResetPasswordServiceDeps{
			DB:            db,
			UserRepo:      &mockUserRepo{findByIDFn: activeUser},
			UserTokenRepo: &mockUserTokenRepo{},
			ClientRepo:    client,
			SessionRepo:   &mockUserSessionRepo{},
		})
		got, err := svc.ResetPasswordContext(context.Background(), tok, &clientID)
		require.NoError(t, err)
		assert.Equal(t, &ResetPasswordContextResponseDTO{Username: "jdoe", Email: "jdoe@example.com"}, got)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	valid := func() *sqlmock.Rows { return validTokenRow(tok, userID, uuid.New()) }
	unusable := []struct {
		name string
		rows func() *sqlmock.Rows
		user func(any, ...string) (*User, error)
	}{
		{"unknown or spent token", func() *sqlmock.Rows { return sqlmock.NewRows(tokenColumns) }, activeUser},
		{"expired token", func() *sqlmock.Rows { return expiredTokenRow(tok, userID, uuid.New()) }, activeUser},
		{"revoked token", func() *sqlmock.Rows { return revokedTokenRow(tok, userID, uuid.New()) }, activeUser},
		{"user gone", valid, func(any, ...string) (*User, error) { return nil, nil }},
		{"user in another tenant", valid, func(any, ...string) (*User, error) {
			return &User{UserID: userID, TenantID: 8, Status: shared.StatusActive}, nil
		}},
		{"inactive user", valid, func(any, ...string) (*User, error) {
			return &User{UserID: userID, TenantID: 7, Status: shared.StatusInactive}, nil
		}},
	}
	for _, tc := range unusable {
		t.Run(tc.name+" answers the one generic error", func(t *testing.T) {
			db, mock := newMockGormDB(t)
			mock.ExpectQuery(`SELECT \* FROM "user_tokens"`).WillReturnRows(tc.rows())
			svc := NewResetPasswordService(ResetPasswordServiceDeps{
				DB:            db,
				UserRepo:      &mockUserRepo{findByIDFn: tc.user},
				UserTokenRepo: &mockUserTokenRepo{},
				ClientRepo:    client,
				SessionRepo:   &mockUserSessionRepo{},
			})
			got, err := svc.ResetPasswordContext(context.Background(), tok, &clientID)
			assert.Nil(t, got)
			var unauthorized *apperror.UnauthorizedError
			require.ErrorAs(t, err, &unauthorized)
			assert.Equal(t, resetLinkInvalidMessage, err.Error())
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}

	t.Run("database failure stays internal", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(`SELECT \* FROM "user_tokens"`).WillReturnError(errors.New("down"))
		svc := NewResetPasswordService(ResetPasswordServiceDeps{
			DB:            db,
			UserRepo:      &mockUserRepo{},
			UserTokenRepo: &mockUserTokenRepo{},
			ClientRepo:    client,
			SessionRepo:   &mockUserSessionRepo{},
		})
		_, err := svc.ResetPasswordContext(context.Background(), tok, &clientID)
		var internal *apperror.InternalError
		require.ErrorAs(t, err, &internal)
	})
}
