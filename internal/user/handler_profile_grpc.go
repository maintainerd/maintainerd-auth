package user

import (
	"context"
	"time"

	"github.com/google/uuid"
	authv1 "github.com/maintainerd/maintainerd-auth/api/gen/maintainerd/auth/v1"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/grpcutil"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type UserProfileGRPCHandler struct {
	authv1.UnimplementedUserProfileServiceServer
	tenantResolver TenantResolver
	profileService ProfileService
	userService    UserService
}

func NewUserProfileGRPCHandler(tenantResolver TenantResolver, profileService ProfileService, userService UserService) *UserProfileGRPCHandler {
	return &UserProfileGRPCHandler{tenantResolver: tenantResolver, profileService: profileService, userService: userService}
}

func (h *UserProfileGRPCHandler) ListUserProfiles(ctx context.Context, req *authv1.ListUserProfilesRequest) (*authv1.ListUserProfilesResponse, error) {
	userUUID, err := h.tenantUserUUID(ctx, false, req.GetTenantId(), req.GetUserId())
	if err != nil {
		return nil, err
	}
	dto := grpcutil.Pagination(req.GetPagination())
	filter := ProfileFilterDTO{
		FirstName:            grpcutil.OptionalString(req.GetFirstName()),
		LastName:             grpcutil.OptionalString(req.GetLastName()),
		Email:                grpcutil.OptionalString(req.GetEmail()),
		PaginationRequestDTO: dto,
	}
	if err := filter.Validate(); err != nil {
		return nil, apperror.ToGRPCError(apperror.NewValidation(err.Error()))
	}
	result, err := h.profileService.GetAll(ctx, userUUID, filter.FirstName, filter.LastName, filter.Email, filter.Page, filter.Limit, filter.SortBy, filter.SortOrder)
	if err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	rows := make([]*authv1.UserProfile, len(result.Data))
	for i := range result.Data {
		rows[i] = toUserProfileProto(&result.Data[i])
	}
	return &authv1.ListUserProfilesResponse{Profiles: rows, Page: grpcutil.PageProto(result.Total, result.Page, result.Limit, result.TotalPages)}, nil
}

func (h *UserProfileGRPCHandler) GetUserProfile(ctx context.Context, req *authv1.GetUserProfileRequest) (*authv1.GetUserProfileResponse, error) {
	userUUID, profileUUID, err := h.profileRequestIDs(ctx, false, req.GetTenantId(), req.GetUserId(), req.GetProfileId())
	if err != nil {
		return nil, err
	}
	result, err := h.profileService.GetByUUID(ctx, profileUUID, userUUID)
	if err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	return &authv1.GetUserProfileResponse{Profile: toUserProfileProto(result)}, nil
}

// CreateUserProfile is replay-guarded, and here the guard is load-bearing rather
// than cosmetic: the profile UUID is minted fresh per call (uuid.New below) and
// the only uniqueness on profiles is "one DEFAULT per user", so nothing at the
// database level stops a retry from creating a second, non-default profile for
// the same person. The ledger is what makes this RPC safe to retry at all.
func (h *UserProfileGRPCHandler) CreateUserProfile(ctx context.Context, req *authv1.CreateUserProfileRequest) (*authv1.CreateUserProfileResponse, error) {
	userUUID, err := h.tenantUserUUID(ctx, true, req.GetTenantId(), req.GetUserId())
	if err != nil {
		return nil, err
	}
	dto := profileRequestDTOFromCreate(req)
	birthdate, err := validatedProfileBirthdate(dto)
	if err != nil {
		return nil, err
	}
	result, err := h.profileService.CreateOrUpdateSpecificProfile(ctx, ProfileOpAdminCreate, uuid.New(), userUUID, dto.FirstName, dto.MiddleName, dto.LastName, dto.DisplayName, birthdate, dto.Gender, dto.Email, dto.Timezone, dto.Language, dto.ProfileURL, dto.Metadata)
	if err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	return &authv1.CreateUserProfileResponse{Profile: toUserProfileProto(result)}, nil
}

