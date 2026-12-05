package user

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/maintainerd/maintainerd-auth/internal/platform/jsonutil"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/pagination"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
)

type ProfileHandler struct {
	profileService ProfileService
	userRepo       UserRepository
}

func NewProfileHandler(profileService ProfileService) *ProfileHandler {
	return &ProfileHandler{profileService: profileService}
}

// SetUserRepo injects the user repository used to enforce tenant isolation on the
// admin profile endpoints (called by the wiring layer).
func (h *ProfileHandler) SetUserRepo(r UserRepository) { h.userRepo = r }

// assertAdminTenantAccess verifies the target user exists and belongs to the
// caller's tenant before an admin profile operation. It fails closed: a missing
// tenant context or unconfigured userRepo is treated as no access. On failure it
// writes the response and returns false. This prevents cross-tenant IDOR — an
// admin in tenant A must not read/modify/delete a user's profile in tenant B.
func (h *ProfileHandler) assertAdminTenantAccess(w http.ResponseWriter, r *http.Request, userUUID string) bool {
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil || h.userRepo == nil {
		resp.TenantNotInContext(w)
		return false
	}
	if _, ok := findTenantUser(r.Context(), h.userRepo, userUUID, tenant.TenantID); !ok {
		resp.Error(w, http.StatusNotFound, "User not found")
		return false
	}
	return true
}

func (h *ProfileHandler) CreateOrUpdate(w http.ResponseWriter, r *http.Request) {
	var req ProfileRequestDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}

	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	// Parse birthdate string to *time.Time (format already validated by DTO)
	var birthdate *time.Time
	if req.Birthdate != nil && *req.Birthdate != "" {
		parsed, _ := time.Parse("2006-01-02", *req.Birthdate)
		birthdate = &parsed
	}

	user := middleware.AuthFromRequest(r).User
	profile, err := h.profileService.CreateOrUpdateProfile(
		r.Context(),
		user.UserUUID,
		req.FirstName,
		req.MiddleName, req.LastName, req.DisplayName,
		birthdate,
		req.Gender,
		req.Email,
		req.Timezone, req.Language,
		req.ProfileURL,
		req.Metadata,
	)
	if err != nil {
		resp.HandleServiceError(w, r, "Save profile failed", err)
		return
	}

	resp.Success(w, toProfileResponseDTO(*profile), "Profile saved successfully")
}

func (h *ProfileHandler) CreateProfile(w http.ResponseWriter, r *http.Request) {
	var req ProfileRequestDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}

	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	// Parse birthdate string to *time.Time (format already validated by DTO)
	var birthdate *time.Time
	if req.Birthdate != nil && *req.Birthdate != "" {
		parsed, _ := time.Parse("2006-01-02", *req.Birthdate)
		birthdate = &parsed
	}

	user := middleware.AuthFromRequest(r).User

	// Generate new UUID for the profile
	profileUUID := uuid.New()

	profile, err := h.profileService.CreateOrUpdateSpecificProfile(
		r.Context(),
		ProfileOpCreate,
		profileUUID,
		user.UserUUID,
		req.FirstName,
		req.MiddleName, req.LastName, req.DisplayName,
		birthdate,
		req.Gender,
		req.Email,
		req.Timezone, req.Language,
		req.ProfileURL,
		req.Metadata,
	)
	if err != nil {
		resp.HandleServiceError(w, r, "Create profile failed", err)
		return
	}

	resp.Created(w, toProfileResponseDTO(*profile), "Profile created successfully")
}

func (h *ProfileHandler) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	// Get profile UUID from URL parameter
	profileUUIDStr := chi.URLParam(r, "profile_uuid")
	profileUUID, err := uuid.Parse(profileUUIDStr)
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid profile UUID")
		return
	}

	var req ProfileRequestDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}

	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	// Parse birthdate string to *time.Time (format already validated by DTO)
	var birthdate *time.Time
	if req.Birthdate != nil && *req.Birthdate != "" {
		parsed, _ := time.Parse("2006-01-02", *req.Birthdate)
		birthdate = &parsed
	}

	user := middleware.AuthFromRequest(r).User
	profile, err := h.profileService.CreateOrUpdateSpecificProfile(
		r.Context(),
		ProfileOpUpdate,
		profileUUID,
		user.UserUUID,
		req.FirstName,
		req.MiddleName, req.LastName, req.DisplayName,
		birthdate,
		req.Gender,
		req.Email,
		req.Timezone, req.Language,
		req.ProfileURL,
		req.Metadata,
	)
	if err != nil {
		resp.HandleServiceError(w, r, "Update profile failed", err)
		return
	}

	resp.Success(w, toProfileResponseDTO(*profile), "Profile updated successfully")
}

