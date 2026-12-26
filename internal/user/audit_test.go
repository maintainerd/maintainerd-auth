package user

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/cache"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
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

		require.NoError(t, svc.Record(auditCtx(), 42, 3, "terms_of_service", "1.0", "", ""))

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
	h := NewProfileHandler(svc, nil)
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
		assert.Contains(t, e.Changes, `"immediate":false`)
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

// ARC-002: the user service records the admin user actions the handler used
// to write; a refused or failed call records nothing.
func TestUserService_RecordsAudit(t *testing.T) {
	targetUUID := uuid.New()

	t.Run("set password records no password material", func(t *testing.T) {
		ur := &mockUserRepo{}
		adminTargetAndActor(ur, adminTargetUser())
		ur.updateByIDFn = func(any, any) (*User, error) { return &User{}, nil }
		db, mock := newMockGormDB(t)
		rec, log := testAudit(t)
		svc := mustUserService(UserServiceDeps{DB: db, UserRepo: ur, UserIdentityRepo: &mockUserIdentityRepo{},
			UserRoleRepo: &mockUserRoleRepo{}, RoleRepo: &mockRoleRepo{}, Tenants: &mockTenantIDs{},
			Providers: &mockProviders{}, ClientRepo: &mockClientRepo{},
			CacheInvalidator: cache.NopInvalidator{}, PasswordHistoryRepo: &stubPasswordHistoryRepo{}, Audit: rec})
		mock.ExpectBegin()
		expectCredentialRevocation(mock)
		mock.ExpectCommit()

		require.NoError(t, svc.SetPassword(auditCtx(), targetUUID, 1, adminSetPlaintext, true, uuid.New()))

		require.Len(t, log.entries, 1)
		e := log.entries[0]
		assert.Equal(t, "user.set_password", e.Action)
		assert.Equal(t, "user", e.ResourceType)
		assert.Equal(t, targetUUID.String(), e.ResourceID)
		assert.Equal(t, int64(1), e.TenantID)
		assert.JSONEq(t, `{"after":{"password_set":true,"temporary":true}}`, e.Changes)
		assert.NotContains(t, e.Changes, adminSetPlaintext)
	})
	t.Run("a refused set password records nothing", func(t *testing.T) {
		ur := &mockUserRepo{findByUUIDFn: func(any, ...string) (*User, error) { return nil, nil }}
		rec, log := testAudit(t)
		svc := mustUserService(UserServiceDeps{UserRepo: ur, Audit: rec})
		require.Error(t, svc.SetPassword(auditCtx(), targetUUID, 1, adminSetPlaintext, false, uuid.New()))
		assert.Empty(t, log.entries)
	})
	t.Run("requires a recorder", func(t *testing.T) {
		_, err := NewUserService(UserServiceDeps{})
		assert.Error(t, err)
	})
}

type recordingLockoutClearer struct {
	cleared []string
	err     error
}

func (c *recordingLockoutClearer) ClearLockout(_ context.Context, _ int64, identifier string) error {
	c.cleared = append(c.cleared, identifier)
	return c.err
}

