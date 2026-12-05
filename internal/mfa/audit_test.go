package mfa

import (
	"context"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
)

type captureAuditLogger struct{ entries []auditlog.LogEntry }

func (c *captureAuditLogger) Log(_ context.Context, e auditlog.LogEntry) error {
	c.entries = append(c.entries, e)
	return nil
}

func discardRecorder(t *testing.T) *auditlog.Recorder {
	t.Helper()
	rec, err := auditlog.NewRecorder(&captureAuditLogger{})
	require.NoError(t, err)
	return rec
}

func TestNewMFAService_RequiresAnAuditRecorder(t *testing.T) {
	_, err := NewMFAService(MFAServiceDeps{})
	require.Error(t, err)

	svc, err := NewMFAService(MFAServiceDeps{Audit: discardRecorder(t)})
	require.NoError(t, err)
	assert.IsType(t, &mfaService{}, svc)
}

// PLT-013, ARC-002: an admin wiping another user's MFA writes one management
// audit row from the service, on success and on failure.
func TestMFAService_AdminReset_RecordsAudit(t *testing.T) {
	adminCtx := middleware.WithAuthContextValue(context.Background(), &authctx.AuthContext{User: &authctx.AuthUser{UserID: 99}})
	cases := []struct {
		name        string
		method      string
		found       bool
		wantAction  string
		wantMethod  string
		wantOutcome string
	}{
		{"reset all success", "", true, "mfa.admin_reset", "all", "success"},
		{"reset all failure", "", false, "mfa.admin_reset", "all", "failure"},
		{"reset one method success", "totp", true, "mfa.admin_reset_method", "totp", "success"},
		{"reset one method failure", "totp", false, "mfa.admin_reset_method", "totp", "failure"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock := newMockGormDB(t)
			var target *User
			if tc.found {
				target = &User{UserID: mfaTestUserID}
				expectUserTenantIDLookup(mock, 1)
				mock.ExpectBegin()
				expectMFAUpdate(mock, "users").WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
				mock.ExpectBegin()
				expectMFAUpdate(mock, "user_trusted_devices").WillReturnResult(sqlmock.NewResult(0, 2))
				mock.ExpectCommit()
			}
			logger := &captureAuditLogger{}
			rec, err := auditlog.NewRecorder(logger)
			require.NoError(t, err)
			svc := &mfaService{
				db: db, audit: rec,
				userRepo:            &mockUserRepo{findByUUID: target, findByID: target},
				mfaTotpRepo:         &mockMFATOTPSecretRepo{},
				mfaBackupCodeRepo:   &mockMFABackupCodeRepo{},
				mfaWebAuthnCredRepo: &mockMFAWebAuthnCredentialRepo{},
				mfaPhoneRepo:        &mockMFAPhoneRepo{}, emailOTPRepo: &mockMFAEmailRepo{},
				authEventService: &mockAuthEventService{},
			}

			if tc.method == "" {
				err = svc.AdminResetMFA(adminCtx, mfaTestUserUUID.String(), 99, 1)
			} else {
				err = svc.AdminResetMFAMethod(adminCtx, mfaTestUserUUID.String(), tc.method, 99, 1)
			}
			if tc.found {
				require.NoError(t, err)
				assertExpectationsMet(t, mock)
			} else {
				require.Error(t, err)
			}

			require.Len(t, logger.entries, 1)
			e := logger.entries[0]
			assert.Equal(t, tc.wantAction, e.Action)
			assert.Equal(t, tc.wantOutcome, e.Outcome)
			assert.Equal(t, "user_mfa", e.ResourceType)
			assert.Equal(t, mfaTestUserUUID.String(), e.ResourceID)
			assert.Equal(t, int64(1), e.TenantID)
			require.NotNil(t, e.ActorUserID)
			assert.Equal(t, int64(99), *e.ActorUserID)
			require.NotNil(t, e.ResourceUUID)
			assert.Equal(t, mfaTestUserUUID, *e.ResourceUUID)
			assert.JSONEq(t, `{"after":{"method":"`+tc.wantMethod+`"}}`, e.Changes)
		})
	}
}
