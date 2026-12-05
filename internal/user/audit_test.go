package user

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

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

// ARC-002: a profile write records its own row under the op the transport
// names; a failed write records none.
func TestProfileService_RecordsAudit(t *testing.T) {
	userUUID, profileUUID := uuid.New(), uuid.New()
	users := &mockUserRepo{findByUUIDFn: func(_ any, _ ...string) (*User, error) {
		return &User{UserID: 7, UserUUID: userUUID}, nil
	}}
	newSvc := func(t *testing.T, profiles *mockProfileRepo) (ProfileService, *captureAuditLogger) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		rec, log := testAudit(t)
		svc, err := NewProfileService(db, profiles, users, rec)
		require.NoError(t, err)
		return svc, log
	}

	t.Run("create or update default profile", func(t *testing.T) {
		svc, log := newSvc(t, &mockProfileRepo{})
		res, err := svc.CreateOrUpdateProfile(auditCtx(), userUUID, "Ann", nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
		require.NoError(t, err)
		require.Len(t, log.entries, 1)
		e := log.entries[0]
		assert.Equal(t, "profile.create_or_update", e.Action)
		assert.Equal(t, "profile", e.ResourceType)
		assert.Equal(t, res.ProfileUUID.String(), e.ResourceID)
		assert.Equal(t, int64(3), e.TenantID)
		assert.Contains(t, e.Changes, `"after":{`)
		assert.Contains(t, e.Changes, `"FirstName":"Ann"`)
	})
	for _, op := range []ProfileOp{ProfileOpCreate, ProfileOpUpdate, ProfileOpAdminCreate, ProfileOpAdminUpdate} {
		t.Run(string(op), func(t *testing.T) {
			svc, log := newSvc(t, &mockProfileRepo{})
			_, err := svc.CreateOrUpdateSpecificProfile(auditCtx(), op, profileUUID, userUUID, "Ann", nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
			require.NoError(t, err)
			require.Len(t, log.entries, 1)
			assert.Equal(t, string(op), log.entries[0].Action)
			assert.Equal(t, profileUUID.String(), log.entries[0].ResourceID)
		})
	}
	for _, op := range []ProfileOp{ProfileOpDelete, ProfileOpAdminDelete} {
		t.Run(string(op), func(t *testing.T) {
			svc, log := newSvc(t, &mockProfileRepo{findByUUIDFn: func(_ any, _ ...string) (*Profile, error) {
				return &Profile{ProfileUUID: profileUUID, UserID: 7}, nil
			}})
			_, err := svc.DeleteByUUID(auditCtx(), op, profileUUID, userUUID)
			require.NoError(t, err)
			require.Len(t, log.entries, 1)
			assert.Equal(t, string(op), log.entries[0].Action)
			assert.JSONEq(t, `{"before":{"id":"`+profileUUID.String()+`"}}`, log.entries[0].Changes)
		})
	}
	t.Run("a refused delete records nothing", func(t *testing.T) {
		rec, log := testAudit(t)
		svc, err := NewProfileService(nil, &mockProfileRepo{findByUUIDFn: func(_ any, _ ...string) (*Profile, error) {
			return &Profile{ProfileUUID: profileUUID, UserID: 99}, nil
		}}, users, rec)
		require.NoError(t, err)
		_, err = svc.DeleteByUUID(auditCtx(), ProfileOpDelete, profileUUID, userUUID)
		require.Error(t, err)
		assert.Empty(t, log.entries)
	})
	t.Run("requires a recorder", func(t *testing.T) {
		_, err := NewProfileService(nil, &mockProfileRepo{}, users, nil)
		assert.Error(t, err)
	})
}

// The REST handlers and the gRPC handler name the op the route serves.
func TestProfileHandlers_NameTheirAuditOp(t *testing.T) {
	assert.Equal(t, []ProfileOp{ProfileOpCreate}, profileOpsOf(t, func(h *ProfileHandler, w http.ResponseWriter, r *http.Request) { h.CreateProfile(w, r) }, false))
	assert.Equal(t, []ProfileOp{ProfileOpUpdate}, profileOpsOf(t, func(h *ProfileHandler, w http.ResponseWriter, r *http.Request) { h.UpdateProfile(w, r) }, false))
	assert.Equal(t, []ProfileOp{ProfileOpDelete}, profileOpsOf(t, func(h *ProfileHandler, w http.ResponseWriter, r *http.Request) { h.DeleteByUUID(w, r) }, false))
	assert.Equal(t, []ProfileOp{ProfileOpAdminCreate}, profileOpsOf(t, func(h *ProfileHandler, w http.ResponseWriter, r *http.Request) { h.AdminCreateProfile(w, r) }, true))
	assert.Equal(t, []ProfileOp{ProfileOpAdminUpdate}, profileOpsOf(t, func(h *ProfileHandler, w http.ResponseWriter, r *http.Request) { h.AdminUpdateProfile(w, r) }, true))
	assert.Equal(t, []ProfileOp{ProfileOpAdminDelete}, profileOpsOf(t, func(h *ProfileHandler, w http.ResponseWriter, r *http.Request) { h.AdminDeleteProfile(w, r) }, true))
}

// profileOpsOf runs one profile route against a mock service and returns the
// ops it passed.
func profileOpsOf(t *testing.T, call func(*ProfileHandler, http.ResponseWriter, *http.Request), admin bool) []ProfileOp {
	t.Helper()
	svc := &mockProfileService{}
	h := NewProfileHandler(svc)
	if admin {
		h = adminProfileHandler(svc)
	}
	r := jsonReq(t, http.MethodPost, "/", validProfileBody())
	r = withChiParam(r, "user_uuid", uuid.NewString())
	r = withChiParam(r, "profile_uuid", uuid.NewString())
	r = withTenantAndUser(r)
	w := httptest.NewRecorder()
	call(h, w, r)
	require.Less(t, w.Code, 300, w.Body.String())
	return svc.ops
}

// selfCtx is user 42 (selfUUID) acting on their own account in tenant 3.
var selfUUID = uuid.MustParse("6f1c8f0e-1b7a-4b1e-9d8a-2a8f7c3e5d10")

func selfCtx() context.Context {
	ctx := middleware.WithAuthContextValue(context.Background(), &authctx.AuthContext{User: &authctx.AuthUser{UserID: 42, UserUUID: selfUUID}})
	return tenancy.With(ctx, &tenancy.Scope{TenantID: 3})
}

// ARC-002: the account service records the caller's own account changes; the
// row names the caller's account. A failed or refused change records nothing.
func TestAccountService_RecordsAudit(t *testing.T) {
	t.Run("account deletion", func(t *testing.T) {
		f := newDeletionFixture(t, "14", false)
		rec, log := testAudit(t)
		f.svc.audit = rec
		f.expectRequestTx()

		res, err := f.svc.DeleteAccount(selfCtx(), deletionUserID, "correctpass")
		require.NoError(t, err)

		require.Len(t, log.entries, 1)
		e := log.entries[0]
		assert.Equal(t, "account.delete", e.Action)
		assert.Equal(t, "account", e.ResourceType)
		assert.Equal(t, selfUUID.String(), e.ResourceID)
		assert.Equal(t, int64(3), e.TenantID)
		require.NotNil(t, e.ActorUserID)
		assert.Equal(t, int64(42), *e.ActorUserID)
		assert.Contains(t, e.Changes, `"erased":false`)
		assert.Contains(t, e.Changes, res.ScheduledFor.Format("2006-01-02"))
	})
	t.Run("a refused deletion records nothing", func(t *testing.T) {
		f := newDeletionFixture(t, "14", false)
		rec, log := testAudit(t)
		f.svc.audit = rec
		_, err := f.svc.DeleteAccount(selfCtx(), deletionUserID, "wrongpass")
		require.Error(t, err)
		assert.Empty(t, log.entries)
	})
	t.Run("admin cancels a deletion", func(t *testing.T) {
		target := uuid.New()
		scheduled := time.Now().AddDate(0, 0, 3)
		f := newDeletionFixture(t, "14", false)
		rec, log := testAudit(t)
		f.svc.audit = rec
		f.svc.userRepo.(*mockUserRepo).findByUUIDFn = func(any, ...string) (*User, error) {
			return &User{UserID: deletionUserID, UserUUID: target, TenantID: 1, DeletionScheduledFor: &scheduled}, nil
		}
		f.mock.ExpectBegin()
		f.mock.ExpectCommit()

		require.NoError(t, f.svc.CancelAccountDeletionByAdmin(selfCtx(), target, 1, deletionUserID))

		require.Len(t, log.entries, 1)
		e := log.entries[0]
		assert.Equal(t, "user.deletion_cancel", e.Action)
		assert.Equal(t, "user", e.ResourceType)
		assert.Equal(t, target.String(), e.ResourceID)
		assert.Equal(t, int64(1), e.TenantID)
		assert.JSONEq(t, `{"after":{"deletion":"cancelled"}}`, e.Changes)
	})
	t.Run("revoke one session", func(t *testing.T) {
		rec, log := testAudit(t)
		svc := &accountService{audit: rec, sessions: &mockSessionService{}}
		session := uuid.New()

		require.NoError(t, svc.RevokeSession(selfCtx(), 42, session))

		require.Len(t, log.entries, 1)
		e := log.entries[0]
		assert.Equal(t, "account.revoke_session", e.Action)
		assert.Equal(t, "session", e.ResourceType)
		assert.Equal(t, session.String(), e.ResourceID)
		assert.JSONEq(t, `{"after":{"session_id":"`+session.String()+`"}}`, e.Changes)
	})
	t.Run("revoke all sessions", func(t *testing.T) {
		rec, log := testAudit(t)
		svc := &accountService{audit: rec, sessions: &mockSessionService{}}

		require.NoError(t, svc.RevokeAllSessions(selfCtx(), 42))

		require.Len(t, log.entries, 1)
		assert.Equal(t, "account.revoke_all_sessions", log.entries[0].Action)
		assert.Equal(t, selfUUID.String(), log.entries[0].ResourceID)
		assert.JSONEq(t, `{"after":{"all_sessions_revoked":true}}`, log.entries[0].Changes)
	})
	t.Run("a failed session revoke records nothing", func(t *testing.T) {
		rec, log := testAudit(t)
		svc := &accountService{audit: rec, sessions: &mockSessionService{
			revokeSessionFn:     func(int64, uuid.UUID) error { return errors.New("db down") },
			revokeAllSessionsFn: func(int64) error { return errors.New("db down") },
		}}
		require.Error(t, svc.RevokeSession(selfCtx(), 42, uuid.New()))
		require.Error(t, svc.RevokeAllSessions(selfCtx(), 42))
		assert.Empty(t, log.entries)
	})
	t.Run("revoke other sessions", func(t *testing.T) {
		rec, log := testAudit(t)
		svc := &accountService{audit: rec, sessionRepo: &stubSessionRevoker{}}

		require.NoError(t, svc.RevokeOtherSessions(selfCtx(), 42, uuid.New()))

		require.Len(t, log.entries, 1)
		assert.Equal(t, "account.revoke_other_sessions", log.entries[0].Action)
		assert.JSONEq(t, `{"after":{"other_sessions_revoked":true}}`, log.entries[0].Changes)
	})
}