func TestUserService_UnlockUser(t *testing.T) {
	target := userWithAccess(7, 3)
	target.Username, target.Email = "ann", "ann@example.com"
	users := &mockUserRepo{findByUUIDFn: func(any, ...string) (*User, error) { return target, nil }}

	t.Run("clears both identifiers and records the unlock", func(t *testing.T) {
		clearer := &recordingLockoutClearer{}
		rec, log := testAudit(t)
		svc := mustUserService(UserServiceDeps{UserRepo: users, LockoutClearer: clearer, Audit: rec})

		require.NoError(t, svc.UnlockUser(auditCtx(), target.UserUUID, 3))

		// The account key the sign-in charges, then the username and the email.
		assert.Equal(t, []string{"uid:7", "ann", "ann@example.com"}, clearer.cleared)
		require.Len(t, log.entries, 1)
		assert.Equal(t, "user.unlock", log.entries[0].Action)
		assert.Equal(t, target.UserUUID.String(), log.entries[0].ResourceID)
		assert.JSONEq(t, `{"after":{"lockout":"cleared"}}`, log.entries[0].Changes)
	})
	// AUN-026: the limiter's lock and count for what was typed are cleared too,
	// for the tenant's scope and the unscoped one, in either letter case.
	t.Run("clears the limiter lock of every typed form", func(t *testing.T) {
		mr := miniredis.RunT(t)
		cli := redis.NewClient(&redis.Options{Addr: mr.Addr()})
		security.InitRateLimiter(cli)
		t.Cleanup(func() { security.InitRateLimiter(nil) })
		mixed := userWithAccess(8, 3)
		mixed.Username, mixed.Email = "Ann", "Ann@Example.com"
		repo := &mockUserRepo{findByUUIDFn: func(any, ...string) (*User, error) { return mixed, nil }}
		keys := []string{}
		for _, scope := range []string{"3", "0"} {
			for _, id := range []string{"Ann", "ann", "Ann@Example.com", "ann@example.com"} {
				keys = append(keys, "rl:lock:"+scope+":"+id, "rl:count:"+scope+":"+id)
			}
		}
		for _, k := range keys {
			require.NoError(t, mr.Set(k, "1"))
		}
		require.NoError(t, mr.Set("rl:lock:3:someone-else", "1"))

		rec, _ := testAudit(t)
		svc := mustUserService(UserServiceDeps{UserRepo: repo, LockoutClearer: &recordingLockoutClearer{}, Audit: rec})
		require.NoError(t, svc.UnlockUser(auditCtx(), mixed.UserUUID, 3))

		for _, k := range keys {
			assert.False(t, mr.Exists(k), k)
		}
		assert.True(t, mr.Exists("rl:lock:3:someone-else"), "another identifier stays locked")
	})
	t.Run("unavailable without a clearer", func(t *testing.T) {
		rec, log := testAudit(t)
		svc := mustUserService(UserServiceDeps{UserRepo: users, Audit: rec})
		var unavailable *apperror.ServiceUnavailableError
		require.ErrorAs(t, svc.UnlockUser(auditCtx(), target.UserUUID, 3), &unavailable)
		assert.Empty(t, log.entries)
	})
	t.Run("a user outside the tenant is not found and nothing is cleared", func(t *testing.T) {
		clearer := &recordingLockoutClearer{}
		rec, log := testAudit(t)
		svc := mustUserService(UserServiceDeps{UserRepo: users, LockoutClearer: clearer, Audit: rec})
		var nf *apperror.NotFoundError
		require.ErrorAs(t, svc.UnlockUser(auditCtx(), target.UserUUID, 99), &nf)
		assert.Empty(t, clearer.cleared)
		assert.Empty(t, log.entries)
	})
	t.Run("a failed clear records nothing", func(t *testing.T) {
		rec, log := testAudit(t)
		svc := mustUserService(UserServiceDeps{UserRepo: users, LockoutClearer: &recordingLockoutClearer{err: errors.New("redis down")}, Audit: rec})
		require.Error(t, svc.UnlockUser(auditCtx(), target.UserUUID, 3))
		assert.Empty(t, log.entries)
	})
}

func TestUserService_AdminUnlinkIdentity(t *testing.T) {
	actorUUID, targetUUID, identityUUID := uuid.New(), uuid.New(), uuid.New()
	users := &mockUserRepo{
		findByUUIDFn: func(id any, _ ...string) (*User, error) {
			if id == actorUUID {
				return guardUser(guardActorID), nil
			}
			return guardUser(guardTargetID), nil
		},
		effectivePermissionNamesFn: func(int64, int64) ([]string, error) { return []string{"user:update"}, nil },
	}

	t.Run("unlinks and records the row", func(t *testing.T) {
		var got string
		unlinker := &mockIdentityUnlinker{adminUnlinkIdentityFn: func(_ context.Context, tenantID, actorUserID int64, userUUID uuid.UUID, identity string) error {
			assert.Equal(t, guardTenantID, tenantID)
			assert.Equal(t, int64(42), actorUserID)
			assert.Equal(t, targetUUID, userUUID)
			got = identity
			return nil
		}}
		rec, log := testAudit(t)
		svc := mustUserService(UserServiceDeps{UserRepo: users, IdentityUnlinker: unlinker, Audit: rec})

		require.NoError(t, svc.AdminUnlinkIdentity(auditCtx(), targetUUID, guardTenantID, identityUUID, 42, actorUUID))

		assert.Equal(t, identityUUID.String(), got)
		require.Len(t, log.entries, 1)
		e := log.entries[0]
		assert.Equal(t, "user.unlink_identity", e.Action)
		assert.Equal(t, "user_identity", e.ResourceType)
		assert.Equal(t, identityUUID.String(), e.ResourceID)
		assert.JSONEq(t, `{"after":{"identity_id":"`+identityUUID.String()+`"}}`, e.Changes)
	})
	t.Run("a more privileged target is refused before anything is unlinked", func(t *testing.T) {
		privileged := *users
		privileged.effectivePermissionNamesFn = func(userID, _ int64) ([]string, error) {
			if userID == guardTargetID {
				return []string{"user:update", "role:assign"}, nil
			}
			return []string{"user:update"}, nil
		}
		unlinker := &mockIdentityUnlinker{adminUnlinkIdentityFn: func(context.Context, int64, int64, uuid.UUID, string) error {
			t.Fatal("nothing may be unlinked")
			return nil
		}}
		rec, log := testAudit(t)
		svc := mustUserService(UserServiceDeps{UserRepo: &privileged, IdentityUnlinker: unlinker, Audit: rec})
		var forbidden *apperror.ForbiddenError
		require.ErrorAs(t, svc.AdminUnlinkIdentity(auditCtx(), targetUUID, guardTenantID, identityUUID, 42, actorUUID), &forbidden)
		assert.Empty(t, log.entries)
	})
	t.Run("a failed unlink records nothing", func(t *testing.T) {
		unlinker := &mockIdentityUnlinker{adminUnlinkIdentityFn: func(context.Context, int64, int64, uuid.UUID, string) error { return errNotFound }}
		rec, log := testAudit(t)
		svc := mustUserService(UserServiceDeps{UserRepo: users, IdentityUnlinker: unlinker, Audit: rec})
		require.Error(t, svc.AdminUnlinkIdentity(auditCtx(), targetUUID, guardTenantID, identityUUID, 42, actorUUID))
		assert.Empty(t, log.entries)
	})
	t.Run("fails closed without an unlinker", func(t *testing.T) {
		rec, log := testAudit(t)
		svc := mustUserService(UserServiceDeps{UserRepo: users, Audit: rec})
		require.Error(t, svc.AdminUnlinkIdentity(auditCtx(), targetUUID, guardTenantID, identityUUID, 42, actorUUID))
		assert.Empty(t, log.entries)
	})
}

