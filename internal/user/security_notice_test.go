package user

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/notifier"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// captureSecurityNotices records every mail sent while the test runs.
func captureSecurityNotices(t *testing.T) *[]email.SendEmailParams {
	t.Helper()
	orig := email.SendEmail
	t.Cleanup(func() { email.SendEmail = orig })
	var sent []email.SendEmailParams
	email.SendEmail = func(_ context.Context, _ *email.Mailer, p email.SendEmailParams) error {
		sent = append(sent, p)
		return nil
	}
	return &sent
}

// IDP-005/IDP-022: an identifier change mails the account holder.
func TestAccountService_IdentifierChangesNotifyTheOwner(t *testing.T) {
	hashed, _ := security.HashPassword(context.Background(), []byte("correctpass"))
	pw := string(hashed)
	owner := func() *User {
		return &User{UserID: 42, UserUUID: uuid.New(), TenantID: 3, Email: "owner@example.com", Password: &pw}
	}

	t.Run("username change", func(t *testing.T) {
		sent := captureSecurityNotices(t)
		svc := newAccountSvc(&mockUserRepo{
			findByIDFn:       func(_ any, _ ...string) (*User, error) { return owner(), nil },
			findByUsernameFn: func(_ string) (*User, error) { return nil, nil },
			updateUsernameFn: func(_ uuid.UUID, _ string) error { return nil },
		})
		require.NoError(t, svc.ChangeUsername(context.Background(), 42, "newname", "correctpass"))
		require.Len(t, *sent, 1)
		assert.Equal(t, "owner@example.com", (*sent)[0].To)
		assert.Equal(t, int64(3), (*sent)[0].TenantID)
		assert.Contains(t, (*sent)[0].BodyPlain, email.NoticeUsernameChanged)
	})

	t.Run("phone verified", func(t *testing.T) {
		sent := captureSecurityNotices(t)
		svc := newAccountSvc(
			&mockUserOTPRepo{findValidFn: func(string, string) (*notifier.UserOTP, error) {
				return &notifier.UserOTP{UserOTPID: 1, OTPHash: crypto.HashAuthorizationCode("123456")}, nil
			}},
			&mockUserRepo{
				findByIDFn:   func(_ any, _ ...string) (*User, error) { return owner(), nil },
				updateByIDFn: func(any, any) (*User, error) { return owner(), nil },
			},
		)
		require.NoError(t, svc.VerifyPhone(context.Background(), 42, "+15550001111", "123456"))
		require.Len(t, *sent, 1)
		assert.Contains(t, (*sent)[0].BodyPlain, email.NoticePhoneChanged)
	})

	// IDP-022: a verified phone belongs to one account per tenant.
	t.Run("a phone another account verified is a conflict", func(t *testing.T) {
		sent := captureSecurityNotices(t)
		svc := newAccountSvc(
			&mockUserOTPRepo{findValidFn: func(string, string) (*notifier.UserOTP, error) {
				return &notifier.UserOTP{UserOTPID: 1, OTPHash: crypto.HashAuthorizationCode("123456")}, nil
			}},
			&mockUserRepo{updateByIDFn: func(any, any) (*User, error) { return nil, gorm.ErrDuplicatedKey }},
		)
		err := svc.VerifyPhone(context.Background(), 42, "+15550001111", "123456")
		var conflict *apperror.ConflictError
		require.ErrorAs(t, err, &conflict)
		assert.Empty(t, *sent)
	})
}