func (h *ProfileHandler) Get(w http.ResponseWriter, r *http.Request) {
	user := middleware.AuthFromRequest(r).User
	profile, err := h.profileService.GetByUserUUID(r.Context(), user.UserUUID)
	if err != nil || profile == nil {
		resp.Error(w, http.StatusNotFound, "Profile not found")
		return
	}

	resp.Success(w, toProfileResponseDTO(*profile), "Profile retrieved successfully")
}

func (h *ProfileHandler) GetAll(w http.ResponseWriter, r *http.Request) {
	user := middleware.AuthFromRequest(r).User
	q := r.URL.Query()

	// Build filter DTO
	reqParams := ProfileFilterDTO{
		FirstName:            ptr.PtrOrNil(q.Get("first_name")),
		LastName:             ptr.PtrOrNil(q.Get("last_name")),
		Email:                ptr.PtrOrNil(q.Get("email")),
		PaginationRequestDTO: pagination.ParseQuery(r),
	}

	if err := reqParams.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	// Get all profiles
	result, err := h.profileService.GetAll(
		r.Context(),
		user.UserUUID,
		reqParams.FirstName,
		reqParams.LastName,
		reqParams.Email,
		reqParams.Page,
		reqParams.Limit,
		reqParams.SortBy,
		reqParams.SortOrder,
	)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to fetch profiles", err)
		return
	}

	rows := make([]ProfileResponseDTO, len(result.Data))
	for i, r := range result.Data {
		rows[i] = toProfileResponseDTO(r)
	}

	resp.Success(w, rows, "Profiles fetched successfully")
}

func (h *ProfileHandler) SetDefaultProfile(w http.ResponseWriter, r *http.Request) {
	profileUUIDStr := chi.URLParam(r, "profile_uuid")
	profileUUID, err := uuid.Parse(profileUUIDStr)
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid profile UUID")
		return
	}

	user := middleware.AuthFromRequest(r).User
	profile, err := h.profileService.SetDefault(r.Context(), profileUUID, user.UserUUID)
	if err != nil {
		resp.HandleServiceError(w, r, "Set default profile failed", err)
		return
	}

	resp.Success(w, toProfileResponseDTO(*profile), "Default profile updated")
}

func (h *ProfileHandler) Delete(w http.ResponseWriter, r *http.Request) {
	user := middleware.AuthFromRequest(r).User

	// First get the profile to get its UUID
	profile, err := h.profileService.GetByUserUUID(r.Context(), user.UserUUID)
	if err != nil || profile == nil {
		resp.Error(w, http.StatusNotFound, "Profile not found")
		return
	}

	// Delete by profile UUID
	deletedProfile, err := h.profileService.DeleteByUUID(r.Context(), ProfileOpDelete, profile.ProfileUUID, user.UserUUID)
	if err != nil {
		resp.HandleServiceError(w, r, "Delete profile failed", err)
		return
	}

	resp.Success(w, toProfileResponseDTO(*deletedProfile), "Profile deleted successfully")
}

func (h *ProfileHandler) GetByUUID(w http.ResponseWriter, r *http.Request) {
	user := middleware.AuthFromRequest(r).User

	// Get profile UUID from URL parameter
	profileUUIDStr := chi.URLParam(r, "profile_uuid")
	profileUUID, err := uuid.Parse(profileUUIDStr)
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid profile UUID")
		return
	}

	// Get profile by UUID with ownership verification
	profile, err := h.profileService.GetByUUID(r.Context(), profileUUID, user.UserUUID)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to fetch profile", err)
		return
	}

	resp.Success(w, toProfileResponseDTO(*profile), "Profile retrieved successfully")
}

func (h *ProfileHandler) DeleteByUUID(w http.ResponseWriter, r *http.Request) {
	user := middleware.AuthFromRequest(r).User

	// Get profile UUID from URL parameter
	profileUUIDStr := chi.URLParam(r, "profile_uuid")
	profileUUID, err := uuid.Parse(profileUUIDStr)
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid profile UUID")
		return
	}

	// Delete by profile UUID with ownership verification
	deletedProfile, err := h.profileService.DeleteByUUID(r.Context(), ProfileOpDelete, profileUUID, user.UserUUID)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to delete profile", err)
		return
	}

	resp.Success(w, toProfileResponseDTO(*deletedProfile), "Profile deleted successfully")
}