// ARC-002 row 10: a change to a user writes its audit row in the transaction
// that makes the change, so neither can land without the other.
func TestUserService_AuditRowIsInTheChangesTransaction(t *testing.T) {
	ctx, target, actor, role := auditCtx(), uuid.New(), uuid.New(), uuid.New()
	for action, call := range map[string]func(UserService) error{
		"user.create": func(s UserService) error {
			_, err := s.Create(ctx, "ann", nil, nil, adminSetPlaintext, shared.StatusActive, nil, uuid.NewString(), actor)
			return err
		},
		"user.update": func(s UserService) error {
			_, err := s.Update(ctx, target, 1, "ann", nil, nil, shared.StatusActive, nil, actor)
			return err
		},
		"user.set_status": func(s UserService) error {
			_, err := s.SetStatus(ctx, target, 1, shared.StatusActive, actor)
			return err
		},
		"user.verify_email":          func(s UserService) error { _, err := s.VerifyEmail(ctx, target, 1, actor); return err },
		"user.verify_phone":          func(s UserService) error { _, err := s.VerifyPhone(ctx, target, 1, actor); return err },
		"user.set_password":          func(s UserService) error { return s.SetPassword(ctx, target, 1, adminSetPlaintext, false, actor) },
		"user.force_password_change": func(s UserService) error { return s.ForcePasswordChange(ctx, target, 1, true, actor) },
		"user.delete":                func(s UserService) error { _, err := s.DeleteByUUID(ctx, target, 1, actor); return err },
		"user.assign_roles": func(s UserService) error {
			_, err := s.AssignUserRoles(ctx, target, []uuid.UUID{role}, 1, actor)
			return err
		},
		"user.remove_role": func(s UserService) error { _, err := s.RemoveUserRole(ctx, target, role, 1, actor); return err },
	} {
		t.Run(action, func(t *testing.T) {
			ur, ui, urr, rr, tr, idp, cr := defaultMocks()
			ur.findByUUIDFn = func(any, ...string) (*User, error) {
				u := userWithAccess(1, 1)
				u.Username = "ann"
				return u, nil
			}
			ur.updateByIDFn = func(any, any) (*User, error) { return &User{}, nil }
			tr.idByUUIDFn = func(uuid.UUID) (int64, error) { return 1, nil }
			cr.findDefaultByTenantIDFn = func(int64) (*Client, error) { return &Client{ClientID: 1}, nil }
			aRole := Role{RoleID: 5, RoleUUID: role, TenantID: 1, Status: shared.StatusActive}
			rr.findByUUIDFn = func(any, ...string) (*Role, error) { return &aRole, nil }
			rr.findPaginatedFn = func(RoleRepositoryGetFilter) (*PaginationResult[Role], error) {
				return &PaginationResult[Role]{Data: []Role{aRole}}, nil
			}
			db, mock := newMockGormDB(t)
			mock.MatchExpectationsInOrder(false)
			mock.ExpectBegin()
			mock.ExpectQuery("tenant_members").WillReturnRows(sqlmock.NewRows([]string{"tenant_id", "is_system"}))
			mock.ExpectExec("DELETE FROM user_identities").WillReturnResult(sqlmock.NewResult(0, 1))
			expectCredentialRevocation(mock)
			mock.ExpectCommit()
			rec, log := testAudit(t)
			log.db = db
			svc := mustUserService(UserServiceDeps{DB: db, UserRepo: ur, UserIdentityRepo: ui, UserRoleRepo: urr, RoleRepo: rr, Tenants: tr, Providers: idp, ClientRepo: cr,
				CacheInvalidator: cache.NopInvalidator{}, PasswordHistoryRepo: &stubPasswordHistoryRepo{}, Audit: rec})

			require.NoError(t, call(svc))
			require.Len(t, log.entries, 1)
			assert.Equal(t, action, log.entries[0].Action)
			assert.Equal(t, []bool{true}, log.inTx)
		})
	}
}
