package user

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
)

// auditCtx is a request from user 42 in tenant 3.
func auditCtx() context.Context {
	ctx := middleware.WithAuthContextValue(context.Background(), &authctx.AuthContext{User: &authctx.AuthUser{UserID: 42}})
	return tenancy.With(ctx, &tenancy.Scope{TenantID: 3})
}

func TestNewUserServices_RequireAnAuditRecorder(t *testing.T) {
	_, err := NewUserConsentService(&fakeConsentRepo{}, nil)
	assert.Error(t, err)
	_, err = NewUserTrustedDeviceService(&recordingTrustedDeviceRepo{}, nil)
	assert.Error(t, err)
	_, err = NewDataErasureService(DataErasureServiceDeps{Repo: &mockErasureRepo{}})
	assert.Error(t, err)
}

// ARC-002: consent grants and withdrawals record their own audit row.
func TestUserConsentService_RecordsAudit(t *testing.T) {
	t.Run("self-service grant", func(t *testing.T) {
		rec, log := testAudit(t)
		svc, err := NewUserConsentService(&fakeConsentRepo{}, rec)
		require.NoError(t, err)

		require.NoError(t, svc.Grant(auditCtx(), 42, 3, "privacy_policy", "v2", "10.0.0.1", "ua"))

		require.Len(t, log.entries, 1)
		e := log.entries[0]
		assert.Equal(t, "consent.record", e.Action)
		assert.Equal(t, "user_consent", e.ResourceType)
		assert.Equal(t, int64(3), e.TenantID)
		assert.Empty(t, e.ResourceID)
		require.NotNil(t, e.ActorUserID)
		assert.Equal(t, int64(42), *e.ActorUserID)
		assert.JSONEq(t, `{"after":{"consent_type":"privacy_policy","policy_version":"v2"}}`, e.Changes)
	})
	t.Run("registration path writes no audit row", func(t *testing.T) {
		rec, log := testAudit(t)
		svc, err := NewUserConsentService(&fakeConsentRepo{}, rec)
		require.NoError(t, err)

		require.NoError(t, svc.Record(auditCtx(), nil, 42, 3, "terms_of_service", "1.0", "", ""))

		assert.Empty(t, log.entries)
	})
	t.Run("admin withdrawal names the subject", func(t *testing.T) {
		rec, log := testAudit(t)
		svc, err := NewUserConsentService(&fakeConsentRepo{}, rec)
		require.NoError(t, err)
		subject, admin := uuid.New(), int64(42)

		require.NoError(t, svc.Withdraw(auditCtx(), ConsentWithdrawal{UserID: 7, UserUUID: subject, TenantID: 3, ActorUserID: &admin, ConsentType: "privacy_policy"}))

		require.Len(t, log.entries, 1)
		e := log.entries[0]
		assert.Equal(t, "consent.withdraw", e.Action)
		assert.Equal(t, subject.String(), e.ResourceID)
		require.NotNil(t, e.ResourceUUID)
		assert.Equal(t, subject, *e.ResourceUUID)
		assert.JSONEq(t, `{"after":{"consent_type":"privacy_policy"}}`, e.Changes)
	})
	t.Run("self-service withdrawal names no resource", func(t *testing.T) {
		rec, log := testAudit(t)
		svc, err := NewUserConsentService(&fakeConsentRepo{}, rec)
		require.NoError(t, err)

		require.NoError(t, svc.Withdraw(auditCtx(), ConsentWithdrawal{UserID: 42, TenantID: 3, ConsentType: "privacy_policy"}))

		require.Len(t, log.entries, 1)
		assert.Empty(t, log.entries[0].ResourceID)
		assert.Nil(t, log.entries[0].ResourceUUID)
	})
}

type failingDeleteDeviceRepo struct{ recordingTrustedDeviceRepo }

func (r *failingDeleteDeviceRepo) DeleteByUUID(context.Context, any) error {
	return errors.New("db down")
}

// ARC-002: a trusted-device removal records its own row; a failed one none.
func TestUserTrustedDeviceService_RecordsAudit(t *testing.T) {
	device := uuid.NewString()
	for _, tc := range []struct {
		name, action string
		call         func(UserTrustedDeviceService) error
	}{
		{"self-service delete", "device.delete", func(s UserTrustedDeviceService) error { return s.DeleteDevice(auditCtx(), device) }},
		{"admin revoke", "device.admin_revoke", func(s UserTrustedDeviceService) error { return s.RevokeUserDevice(auditCtx(), device) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec, log := testAudit(t)
			svc, err := NewUserTrustedDeviceService(&recordingTrustedDeviceRepo{}, rec)
			require.NoError(t, err)

			require.NoError(t, tc.call(svc))

			require.Len(t, log.entries, 1)
			e := log.entries[0]
			assert.Equal(t, tc.action, e.Action)
			assert.Equal(t, "trusted_device", e.ResourceType)
			assert.Equal(t, device, e.ResourceID)
			assert.Equal(t, int64(3), e.TenantID)
			assert.JSONEq(t, `{"before":{"device_id":"`+device+`"}}`, e.Changes)
		})
	}
	t.Run("failed delete records nothing", func(t *testing.T) {
		rec, log := testAudit(t)
		svc, err := NewUserTrustedDeviceService(&failingDeleteDeviceRepo{}, rec)
		require.NoError(t, err)

		require.Error(t, svc.DeleteDevice(auditCtx(), device))
		assert.Empty(t, log.entries)
	})
}

// ARC-002: an erasure request records its own row, including the idempotent
// repeat that returns the open request; a failed create records nothing.
func TestDataErasureService_RecordsAudit(t *testing.T) {
	subject := uuid.New()
	in := RequestErasureInput{TenantID: 3, UserID: 9, UserUUID: subject, Reason: "gdpr"}
	for _, tc := range []struct {
		name    string
		repo    *mockErasureRepo
		wantRow bool
	}{
		{"new request", &mockErasureRepo{}, true},
		{"open request returned", &mockErasureRepo{findActiveFn: func(int64) (*DataErasureRequest, error) {
			return &DataErasureRequest{Status: "pending"}, nil
		}}, true},
		{"failed create", &mockErasureRepo{createFn: func(*DataErasureRequest) (*DataErasureRequest, error) {
			return nil, errors.New("db down")
		}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec, log := testAudit(t)
			svc := newErasureSvc(t, DataErasureServiceDeps{Repo: tc.repo, Anonymizer: &mockAnonymizer{}, Audit: rec})

			_, err := svc.RequestErasure(auditCtx(), in)

			if !tc.wantRow {
				require.Error(t, err)
				assert.Empty(t, log.entries)
				return
			}
			require.NoError(t, err)
			require.Len(t, log.entries, 1)
			e := log.entries[0]
			assert.Equal(t, "erasure.request_create", e.Action)
			assert.Equal(t, "data_erasure_request", e.ResourceType)
			assert.Equal(t, int64(3), e.TenantID)
			require.NotNil(t, e.ActorUserID)
			assert.Equal(t, int64(42), *e.ActorUserID)
			assert.JSONEq(t, `{"after":{"target_user_id":"`+subject.String()+`","reason":"gdpr"}}`, e.Changes)
		})
	}
}