// Admin handlers - for managing other users' profiles
func (h *ProfileHandler) AdminGetAllProfiles(w http.ResponseWriter, r *http.Request) {
	// Get user UUID from URL parameter
	userUUIDStr := chi.URLParam(r, "user_uuid")
	userUUID, err := uuid.Parse(userUUIDStr)
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid user UUID")
		return
	}

	q := r.URL.Query()

	// Build filter DTO
	reqParams := ProfileFilterDTO{
		FirstName:            ptr.PtrOrNil(q.Get("first_name")),
		LastName:             ptr.PtrOrNil(q.Get("last_name")),
		Email:                ptr.PtrOrNil(q.Get("email")),
		PaginationRequestDTO: pagination.ParseQuery(r),
	}

	if err := reqParams.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	if !h.assertAdminTenantAccess(w, r, userUUIDStr) {
		return
	}

	// Get all profiles for specified user
	result, err := h.profileService.GetAll(
		r.Context(),
		userUUID,
		reqParams.FirstName,
		reqParams.LastName,
		reqParams.Email,
		reqParams.Page,
		reqParams.Limit,
		reqParams.SortBy,
		reqParams.SortOrder,
	)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to fetch profiles", err)
		return
	}

	// Map service result to dto
	rows := make([]ProfileResponseDTO, len(result.Data))
	for i, r := range result.Data {
		rows[i] = toProfileResponseDTO(r)
	}

	// Build response data
	response := PaginatedResponseDTO[ProfileResponseDTO]{
		Rows:       rows,
		Total:      result.Total,
		Page:       result.Page,
		Limit:      result.Limit,
		TotalPages: result.TotalPages,
	}

	resp.Success(w, response, "Profiles fetched successfully")
}

func (h *ProfileHandler) AdminGetProfile(w http.ResponseWriter, r *http.Request) {
	// Get user UUID from URL parameter
	userUUIDStr := chi.URLParam(r, "user_uuid")
	userUUID, err := uuid.Parse(userUUIDStr)
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid user UUID")
		return
	}

	// Get profile UUID from URL parameter
	profileUUIDStr := chi.URLParam(r, "profile_uuid")
	profileUUID, err := uuid.Parse(profileUUIDStr)
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid profile UUID")
		return
	}

	if !h.assertAdminTenantAccess(w, r, userUUIDStr) {
		return
	}

	// Get profile by UUID (tenant access verified above)
	profile, err := h.profileService.GetByUUID(r.Context(), profileUUID, userUUID)
	if err != nil {
		resp.HandleServiceError(w, r, "Profile not found", err)
		return
	}

	resp.Success(w, toProfileResponseDTO(*profile), "Profile retrieved successfully")
}

func (h *ProfileHandler) AdminCreateProfile(w http.ResponseWriter, r *http.Request) {
	// Get user UUID from URL parameter
	userUUIDStr := chi.URLParam(r, "user_uuid")
	userUUID, err := uuid.Parse(userUUIDStr)
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid user UUID")
		return
	}

	var req ProfileRequestDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}

	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	// Parse birthdate string to *time.Time (format already validated by DTO)
	var birthdate *time.Time
	if req.Birthdate != nil && *req.Birthdate != "" {
		parsed, _ := time.Parse("2006-01-02", *req.Birthdate)
		birthdate = &parsed
	}

	if !h.assertAdminTenantAccess(w, r, userUUIDStr) {
		return
	}

	// Generate new UUID for the profile
	profileUUID := uuid.New()

	profile, err := h.profileService.CreateOrUpdateSpecificProfile(
		r.Context(),
		ProfileOpAdminCreate,
		profileUUID,
		userUUID,
		req.FirstName,
		req.MiddleName, req.LastName, req.DisplayName,
		birthdate,
		req.Gender,
		req.Email,
		req.Timezone, req.Language,
		req.ProfileURL,
		req.Metadata,
	)
	if err != nil {
		resp.HandleServiceError(w, r, "Create profile failed", err)
		return
	}

	resp.Created(w, toProfileResponseDTO(*profile), "Profile created successfully")
}

