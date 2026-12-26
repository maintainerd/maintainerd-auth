package user

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	authv1 "github.com/maintainerd/maintainerd-auth/api/gen/maintainerd/auth/v1"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
)

// profileCallerCtx is what the interceptor installs: a token bound to tenantID.
func profileCallerCtx(tenantID int64) context.Context {
	return middleware.WithAuthContextValue(context.Background(), &authctx.AuthContext{Tenant: &authctx.AuthTenant{TenantID: tenantID}})
}

func TestUserProfileGRPCHandler_RPCS(t *testing.T) {
	ctx := profileCallerCtx(1)
	tenantUUID := uuid.New()
	userUUID := uuid.New()
	profileUUID := uuid.New()
	now := time.Now()
	resolver := &testUserTenantResolver{}
	result := &ProfileServiceDataResult{
		ProfileUUID: profileUUID,
		FirstName:   "Jane",
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	t.Run("list success with pagination", func(t *testing.T) {
		svc := &mockProfileService{
			getAllFn: func(gotUserUUID uuid.UUID, firstName, lastName, email *string, page, limit int, sortBy, sortOrder string) (*ProfileServiceListResult, error) {
				if gotUserUUID != userUUID {
					t.Fatalf("expected user UUID %s, got %s", userUUID, gotUserUUID)
				}
				if page != 2 || limit != 5 || sortBy != "first_name" || sortOrder != "asc" {
					t.Fatalf("unexpected pagination: page=%d limit=%d sort_by=%q sort_order=%q", page, limit, sortBy, sortOrder)
				}
				return &ProfileServiceListResult{Data: []ProfileServiceDataResult{*result}, Total: 1, Page: page, Limit: limit, TotalPages: 1}, nil
			},
		}
		h := NewUserProfileGRPCHandler(resolver, svc, &mockUserService{})

		res, err := h.ListUserProfiles(ctx, &authv1.ListUserProfilesRequest{
			TenantId:   tenantUUID.String(),
			UserId:     userUUID.String(),
			Pagination: &authv1.Pagination{Page: 2, Limit: 5, SortBy: "first_name", SortOrder: "asc"},
		})

		if err != nil {
			t.Fatal(err)
		}
		if len(res.Profiles) != 1 || res.Profiles[0].ProfileId != profileUUID.String() {
			t.Fatalf("unexpected profiles response: %+v", res.Profiles)
		}
	})

	t.Run("get success", func(t *testing.T) {
		svc := &mockProfileService{
			getByUUIDFn: func(gotProfileUUID, gotUserUUID uuid.UUID) (*ProfileServiceDataResult, error) {
				if gotProfileUUID != profileUUID || gotUserUUID != userUUID {
					t.Fatalf("unexpected IDs: profile=%s user=%s", gotProfileUUID, gotUserUUID)
				}
				return result, nil
			},
		}
		h := NewUserProfileGRPCHandler(resolver, svc, &mockUserService{})

		res, err := h.GetUserProfile(ctx, profileIDRequest(tenantUUID, userUUID, profileUUID))

		if err != nil {
			t.Fatal(err)
		}
		if res.Profile.ProfileId != profileUUID.String() {
			t.Fatalf("expected profile UUID %s, got %s", profileUUID, res.Profile.ProfileId)
		}
	})

	t.Run("create success validates and maps body", func(t *testing.T) {
		metadata, _ := structpb.NewStruct(map[string]any{"team": "core"})
		svc := &mockProfileService{
			createOrUpdateSpecificFn: func(gotProfileUUID, gotUserUUID uuid.UUID, firstName string, middleName, lastName, displayName *string, birthdate *time.Time, gender *string, email, timezone, language *string, profileURL *string, gotMetadata map[string]any) (*ProfileServiceDataResult, error) {
				if gotProfileUUID == uuid.Nil {
					t.Fatal("expected generated profile UUID")
				}
				if gotUserUUID != userUUID || firstName != "Jane" {
					t.Fatalf("unexpected create args: user=%s first_name=%q", gotUserUUID, firstName)
				}
				if birthdate == nil || birthdate.Format("2006-01-02") != "1990-01-25" {
					t.Fatalf("expected parsed birthdate, got %v", birthdate)
				}
				if gotMetadata["team"] != "core" {
					t.Fatalf("expected metadata to map through, got %#v", gotMetadata)
				}
				return result, nil
			},
		}
		h := NewUserProfileGRPCHandler(resolver, svc, &mockUserService{})

		_, err := h.CreateUserProfile(ctx, &authv1.CreateUserProfileRequest{
			TenantId:   tenantUUID.String(),
			UserId:     userUUID.String(),
			FirstName:  "Jane",
			Birthdate:  "1990-01-25",
			Gender:     "female",
			Email:      "jane@example.com",
			Country:    "PH",
			ProfileUrl: "https://example.com/avatar.png",
			Metadata:   metadata,
		})

		if err != nil {
			t.Fatal(err)
		}
		if len(svc.ops) != 1 || svc.ops[0] != ProfileOpAdminCreate {
			t.Fatalf("expected the admin create audit op, got %v", svc.ops)
		}
	})

	t.Run("update success", func(t *testing.T) {
		svc := &mockProfileService{
			createOrUpdateSpecificFn: func(gotProfileUUID, gotUserUUID uuid.UUID, firstName string, middleName, lastName, displayName *string, birthdate *time.Time, gender *string, email, timezone, language *string, profileURL *string, metadata map[string]any) (*ProfileServiceDataResult, error) {
				if gotProfileUUID != profileUUID || gotUserUUID != userUUID || firstName != "Jane" {
					t.Fatalf("unexpected update args: profile=%s user=%s first_name=%q", gotProfileUUID, gotUserUUID, firstName)
				}
				return result, nil
			},
		}
		h := NewUserProfileGRPCHandler(resolver, svc, &mockUserService{})

		_, err := h.UpdateUserProfile(ctx, &authv1.UpdateUserProfileRequest{
			TenantId:  tenantUUID.String(),
			UserId:    userUUID.String(),
			ProfileId: profileUUID.String(),
			FirstName: "Jane",
		})

		if err != nil {
			t.Fatal(err)
		}
		if len(svc.ops) != 1 || svc.ops[0] != ProfileOpAdminUpdate {
			t.Fatalf("expected the admin update audit op, got %v", svc.ops)
		}
	})

	// It used to read the profile and answer success with nothing changed.
	t.Run("set default changes the default", func(t *testing.T) {
		called := false
		svc := &mockProfileService{
			setDefaultFn: func(gotProfileUUID, gotUserUUID uuid.UUID) (*ProfileServiceDataResult, error) {
				called = gotProfileUUID == profileUUID && gotUserUUID == userUUID
				return &ProfileServiceDataResult{ProfileUUID: profileUUID, IsDefault: true}, nil
			},
		}
		h := NewUserProfileGRPCHandler(resolver, svc, &mockUserService{})
		got, err := h.SetDefaultUserProfile(ctx, &authv1.SetDefaultUserProfileRequest{TenantId: tenantUUID.String(), UserId: userUUID.String(), ProfileId: profileUUID.String()})
		if err != nil {
			t.Fatal(err)
		}
		if !called || !got.GetProfile().GetIsDefault() {
			t.Fatalf("the default was not set: called=%v profile=%v", called, got.GetProfile())
		}
	})

	t.Run("only the default profile is reported as the default", func(t *testing.T) {
		if toUserProfileProto(&ProfileServiceDataResult{}).GetIsDefault() {
			t.Fatal("a non-default profile is marked default")
		}
	})

	t.Run("delete success", func(t *testing.T) {
		svc := &mockProfileService{
			deleteByUUIDFn: func(gotProfileUUID, gotUserUUID uuid.UUID) (*ProfileServiceDataResult, error) {
				if gotProfileUUID != profileUUID || gotUserUUID != userUUID {
					t.Fatalf("unexpected delete args: profile=%s user=%s", gotProfileUUID, gotUserUUID)
				}
				return result, nil
			},
		}
		h := NewUserProfileGRPCHandler(resolver, svc, &mockUserService{})

		_, err := h.DeleteUserProfile(ctx, &authv1.DeleteUserProfileRequest{TenantId: tenantUUID.String(), UserId: userUUID.String(), ProfileId: profileUUID.String()})

		if err != nil {
			t.Fatal(err)
		}
		if len(svc.ops) != 1 || svc.ops[0] != ProfileOpAdminDelete {
			t.Fatalf("expected the admin delete audit op, got %v", svc.ops)
		}
	})

	t.Run("invalid uuid returns invalid argument", func(t *testing.T) {
		h := NewUserProfileGRPCHandler(resolver, &mockProfileService{}, &mockUserService{})

		_, err := h.GetUserProfile(ctx, &authv1.GetUserProfileRequest{TenantId: tenantUUID.String(), UserId: "bad", ProfileId: profileUUID.String()})

		if code := status.Code(err); code != codes.InvalidArgument {
			t.Fatalf("expected InvalidArgument, got %v", code)
		}
	})

	t.Run("invalid profile body returns invalid argument", func(t *testing.T) {
		h := NewUserProfileGRPCHandler(resolver, &mockProfileService{}, &mockUserService{})

		_, err := h.CreateUserProfile(ctx, &authv1.CreateUserProfileRequest{TenantId: tenantUUID.String(), UserId: userUUID.String(), FirstName: "", Birthdate: "25-01-1990"})

		if code := status.Code(err); code != codes.InvalidArgument {
			t.Fatalf("expected InvalidArgument, got %v", code)
		}
	})

	t.Run("service error returns internal", func(t *testing.T) {
		svc := &mockProfileService{
			getAllFn: func(userUUID uuid.UUID, firstName, lastName, email *string, page, limit int, sortBy, sortOrder string) (*ProfileServiceListResult, error) {
				return nil, errors.New("db")
			},
		}
		h := NewUserProfileGRPCHandler(resolver, svc, &mockUserService{})

		_, err := h.ListUserProfiles(ctx, &authv1.ListUserProfilesRequest{TenantId: tenantUUID.String(), UserId: userUUID.String()})

		if code := status.Code(err); code != codes.Internal {
			t.Fatalf("expected Internal, got %v", code)
		}
	})
}

// IAM-001: the profile service looks the user up by UUID alone, so the handler
// must refuse a user outside the request's tenant before any profile call.
func TestUserProfileGRPCHandler_RefusesUserOutsideTenant(t *testing.T) {
	ctx := profileCallerCtx(7)
	tenantUUID := uuid.New()
	foreignUserUUID := uuid.New()
	profileUUID := uuid.New()
	resolver := &testUserTenantResolver{
		getByUUIDFn: func(_ context.Context, id uuid.UUID) (*TenantServiceDataResult, error) {
			return &TenantServiceDataResult{TenantID: 7, TenantUUID: id}, nil
		},
	}
	users := &mockUserService{
		getByUUIDFn: func(id uuid.UUID, tenantID int64) (*UserServiceDataResult, error) {
			if id != foreignUserUUID || tenantID != 7 {
				t.Fatalf("expected lookup of %s in tenant 7, got %s in %d", foreignUserUUID, id, tenantID)
			}
			return nil, apperror.NewNotFoundWithReason("user not found")
		},
	}
	profiles := &mockProfileService{
		getAllFn: func(uuid.UUID, *string, *string, *string, int, int, string, string) (*ProfileServiceListResult, error) {
			t.Fatal("profile service must not be reached for a user outside the tenant")
			return nil, nil
		},
		getByUUIDFn: func(uuid.UUID, uuid.UUID) (*ProfileServiceDataResult, error) {
			t.Fatal("profile service must not be reached for a user outside the tenant")
			return nil, nil
		},
		createOrUpdateSpecificFn: func(uuid.UUID, uuid.UUID, string, *string, *string, *string, *time.Time, *string, *string, *string, *string, *string, map[string]any) (*ProfileServiceDataResult, error) {
			t.Fatal("profile service must not be reached for a user outside the tenant")
			return nil, nil
		},
		deleteByUUIDFn: func(uuid.UUID, uuid.UUID) (*ProfileServiceDataResult, error) {
			t.Fatal("profile service must not be reached for a user outside the tenant")
			return nil, nil
		},
	}
	h := NewUserProfileGRPCHandler(resolver, profiles, users)
	tid, uid, pid := tenantUUID.String(), foreignUserUUID.String(), profileUUID.String()

	calls := map[string]func() error{
		"list": func() error {
			_, err := h.ListUserProfiles(ctx, &authv1.ListUserProfilesRequest{TenantId: tid, UserId: uid})
			return err
		},
		"get": func() error {
			_, err := h.GetUserProfile(ctx, &authv1.GetUserProfileRequest{TenantId: tid, UserId: uid, ProfileId: pid})
			return err
		},
		"create": func() error {
			_, err := h.CreateUserProfile(ctx, &authv1.CreateUserProfileRequest{TenantId: tid, UserId: uid, FirstName: "Eve"})
			return err
		},
		"update": func() error {
			_, err := h.UpdateUserProfile(ctx, &authv1.UpdateUserProfileRequest{TenantId: tid, UserId: uid, ProfileId: pid, FirstName: "Eve"})
			return err
		},
		"set default": func() error {
			_, err := h.SetDefaultUserProfile(ctx, &authv1.SetDefaultUserProfileRequest{TenantId: tid, UserId: uid, ProfileId: pid})
			return err
		},
		"delete": func() error {
			_, err := h.DeleteUserProfile(ctx, &authv1.DeleteUserProfileRequest{TenantId: tid, UserId: uid, ProfileId: pid})
			return err
		},
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			if code := status.Code(call()); code != codes.NotFound {
				t.Fatalf("expected NotFound, got %v", code)
			}
		})
	}
}

func profileIDRequest(tenantUUID, userUUID, profileUUID uuid.UUID) *authv1.GetUserProfileRequest {
	return &authv1.GetUserProfileRequest{
		TenantId:  tenantUUID.String(),
		UserId:    userUUID.String(),
		ProfileId: profileUUID.String(),
	}
}