func (h *UserProfileGRPCHandler) UpdateUserProfile(ctx context.Context, req *authv1.UpdateUserProfileRequest) (*authv1.UpdateUserProfileResponse, error) {
	userUUID, profileUUID, err := h.profileRequestIDs(ctx, true, req.GetTenantId(), req.GetUserId(), req.GetProfileId())
	if err != nil {
		return nil, err
	}
	dto := profileRequestDTOFromUpdate(req)
	birthdate, err := validatedProfileBirthdate(dto)
	if err != nil {
		return nil, err
	}
	result, err := h.profileService.CreateOrUpdateSpecificProfile(ctx, ProfileOpAdminUpdate, profileUUID, userUUID, dto.FirstName, dto.MiddleName, dto.LastName, dto.DisplayName, birthdate, dto.Gender, dto.Email, dto.Timezone, dto.Language, dto.ProfileURL, dto.Metadata)
	if err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	return &authv1.UpdateUserProfileResponse{Profile: toUserProfileProto(result)}, nil
}

func (h *UserProfileGRPCHandler) SetDefaultUserProfile(ctx context.Context, req *authv1.SetDefaultUserProfileRequest) (*authv1.SetDefaultUserProfileResponse, error) {
	userUUID, profileUUID, err := h.profileRequestIDs(ctx, true, req.GetTenantId(), req.GetUserId(), req.GetProfileId())
	if err != nil {
		return nil, err
	}
	result, err := h.profileService.SetDefault(ctx, ProfileOpAdminSetDefault, profileUUID, userUUID)
	if err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	return &authv1.SetDefaultUserProfileResponse{Profile: toUserProfileProto(result)}, nil
}

func (h *UserProfileGRPCHandler) DeleteUserProfile(ctx context.Context, req *authv1.DeleteUserProfileRequest) (*authv1.DeleteUserProfileResponse, error) {
	userUUID, profileUUID, err := h.profileRequestIDs(ctx, true, req.GetTenantId(), req.GetUserId(), req.GetProfileId())
	if err != nil {
		return nil, err
	}
	result, err := h.profileService.DeleteByUUID(ctx, ProfileOpAdminDelete, profileUUID, userUUID)
	if err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	return &authv1.DeleteUserProfileResponse{Profile: toUserProfileProto(result)}, nil
}

func (h *UserProfileGRPCHandler) profileRequestIDs(ctx context.Context, change bool, tenantUUID string, userUUID string, profileUUID string) (uuid.UUID, uuid.UUID, error) {
	parsedUserUUID, err := h.tenantUserUUID(ctx, change, tenantUUID, userUUID)
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	parsedProfileUUID, err := grpcutil.ParseUUID(profileUUID, "Profile UUID")
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	return parsedUserUUID, parsedProfileUUID, nil
}

// tenantUserUUID resolves the request's tenant, parses the user and refuses a
// user outside that tenant. The profile service looks the user up by UUID alone
// (it was written for self-service, where the user is implicit), so without this
// every profile on the instance was reachable through any tenant. Mirrors
// readTarget and changeTarget on the REST side.
func (h *UserProfileGRPCHandler) tenantUserUUID(ctx context.Context, change bool, tenantUUID string, userUUID string) (uuid.UUID, error) {
	tenant, err := grpcutil.ResolveTenant(ctx, tenantUUID, h.tenantResolver.GetByUUID, tenantIDOf)
	if err != nil {
		return uuid.Nil, err
	}
	parsed, err := grpcutil.ParseUUID(userUUID, "User UUID")
	if err != nil {
		return uuid.Nil, err
	}
	if _, err := h.userService.GetByUUID(ctx, parsed, tenant.TenantID); err != nil {
		return uuid.Nil, apperror.ToGRPCError(err)
	}
	// A service acting alone is held to its own policy; a user, to IDP-005.
	if auth := middleware.AuthFromContext(ctx); change && auth != nil && auth.User != nil {
		if err := h.userService.AssertCanManage(ctx, parsed, tenant.TenantID, auth.User.UserUUID); err != nil {
			return uuid.Nil, apperror.ToGRPCError(err)
		}
	}
	return parsed, nil
}