func (h *ProfileHandler) AdminUpdateProfile(w http.ResponseWriter, r *http.Request) {
	// Get user UUID from URL parameter
	userUUIDStr := chi.URLParam(r, "user_uuid")
	userUUID, err := uuid.Parse(userUUIDStr)
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid user UUID")
		return
	}

	// Get profile UUID from URL parameter
	profileUUIDStr := chi.URLParam(r, "profile_uuid")
	profileUUID, err := uuid.Parse(profileUUIDStr)
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid profile UUID")
		return
	}

	var req ProfileRequestDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}

	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	// Parse birthdate string to *time.Time (format already validated by DTO)
	var birthdate *time.Time
	if req.Birthdate != nil && *req.Birthdate != "" {
		parsed, _ := time.Parse("2006-01-02", *req.Birthdate)
		birthdate = &parsed
	}

	if !h.assertAdminTenantAccess(w, r, userUUIDStr) {
		return
	}

	profile, err := h.profileService.CreateOrUpdateSpecificProfile(
		r.Context(),
		ProfileOpAdminUpdate,
		profileUUID,
		userUUID,
		req.FirstName,
		req.MiddleName, req.LastName, req.DisplayName,
		birthdate,
		req.Gender,
		req.Email,
		req.Timezone, req.Language,
		req.ProfileURL,
		req.Metadata,
	)
	if err != nil {
		resp.HandleServiceError(w, r, "Update profile failed", err)
		return
	}

	resp.Success(w, toProfileResponseDTO(*profile), "Profile updated successfully")
}

func (h *ProfileHandler) AdminDeleteProfile(w http.ResponseWriter, r *http.Request) {
	// Get user UUID from URL parameter
	userUUIDStr := chi.URLParam(r, "user_uuid")
	userUUID, err := uuid.Parse(userUUIDStr)
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid user UUID")
		return
	}

	// Get profile UUID from URL parameter
	profileUUIDStr := chi.URLParam(r, "profile_uuid")
	profileUUID, err := uuid.Parse(profileUUIDStr)
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid profile UUID")
		return
	}

	if !h.assertAdminTenantAccess(w, r, userUUIDStr) {
		return
	}

	// Delete by profile UUID (tenant access verified above)
	deletedProfile, err := h.profileService.DeleteByUUID(r.Context(), ProfileOpAdminDelete, profileUUID, userUUID)
	if err != nil {
		resp.HandleServiceError(w, r, "Delete profile failed", err)
		return
	}

	resp.Success(w, toProfileResponseDTO(*deletedProfile), "Profile deleted successfully")
}

// BirthdateString renders a stored birthdate in the "YYYY-MM-DD" shape the
// request DTO accepts, so a client can round-trip a GET straight into a PUT.
// Exported because internal/setup serialises the same shared DTO.
func BirthdateString(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.Format("2006-01-02")
	return &s
}

// Convert service result to DTO
func toProfileResponseDTO(p ProfileServiceDataResult) ProfileResponseDTO {
	return ProfileResponseDTO{
		ProfileUUID: p.ProfileUUID.String(),
		FirstName:   p.FirstName,
		MiddleName:  p.MiddleName,
		LastName:    p.LastName,
		DisplayName: p.DisplayName,
		Birthdate:   BirthdateString(p.Birthdate),
		Gender:      p.Gender,
		Email:       p.Email,
		Timezone:    p.Timezone,
		Language:    p.Language,
		ProfileURL:  p.ProfileURL,
		Metadata:    p.Metadata,
		IsDefault:   p.IsDefault,
		CreatedAt:   p.CreatedAt,
		UpdatedAt:   p.UpdatedAt,
	}
}

func NewProfileResponseDTO(p *Profile) *ProfileResponseDTO {
	return &ProfileResponseDTO{
		ProfileUUID: p.ProfileUUID.String(),
		FirstName:   p.FirstName,
		MiddleName:  p.MiddleName,
		LastName:    p.LastName,
		DisplayName: p.DisplayName,
		Birthdate:   BirthdateString(p.Birthdate),
		Gender:      p.Gender,
		Email:       p.Email,
		Timezone:    p.Timezone,
		Language:    p.Language,
		ProfileURL:  p.ProfileURL,
		Metadata:    jsonutil.JSONToMap(p.Metadata),
		CreatedAt:   p.CreatedAt,
		UpdatedAt:   p.UpdatedAt,
	}
}
