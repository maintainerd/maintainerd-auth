package authn

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TST-010 case 1: a reset link minted for a user of tenant 7 must not be
// redeemable through a client of tenant 5. The answer is the same generic
// "invalid or expired" as for an unknown link, the password is not written,
// and the transaction rolls back so the link stays usable in its own tenant.
func TestResetPassword_LinkFromAnotherTenantIsRefused(t *testing.T) {
	tok := "cross-tenant-token"
	userID := int64(42)
	db, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT \* FROM "user_tokens"`).WillReturnRows(validTokenRow(tok, userID, uuid.New()))
	mock.ExpectRollback()

	writes := 0
	svc := NewResetPasswordService(ResetPasswordServiceDeps{
		DB: db,
		UserRepo: &mockUserRepo{
			findByIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID, UserUUID: uuid.New(), TenantID: 7, Status: shared.StatusActive, Email: "u@test.com"}, nil
			},
			updateByIDFn: func(any, any) (*User, error) { writes++; return nil, nil },
		},
		UserTokenRepo: &mockUserTokenRepo{},
		ClientRepo: &mockClientRepo{
			findSystemFn: func() (*Client, error) {
				return &Client{ClientID: 1, IdentityProvider: &IdentityProvider{TenantID: 5}}, nil
			},
		},
		SessionRepo: &mockUserSessionRepo{},
	})

	resp, err := svc.ResetPassword(context.Background(), tok, strongPassword, nil, nil)

	require.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "invalid or expired reset token")
	assert.Zero(t, writes, "the password must not be written")
	assert.NoError(t, mock.ExpectationsWereMet())
}