func profileRequestDTOFromCreate(req *authv1.CreateUserProfileRequest) ProfileRequestDTO {
	return ProfileRequestDTO{
		FirstName:   req.GetFirstName(),
		MiddleName:  grpcutil.OptionalString(req.GetMiddleName()),
		LastName:    grpcutil.OptionalString(req.GetLastName()),
		DisplayName: grpcutil.OptionalString(req.GetDisplayName()),
		Birthdate:   grpcutil.OptionalString(req.GetBirthdate()),
		Gender:      grpcutil.OptionalString(req.GetGender()),
		Email:       grpcutil.OptionalString(req.GetEmail()),
		Timezone:    grpcutil.OptionalString(req.GetTimezone()),
		Language:    grpcutil.OptionalString(req.GetLanguage()),
		ProfileURL:  grpcutil.OptionalString(req.GetProfileUrl()),
		Metadata:    profileStructToMap(req.GetMetadata()),
	}
}

func profileRequestDTOFromUpdate(req *authv1.UpdateUserProfileRequest) ProfileRequestDTO {
	return ProfileRequestDTO{
		FirstName:   req.GetFirstName(),
		MiddleName:  grpcutil.OptionalString(req.GetMiddleName()),
		LastName:    grpcutil.OptionalString(req.GetLastName()),
		DisplayName: grpcutil.OptionalString(req.GetDisplayName()),
		Birthdate:   grpcutil.OptionalString(req.GetBirthdate()),
		Gender:      grpcutil.OptionalString(req.GetGender()),
		Email:       grpcutil.OptionalString(req.GetEmail()),
		Timezone:    grpcutil.OptionalString(req.GetTimezone()),
		Language:    grpcutil.OptionalString(req.GetLanguage()),
		ProfileURL:  grpcutil.OptionalString(req.GetProfileUrl()),
		Metadata:    profileStructToMap(req.GetMetadata()),
	}
}

func validatedProfileBirthdate(dto ProfileRequestDTO) (*time.Time, error) {
	if err := dto.Validate(); err != nil {
		return nil, apperror.ToGRPCError(apperror.NewValidation(err.Error()))
	}
	if dto.Birthdate == nil || *dto.Birthdate == "" {
		return nil, nil
	}
	parsed, _ := time.Parse("2006-01-02", *dto.Birthdate)
	return &parsed, nil
}

func profileStructToMap(s *structpb.Struct) map[string]any {
	if s == nil {
		return nil
	}
	return s.AsMap()
}

func profileMapToStruct(m map[string]any) *structpb.Struct {
	if m == nil {
		return nil
	}
	result, _ := structpb.NewStruct(m)
	return result
}

func toUserProfileProto(result *ProfileServiceDataResult) *authv1.UserProfile {
	if result == nil {
		return nil
	}
	profile := &authv1.UserProfile{
		ProfileId:   result.ProfileUUID.String(),
		FirstName:   result.FirstName,
		MiddleName:  ptr.Deref(result.MiddleName),
		LastName:    ptr.Deref(result.LastName),
		DisplayName: ptr.Deref(result.DisplayName),
		Gender:      ptr.Deref(result.Gender),
		Email:       ptr.Deref(result.Email),
		Timezone:    ptr.Deref(result.Timezone),
		Language:    ptr.Deref(result.Language),
		ProfileUrl:  ptr.Deref(result.ProfileURL),
		IsDefault:   result.IsDefault,
		Metadata:    profileMapToStruct(result.Metadata),
		CreatedAt:   timestamppb.New(result.CreatedAt),
		UpdatedAt:   timestamppb.New(result.UpdatedAt),
	}
	if result.Birthdate != nil {
		profile.Birthdate = result.Birthdate.Format("2006-01-02")
	}
	return profile
}
