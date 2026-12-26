package user

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	authv1 "github.com/maintainerd/maintainerd-auth/api/gen/maintainerd/auth/v1"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
)

// ownerAndHelpdesk is a tenant with its owner (user 99) and an admin (user 5)
// who may update users but is not the owner.
func ownerAndHelpdesk(owner, helpdesk uuid.UUID) *mockUserRepo {
	member := func(id int64, u uuid.UUID) *User {
		return &User{UserID: id, UserUUID: u, TenantID: tenantID, UserIdentities: []UserIdentity{{TenantID: tenantID, Tenant: &Tenant{TenantID: tenantID}}}}
	}
	return &mockUserRepo{
		findByUUIDFn: func(id any, _ ...string) (*User, error) {
			switch id {
			case owner, owner.String():
				return member(99, owner), nil
			case helpdesk, helpdesk.String():
				return member(5, helpdesk), nil
			}
			return nil, nil
		},
		isTenantOwnerFn: func(userID, _ int64) (bool, error) { return userID == 99, nil },
	}
}

// IDP-005 on the admin changes that lacked it: an admin who may not manage a
// user cannot change that user's profiles, trusted devices or consents either.
func TestAdminChanges_RefuseAMorePrivilegedUser(t *testing.T) {
	owner, helpdesk := uuid.New(), uuid.New()
	targets := usersOver(ownerAndHelpdesk(owner, helpdesk))
	changed := false
	profiles := NewProfileHandler(&mockProfileService{
		deleteByUUIDFn: func(uuid.UUID, uuid.UUID) (*ProfileServiceDataResult, error) {
			changed = true
			return &ProfileServiceDataResult{}, nil
		},
	}, targets)
	devices := NewUserTrustedDeviceHandler(&mockUserTrustedDeviceService{
		listDevicesFn: func(context.Context, int64) ([]UserTrustedDevice, error) {
			return []UserTrustedDevice{{UserTrustedDeviceUUID: testResourceUUID}}, nil
		},
		deleteDeviceFn: func(context.Context, string) error { changed = true; return nil },
	}, targets)
	consents := NewUserConsentHandler(&mockUserConsentService{}, targets)

	for name, tc := range map[string]struct {
		handle http.HandlerFunc
		body   any
	}{
		"create profile":   {profiles.AdminCreateProfile, validProfileBody()},
		"update profile":   {profiles.AdminUpdateProfile, validProfileBody()},
		"delete profile":   {profiles.AdminDeleteProfile, nil},
		"revoke device":    {devices.DeleteUserDevice, nil},
		"withdraw consent": {consents.WithdrawUserConsent, map[string]string{"consent_type": "privacy_policy"}},
	} {
		t.Run(name, func(t *testing.T) {
			call := func(target, actor uuid.UUID) int {
				r := jsonReq(t, http.MethodPost, "/users/x", tc.body)
				r = middleware.WithAuthContext(r, &authctx.AuthContext{User: &authctx.AuthUser{UserID: 5, UserUUID: actor}, Tenant: &authctx.AuthTenant{TenantID: tenantID}})
				for k, v := range map[string]string{"user_uuid": target.String(), "profile_uuid": testResourceUUID.String(), "device_uuid": testResourceUUID.String()} {
					r = withChiParam(r, k, v)
				}
				w := httptest.NewRecorder()
				tc.handle(w, r)
				return w.Code
			}
			changed = false
			assert.Equal(t, http.StatusForbidden, call(owner, helpdesk))
			assert.False(t, changed, "nothing is written")
			assert.Less(t, call(owner, owner), 300, "the owner manages their own account")
			assert.Equal(t, http.StatusNotFound, call(uuid.New(), helpdesk), "an unknown user, or another tenant's")
		})
	}

	t.Run("reading is not managing", func(t *testing.T) {
		got, err := targets.FindInTenant(context.Background(), owner, tenantID)
		require.NoError(t, err)
		assert.Equal(t, int64(99), got.UserID)
	})
}

// The gRPC profile changes hold a delegated user to the same rule; a service
// acting alone is held to its policy by the interceptor.
func TestUserProfileGRPC_ChangesHoldTheUserToTheSameRule(t *testing.T) {
	refuse := &mockUserService{assertCanManageFn: func(uuid.UUID, int64, uuid.UUID) error { return apperror.NewForbidden("no") }}
	h := NewUserProfileGRPCHandler(&testUserTenantResolver{}, &mockProfileService{}, refuse)
	tid, uid, pid := uuid.NewString(), uuid.NewString(), uuid.NewString()
	asUser := middleware.WithAuthContextValue(profileCallerCtx(1), &authctx.AuthContext{
		User: &authctx.AuthUser{UserUUID: uuid.New()}, Tenant: &authctx.AuthTenant{TenantID: 1}})

	for name, call := range map[string]func(context.Context) error{
		"set default": func(ctx context.Context) error {
			_, err := h.SetDefaultUserProfile(ctx, &authv1.SetDefaultUserProfileRequest{TenantId: tid, UserId: uid, ProfileId: pid})
			return err
		},
		"delete": func(ctx context.Context) error {
			_, err := h.DeleteUserProfile(ctx, &authv1.DeleteUserProfileRequest{TenantId: tid, UserId: uid, ProfileId: pid})
			return err
		},
		"update": func(ctx context.Context) error {
			_, err := h.UpdateUserProfile(ctx, &authv1.UpdateUserProfileRequest{TenantId: tid, UserId: uid, ProfileId: pid, FirstName: "A"})
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, codes.PermissionDenied, status.Code(call(asUser)))
		})
	}
	_, err := h.GetUserProfile(asUser, &authv1.GetUserProfileRequest{TenantId: tid, UserId: uid, ProfileId: pid})
	assert.NoError(t, err, "reading is not managing")
}
