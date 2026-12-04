package user

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/pagination"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
)

// UserHandler handles user management operations.
//
// This handler manages tenant-scoped user accounts. In the multi-tenant architecture,
// users are associated with tenants through the user_identities table. All operations
// are tenant-isolated - middleware validates tenant access and stores it in the request
// context. The handler supports CRUD operations, role management, identity management,
// and account verification workflows.
// UserLockoutClearer clears a user's failed-login lockout state. Implemented by
// the authn user-lockout repository (structurally satisfied) and injected by the
// wiring layer, so the user package doesn't depend on authn.
type UserLockoutClearer interface {
	ClearLockout(ctx context.Context, tenantID int64, identifier string) error
}

type UserHandler struct {
	userService      UserService
	identityUnlinker IdentityUnlinker
	lockoutClearer   UserLockoutClearer
	auditLogger      auditlog.ManagementAuditLogger
}

// NewUserHandler creates a new user handler instance.
//
// identityUnlinker is optional and injected by the wiring layer (the idp
// federation service). It is variadic so existing single-argument callers and
// tests that do not exercise identity unlinking keep compiling; the admin
// unlink endpoint guards against a nil unlinker.
func NewUserHandler(userService UserService, identityUnlinker ...IdentityUnlinker) *UserHandler {
	var unlinker IdentityUnlinker
	if len(identityUnlinker) > 0 {
		unlinker = identityUnlinker[0]
	}
	return &UserHandler{
		userService:      userService,
		identityUnlinker: unlinker,
	}
}

// SetAuditLogger injects the audit logger (called by the wiring layer).
func (h *UserHandler) SetAuditLogger(l auditlog.ManagementAuditLogger) { h.auditLogger = l }

// SetLockoutClearer injects the failed-login lockout clearer (wiring layer).
func (h *UserHandler) SetLockoutClearer(c UserLockoutClearer) { h.lockoutClearer = c }

func (h *UserHandler) logAudit(r *http.Request, tenantID int64, actorUserID *int64, action, resourceType, resourceID string, resourceUUID *uuid.UUID, changes, outcome string) {
	auditlog.Record(r, h.auditLogger, tenantID, actorUserID, action, resourceType, resourceID, resourceUUID, changes, outcome)
}

// GetUsers retrieves all users for the tenant with pagination and filters.
//
// GET /users
//
// Returns a paginated list of users belonging to the authenticated tenant.
// Supports filtering by username, email, phone, status, and role UUID.
func (h *UserHandler) GetUsers(w http.ResponseWriter, r *http.Request) {
	// Get tenant from context (middleware already validated access)
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	// Parse query parameters
	q := r.URL.Query()

	// Parse pagination parameters

	// Parse status filter
	var status []string
	if v := q.Get("status"); v != "" {
		status = strings.Split(v, ",")
	}

	// Parse role UUID filter
	var roleUUID *string
	if v := q.Get("role_id"); v != "" {
		roleUUID = &v
	}

	// Parse client UUID filter
	var clientUUID *string
	if v := q.Get("client_id"); v != "" {
		clientUUID = &v
	}

	// Build filter DTO for validation
	reqParams := UserFilterDTO{
		Search:               ptr.PtrOrNil(q.Get("search")),
		Username:             ptr.PtrOrNil(q.Get("username")),
		Email:                ptr.PtrOrNil(q.Get("email")),
		Phone:                ptr.PtrOrNil(q.Get("phone")),
		Fullname:             ptr.PtrOrNil(q.Get("fullname")),
		Status:               status,
		RoleUUID:             roleUUID,
		ClientUUID:           clientUUID,
		Deleted:              q.Get("deleted") == "true",
		PaginationRequestDTO: pagination.ParseQuery(r),
	}

	// Validate filter parameters
	if err := reqParams.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	// Build service filter with tenant context
	filter := UserServiceGetFilter{
		Search:     reqParams.Search,
		Username:   reqParams.Username,
		Email:      reqParams.Email,
		Phone:      reqParams.Phone,
		Fullname:   reqParams.Fullname,
		Status:     reqParams.Status,
		TenantID:   tenant.TenantID,
		RoleUUID:   reqParams.RoleUUID,
		ClientUUID: reqParams.ClientUUID,
		Deleted:    reqParams.Deleted,
		Page:       reqParams.Page,
		Limit:      reqParams.Limit,
		SortBy:     reqParams.SortBy,
		SortOrder:  reqParams.SortOrder,
	}

	// Fetch users from service layer
	result, err := h.userService.Get(r.Context(), filter)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to fetch users", err)
		return
	}

	// Map service results to DTOs
	rows := make([]UserResponseDTO, len(result.Data))
	for i, r := range result.Data {
		rows[i] = toUserResponseDTO(r)
	}

	// Build paginated response
	response := PaginatedResponseDTO[UserResponseDTO]{
		Rows:       rows,
		Total:      result.Total,
		Page:       result.Page,
		Limit:      result.Limit,
		TotalPages: result.TotalPages,
	}

	resp.Success(w, response, "Users fetched successfully")
}

// ListMembershipCandidates lists the SYSTEM-tenant users that may be added as
// members of a tenant.
//
// GET /users/membership-candidates
//
// tenant.CreateByUserUUID accepts only system-tenant users, and nothing exposed
// that set — so the console's Add Member picker listed the caller's own tenant
// users, every one of which was rejected with a 403. This is the missing half.
//
// The system tenant is resolved server-side, never taken from the request, and
// the service refuses any caller outside the system tenant (TEN-002), so a
// customer tenant's admin cannot use it to enumerate the platform operators.
func (h *UserHandler) ListMembershipCandidates(w http.ResponseWriter, r *http.Request) {
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	page := pagination.ParseQuery(r)
	candidates, total, err := h.userService.ListMembershipCandidates(
		r.Context(),
		ptr.PtrOrNil(r.URL.Query().Get("search")),
		page.Page,
		page.Limit,
	)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to list membership candidates", err)
		return
	}

	totalPages := 0
	if page.Limit > 0 {
		totalPages = int((total + int64(page.Limit) - 1) / int64(page.Limit))
	}
	resp.Success(w, PaginatedResponseDTO[MembershipCandidateDTO]{
		Rows:       candidates,
		Total:      total,
		Page:       page.Page,
		Limit:      page.Limit,
		TotalPages: totalPages,
	}, "Membership candidates fetched successfully")
}

// GetUser retrieves a specific user by UUID.
//
// GET /users/{user_uuid}
//
// Returns detailed information about a single user. The service layer
// validates that the user belongs to the tenant.
func (h *UserHandler) GetUser(w http.ResponseWriter, r *http.Request) {
	// Get tenant from context (middleware already validated access)
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	// Parse and validate user UUID from URL parameter
	userUUIDStr := chi.URLParam(r, "user_uuid")
	userUUID, err := uuid.Parse(userUUIDStr)
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid user UUID")
		return
	}

	// Fetch user (service validates tenant ownership)
	user, err := h.userService.GetByUUID(r.Context(), userUUID, tenant.TenantID)
	if err != nil {
		resp.HandleServiceError(w, r, "User not found", err)
		return
	}

	// Map to response DTO
	dtoRes := toUserResponseDTO(*user)

	resp.Success(w, dtoRes, "User fetched successfully")
}

// CreateUser creates a new user for the tenant.
//
// POST /users
//
// Creates a new user account within the authenticated tenant. The creator's
// context is used for audit tracking.
func (h *UserHandler) CreateUser(w http.ResponseWriter, r *http.Request) {
	// Get tenant from context (middleware already validated access)
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	// Get creator user from context (needed for audit trail)
	creatorUser := middleware.AuthFromRequest(r).User

	// Decode and validate request body
	var req UserCreateRequestDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}

	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	// Create user (includes creator context for audit trail)
	user, err := h.userService.Create(r.Context(), req.Username, req.Email, req.Phone, req.Password, req.Status, req.Metadata, tenant.TenantUUID.String(), creatorUser.UserUUID)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to create user", err)
		return
	}

	// Map to response DTO
	dtoRes := toUserResponseDTO(*user)

	var actorUserID *int64
	if creatorUser != nil {
		actorUserID = &creatorUser.UserID
	}
	changesJSON, _ := json.Marshal(map[string]any{"after": user})
	userUUIDRef := user.UserUUID
	h.logAudit(r, tenant.TenantID, actorUserID, "user.create", "user", userUUIDRef.String(), &userUUIDRef, string(changesJSON), "success")

	resp.Created(w, dtoRes, "User created successfully")
}

// UpdateUser updates an existing user.
//
// PUT /users/{user_uuid}
//
// Updates user account information. The service layer validates that the user
// belongs to the tenant. The updater's context is used for audit tracking.
func (h *UserHandler) UpdateUser(w http.ResponseWriter, r *http.Request) {
	// Get tenant from context (middleware already validated access)
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	// Get updater user from context (needed for audit trail)
	updaterUser := middleware.AuthFromRequest(r).User

	// Parse and validate user UUID from URL parameter
	userUUIDStr := chi.URLParam(r, "user_uuid")
	userUUID, err := uuid.Parse(userUUIDStr)
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid user UUID")
		return
	}

	// Decode and validate request body
	var req UserUpdateRequestDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}

	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	// Update user (service validates tenant ownership, includes updater context for audit)
	user, err := h.userService.Update(r.Context(), userUUID, tenant.TenantID, req.Username, req.Email, req.Phone, req.Status, req.Metadata, updaterUser.UserUUID)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to update user", err)
		return
	}

	// Map to response DTO
	dtoRes := toUserResponseDTO(*user)

	var actorUserIDUpd *int64
	if updaterUser != nil {
		actorUserIDUpd = &updaterUser.UserID
	}
	changesJSONUpd, _ := json.Marshal(map[string]any{"update": req, "after": user})
	h.logAudit(r, tenant.TenantID, actorUserIDUpd, "user.update", "user", userUUID.String(), &userUUID, string(changesJSONUpd), "success")

	resp.Success(w, dtoRes, "User updated successfully")
}

// SetUserStatus updates the status of a user.
//
// PATCH /users/{user_uuid}/status
//
// Updates only the status field of a user (e.g., active, inactive, suspended).
// This is a convenience endpoint for status-only updates.
func (h *UserHandler) SetUserStatus(w http.ResponseWriter, r *http.Request) {
	// Get tenant from context (middleware already validated access)
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	// Get updater user from context (needed for audit trail)
	updaterUser := middleware.AuthFromRequest(r).User

	// Parse and validate user UUID from URL parameter
	userUUIDStr := chi.URLParam(r, "user_uuid")
	userUUID, err := uuid.Parse(userUUIDStr)
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid user UUID")
		return
	}

	// Decode and validate request body
	var req UserSetStatusRequestDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}

	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	// Update user status (service validates tenant ownership, includes updater context for audit)
	user, err := h.userService.SetStatus(r.Context(), userUUID, tenant.TenantID, req.Status, updaterUser.UserUUID)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to update user status", err)
		return
	}

	// Map to response DTO
	dtoRes := toUserResponseDTO(*user)

	var actorUserIDSS *int64
	if updaterUser != nil {
		actorUserIDSS = &updaterUser.UserID
	}
	changesJSONSS, _ := json.Marshal(map[string]any{"update": req})
	h.logAudit(r, tenant.TenantID, actorUserIDSS, "user.set_status", "user", userUUID.String(), &userUUID, string(changesJSONSS), "success")

	resp.Success(w, dtoRes, "User status updated successfully")
}

// VerifyEmail marks a user's email as verified.
//
// POST /users/{user_uuid}/verify-email
//
// Verifies the user's email address and may mark the account as completed
// if all required verification steps are done.
func (h *UserHandler) VerifyEmail(w http.ResponseWriter, r *http.Request) {
	// Get tenant from context (middleware already validated access)
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	// Parse and validate user UUID from URL parameter
	userUUIDStr := chi.URLParam(r, "user_uuid")
	userUUID, err := uuid.Parse(userUUIDStr)
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid user UUID")
		return
	}

	// The actor is required: the service refuses to verify a contact on an
	// account more privileged than the actor's (IDP-005).
	actor := middleware.AuthFromRequest(r).User
	if actor == nil {
		resp.Error(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	// Verify email (service validates tenant ownership and target privilege)
	user, err := h.userService.VerifyEmail(r.Context(), userUUID, tenant.TenantID, actor.UserUUID)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to verify email", err)
		return
	}

	dtoRes := toUserResponseDTO(*user)

	actorUserIDVE := &actor.UserID
	changesJSONVE, _ := json.Marshal(map[string]any{"update": map[string]any{"is_email_verified": true}})
	h.logAudit(r, tenant.TenantID, actorUserIDVE, "user.verify_email", "user", userUUID.String(), &userUUID, string(changesJSONVE), "success")

	resp.Success(w, dtoRes, "Email verified and account completed successfully")
}

// VerifyPhone marks a user's phone number as verified.
//
// POST /users/{user_uuid}/verify-phone
//
// Verifies the user's phone number for two-factor authentication
// or account recovery purposes.
func (h *UserHandler) VerifyPhone(w http.ResponseWriter, r *http.Request) {
	// Get tenant from context (middleware already validated access)
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	// Parse and validate user UUID from URL parameter
	userUUIDStr := chi.URLParam(r, "user_uuid")
	userUUID, err := uuid.Parse(userUUIDStr)
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid user UUID")
		return
	}

	// The actor is required: the service refuses to verify a contact on an
	// account more privileged than the actor's (IDP-005).
	actor := middleware.AuthFromRequest(r).User
	if actor == nil {
		resp.Error(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	// Verify phone (service validates tenant ownership and target privilege)
	user, err := h.userService.VerifyPhone(r.Context(), userUUID, tenant.TenantID, actor.UserUUID)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to verify phone", err)
		return
	}

	dtoRes := toUserResponseDTO(*user)

	actorUserIDVP := &actor.UserID
	changesJSONVP, _ := json.Marshal(map[string]any{"update": map[string]any{"is_phone_verified": true}})
	h.logAudit(r, tenant.TenantID, actorUserIDVP, "user.verify_phone", "user", userUUID.String(), &userUUID, string(changesJSONVP), "success")

	resp.Success(w, dtoRes, "Phone verified successfully")
}

// SetUserPassword sets a user's password administratively.
//
// PUT /users/{user_uuid}/password
//
// The operator remedy for a user who can reach neither their password nor their
// inbox. force-password-change, the only lever that existed before, does nothing
// until the user manages to sign in on their own. The service holds this to the
// tenant's password policy and reuse history and evicts the target's live
// credentials, so it cannot be used to quietly take an account over and leave
// the previous holder's session working.
func (h *UserHandler) SetUserPassword(w http.ResponseWriter, r *http.Request) {
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}
	actor := middleware.AuthFromRequest(r).User
	if actor == nil {
		resp.Error(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	userUUID, err := uuid.Parse(chi.URLParam(r, "user_uuid"))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid user UUID")
		return
	}

	var req UserSetPasswordRequestDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}
	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	if err := h.userService.SetPassword(r.Context(), userUUID, tenant.TenantID, req.Password, req.Temporary, actor.UserUUID); err != nil {
		resp.HandleServiceError(w, r, "Failed to set password", err)
		return
	}

	// The password itself is never echoed into the audit trail — only that it was
	// set, and whether it was issued as a temporary credential.
	changesJSON, _ := json.Marshal(map[string]any{"update": map[string]any{"password_set": true, "temporary": req.Temporary}})
	h.logAudit(r, tenant.TenantID, &actor.UserID, "user.set_password", "user", userUUID.String(), &userUUID, string(changesJSON), "success")

	resp.Success(w, UserSetPasswordResponseDTO{
		Temporary:           req.Temporary,
		ForcePasswordChange: req.Temporary,
		SessionsRevoked:     true,
	}, "Password set successfully")
}

// DeleteUser deletes a user.
//
// DELETE /users/{user_uuid}
//
// Permanently deletes a user account from the tenant. The service layer
// validates tenant ownership. The deleter's context is used for audit tracking.
func (h *UserHandler) DeleteUser(w http.ResponseWriter, r *http.Request) {
	// Get tenant from context (middleware already validated access)
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	// Get deleter user from context (needed for audit trail)
	deleterUser := middleware.AuthFromRequest(r).User

	// Parse and validate user UUID from URL parameter
	userUUIDStr := chi.URLParam(r, "user_uuid")
	userUUID, err := uuid.Parse(userUUIDStr)
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid user UUID")
		return
	}

	// Delete user (service validates tenant ownership, includes deleter context for audit)
	user, err := h.userService.DeleteByUUID(r.Context(), userUUID, tenant.TenantID, deleterUser.UserUUID)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to delete user", err)
		return
	}

	// Map to response DTO
	dtoRes := toUserResponseDTO(*user)

	var actorUserIDDel *int64
	if deleterUser != nil {
		actorUserIDDel = &deleterUser.UserID
	}
	changesJSONDel, _ := json.Marshal(map[string]any{"before": map[string]any{"id": userUUID.String()}})
	h.logAudit(r, tenant.TenantID, actorUserIDDel, "user.delete", "user", userUUID.String(), &userUUID, string(changesJSONDel), "success")

	resp.Success(w, dtoRes, "User deleted successfully")
}

// AssignRoles assigns roles to a user.
//
// POST /users/{user_uuid}/roles
//
// Associates one or more roles with a user, granting them the permissions
// defined by those roles.
func (h *UserHandler) AssignRoles(w http.ResponseWriter, r *http.Request) {
	// Get tenant from context (middleware already validated access)
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	// Parse and validate user UUID from URL parameter
	userUUIDStr := chi.URLParam(r, "user_uuid")
	userUUID, err := uuid.Parse(userUUIDStr)
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid user UUID")
		return
	}

	// Decode and validate request body
	var req UserAssignRolesRequestDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}

	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	// The actor comes from the authenticated session, never the request body:
	// the service uses it to refuse granting a role the caller does not hold.
	actor := middleware.AuthFromRequest(r).User
	if actor == nil {
		resp.Error(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	// Assign roles to user (service validates tenant ownership)
	user, err := h.userService.AssignUserRoles(r.Context(), userUUID, req.RoleUUIDs, tenant.TenantID, actor.UserUUID)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to assign roles to user", err)
		return
	}

	// Map to response DTO
	dtoRes := toUserResponseDTO(*user)

	var actorUserIDAR *int64
	if authUser := middleware.AuthFromRequest(r).User; authUser != nil {
		actorUserIDAR = &authUser.UserID
	}
	changesJSONAR, _ := json.Marshal(map[string]any{"update": req})
	h.logAudit(r, tenant.TenantID, actorUserIDAR, "user.assign_roles", "user", userUUID.String(), &userUUID, string(changesJSONAR), "success")

	resp.Success(w, dtoRes, "Roles assigned to user successfully")
}

// RemoveRole removes a role from a user.
//
// DELETE /users/{user_uuid}/roles/{role_uuid}
//
// Removes the association between a role and a user, revoking the permissions
// granted by that role.
func (h *UserHandler) RemoveRole(w http.ResponseWriter, r *http.Request) {
	// Get tenant from context (middleware already validated access)
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	// Parse and validate user UUID from URL parameter
	userUUIDStr := chi.URLParam(r, "user_uuid")
	userUUID, err := uuid.Parse(userUUIDStr)
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid user UUID")
		return
	}

	// Parse and validate role UUID from URL parameter
	roleUUIDStr := chi.URLParam(r, "role_uuid")
	roleUUID, err := uuid.Parse(roleUUIDStr)
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid role UUID")
		return
	}

	actor := middleware.AuthFromRequest(r).User
	if actor == nil {
		resp.Error(w, http.StatusUnauthorized, "User not found in context")
		return
	}

	// Remove role from user (service validates tenant ownership and the actor)
	user, err := h.userService.RemoveUserRole(r.Context(), userUUID, roleUUID, tenant.TenantID, actor.UserUUID)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to remove role from user", err)
		return
	}

	// Map to response DTO
	dtoRes := toUserResponseDTO(*user)

	var actorUserIDRR *int64
	if authUser := middleware.AuthFromRequest(r).User; authUser != nil {
		actorUserIDRR = &authUser.UserID
	}
	changesJSONRR, _ := json.Marshal(map[string]any{"update": map[string]any{"role_id": roleUUIDStr}})
	h.logAudit(r, tenant.TenantID, actorUserIDRR, "user.remove_role", "user", userUUID.String(), &userUUID, string(changesJSONRR), "success")

	resp.Success(w, dtoRes, "Role removed from user successfully")
}

// ForcePasswordChange sets the force_password_change flag on a user.
//
// PUT /users/{user_uuid}/force-password-change
//
// Marks a user account so that they must change their password on next login.
func (h *UserHandler) ForcePasswordChange(w http.ResponseWriter, r *http.Request) {
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	userUUIDStr := chi.URLParam(r, "user_uuid")
	userUUID, err := uuid.Parse(userUUIDStr)
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid user UUID")
		return
	}

	actor := middleware.AuthFromRequest(r).User
	if actor == nil {
		resp.Error(w, http.StatusUnauthorized, "User not found in context")
		return
	}
	if err := h.userService.ForcePasswordChange(r.Context(), userUUID, tenant.TenantID, true, actor.UserUUID); err != nil {
		resp.HandleServiceError(w, r, "Failed to set force password change", err)
		return
	}

	var actorUserIDFPC *int64
	if authUser := middleware.AuthFromRequest(r).User; authUser != nil {
		actorUserIDFPC = &authUser.UserID
	}
	changesJSONFPC, _ := json.Marshal(map[string]any{"update": map[string]any{"force_password_change": true}})
	h.logAudit(r, tenant.TenantID, actorUserIDFPC, "user.force_password_change", "user", userUUID.String(), &userUUID, string(changesJSONFPC), "success")

	resp.Success(w, nil, "User will be required to change password on next login")
}

// Helper functions for converting service data to response DTOs

// toUserResponseDTO converts a service result to a user response DTO.
func toUserIdentityResponseDTO(i UserIdentityServiceDataResult) UserIdentityResponseDTO {
	return UserIdentityResponseDTO(i)
}

func toUserResponseDTO(u UserServiceDataResult) UserResponseDTO {
	result := UserResponseDTO{
		UserUUID:        u.UserUUID,
		Username:        u.Username,
		Fullname:        u.Fullname,
		Email:           u.Email,
		Phone:           u.Phone,
		IsEmailVerified: u.IsEmailVerified,
		IsPhoneVerified: u.IsPhoneVerified,
		Status:          u.Status,
		Metadata:        u.Metadata,
		LastLoginAt:     u.LastLoginAt,
		LoginCount:      u.LoginCount,
		EmailVerifiedAt: u.EmailVerifiedAt,
		PhoneVerifiedAt: u.PhoneVerifiedAt,
		ExternalID:      u.ExternalID,
		CreatedAt:       u.CreatedAt,
		UpdatedAt:       u.UpdatedAt,
		DeletedAt:       u.DeletedAt,
	}

	// Map Tenant if present
	if u.Tenant != nil {
		result.Tenant = &TenantResponseDTO{
			TenantUUID:  u.Tenant.TenantUUID,
			Name:        u.Tenant.Name,
			DisplayName: u.Tenant.DisplayName,
			Description: u.Tenant.Description,
			// Tenant identifier was dropped; the DNS-safe name is the slug.
			Identifier: u.Tenant.Name,
			Status:     u.Tenant.Status,
			IsSystem:   u.Tenant.IsSystem,
			Metadata:   u.Tenant.Metadata,
			CreatedAt:  u.Tenant.CreatedAt,
			UpdatedAt:  u.Tenant.UpdatedAt,
		}
	}

	return result
}

// GetUserRoles retrieves all roles assigned to a user with pagination and filters.
//
// GET /users/{user_uuid}/roles
//
// Returns a paginated list of roles assigned to the user. Supports filtering
// by role name, description, and status.
func (h *UserHandler) GetUserRoles(w http.ResponseWriter, r *http.Request) {
	// Parse and validate user UUID from URL parameter
	userUUIDStr := chi.URLParam(r, "user_uuid")
	userUUID, err := uuid.Parse(userUUIDStr)
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid user UUID")
		return
	}

	// Parse query parameters
	q := r.URL.Query()

	// Build filter DTO for validation
	reqParams := UserRoleFilterDTO{
		Name:                 ptr.PtrOrNil(q.Get("name")),
		Description:          ptr.PtrOrNil(q.Get("description")),
		Status:               ptr.PtrOrNil(q.Get("status")),
		PaginationRequestDTO: pagination.ParseQuery(r),
	}

	// Validate filter parameters
	if err := reqParams.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	// Get tenant from context (middleware already validated access)
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	// Build service filter with pagination and sorting params
	filter := GetUserRolesFilter{
		Name:        reqParams.Name,
		Description: reqParams.Description,
		Status:      reqParams.Status,
		Page:        reqParams.Page,
		Limit:       reqParams.Limit,
		SortBy:      reqParams.SortBy,
		SortOrder:   reqParams.SortOrder,
	}

	// Fetch roles for the user (service validates tenant ownership internally)
	roles, total, err := h.userService.GetUserRoles(r.Context(), userUUID, tenant.TenantID, filter)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to fetch user roles", err)
		return
	}

	// Map to DTOs
	rows := make([]RoleResponseDTO, len(roles))
	for i, role := range roles {
		rows[i] = RoleResponseDTO{
			RoleUUID:    role.RoleUUID,
			Name:        role.Name,
			Description: role.Description,
			IsDefault:   role.IsDefault,
			IsSystem:    role.IsSystem,
			CreatedAt:   role.CreatedAt,
			UpdatedAt:   role.UpdatedAt,
		}
	}

	totalPages := int((total + int64(reqParams.Limit) - 1) / int64(reqParams.Limit))
	response := PaginatedResponseDTO[RoleResponseDTO]{
		Rows:       rows,
		Total:      total,
		Page:       reqParams.Page,
		Limit:      reqParams.Limit,
		TotalPages: totalPages,
	}

	resp.Success(w, response, "User roles fetched successfully")
}

// GetUserMFA retrieves the MFA configuration for a specific user.
//
// GET /users/{user_uuid}/mfa
func (h *UserHandler) GetUserMFA(w http.ResponseWriter, r *http.Request) {
	userUUIDStr := chi.URLParam(r, "user_uuid")
	userUUID, err := uuid.Parse(userUUIDStr)
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid user UUID")
		return
	}

	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	result, err := h.userService.GetUserMFA(r.Context(), userUUID, tenant.TenantID)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to fetch user MFA", err)
		return
	}

	resp.Success(w, result, "User MFA fetched successfully")
}

// GetUserIdentities retrieves all identities for a user with pagination and filters.
//
// GET /users/{user_uuid}/identities
//
// Returns a paginated list of identity providers linked to the user (e.g., Google, GitHub).
// Supports filtering by provider type.
func (h *UserHandler) GetUserIdentities(w http.ResponseWriter, r *http.Request) {
	// Parse and validate user UUID from URL parameter
	userUUIDStr := chi.URLParam(r, "user_uuid")
	userUUID, err := uuid.Parse(userUUIDStr)
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid user UUID")
		return
	}

	// Parse query parameters
	q := r.URL.Query()

	// Build filter DTO for validation
	reqParams := UserIdentityFilterDTO{
		Provider:             ptr.PtrOrNil(q.Get("provider")),
		PaginationRequestDTO: pagination.ParseQuery(r),
	}

	// Validate filter parameters
	if err := reqParams.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	// Get tenant from context (middleware already validated access)
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	// Build service filter with pagination and sorting params
	filter := GetUserIdentitiesFilter{
		Provider:  reqParams.Provider,
		Page:      reqParams.Page,
		Limit:     reqParams.Limit,
		SortBy:    reqParams.SortBy,
		SortOrder: reqParams.SortOrder,
	}

	// Fetch identities for the user (service validates tenant ownership internally)
	identities, total, err := h.userService.GetUserIdentities(r.Context(), userUUID, tenant.TenantID, filter)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to fetch user identities", err)
		return
	}

	// Map to DTOs
	rows := make([]UserIdentityResponseDTO, len(identities))
	for i, identity := range identities {
		rows[i] = toUserIdentityResponseDTO(identity)
	}

	totalPages := int((total + int64(reqParams.Limit) - 1) / int64(reqParams.Limit))
	response := PaginatedResponseDTO[UserIdentityResponseDTO]{
		Rows:       rows,
		Total:      total,
		Page:       reqParams.Page,
		Limit:      reqParams.Limit,
		TotalPages: totalPages,
	}

	resp.Success(w, response, "User identities fetched successfully")
}

// GetUserSessions returns the active sessions for a user.
//
// GET /users/{user_uuid}/sessions
func (h *UserHandler) GetUserSessions(w http.ResponseWriter, r *http.Request) {
	userUUID, err := uuid.Parse(chi.URLParam(r, "user_uuid"))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid user UUID")
		return
	}

	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	sessions, err := h.userService.GetUserSessions(r.Context(), userUUID, tenant.TenantID)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to fetch user sessions", err)
		return
	}

	resp.Success(w, sessions, "User sessions fetched successfully")
}

// RevokeUserSession revokes a single active session for a user.
//
// DELETE /users/{user_uuid}/sessions/{session_uuid}
// assertCanManage requires an acting user allowed to manage the target
// (IDP-005) and writes the error response when not.
func (h *UserHandler) assertCanManage(w http.ResponseWriter, r *http.Request, userUUID uuid.UUID, tenantID int64) bool {
	actor := middleware.AuthFromRequest(r).User
	if actor == nil {
		resp.Error(w, http.StatusUnauthorized, "Unauthorized")
		return false
	}
	if err := h.userService.AssertCanManage(r.Context(), userUUID, tenantID, actor.UserUUID); err != nil {
		resp.HandleServiceError(w, r, "Access denied", err)
		return false
	}
	return true
}

func (h *UserHandler) RevokeUserSession(w http.ResponseWriter, r *http.Request) {
	userUUID, err := uuid.Parse(chi.URLParam(r, "user_uuid"))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid user UUID")
		return
	}

	sessionUUID, err := uuid.Parse(chi.URLParam(r, "session_uuid"))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid session UUID")
		return
	}

	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	if !h.assertCanManage(w, r, userUUID, tenant.TenantID) {
		return
	}
	if err := h.userService.RevokeUserSession(r.Context(), userUUID, tenant.TenantID, sessionUUID); err != nil {
		resp.HandleServiceError(w, r, "Failed to revoke session", err)
		return
	}

	var actorUserIDRS *int64
	if authUser := middleware.AuthFromRequest(r).User; authUser != nil {
		actorUserIDRS = &authUser.UserID
	}
	changesJSONRS, _ := json.Marshal(map[string]any{"update": map[string]any{"session_id": sessionUUID.String()}})
	sessionUUIDRef := sessionUUID
	h.logAudit(r, tenant.TenantID, actorUserIDRS, "user.revoke_session", "session", sessionUUID.String(), &sessionUUIDRef, string(changesJSONRS), "success")

	resp.Success(w, nil, "Session revoked successfully")
}

// RevokeAllUserSessions revokes every active session for a user (force global
// sign-out).
//
// DELETE /users/{user_uuid}/sessions
func (h *UserHandler) RevokeAllUserSessions(w http.ResponseWriter, r *http.Request) {
	userUUID, err := uuid.Parse(chi.URLParam(r, "user_uuid"))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid user UUID")
		return
	}

	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	if !h.assertCanManage(w, r, userUUID, tenant.TenantID) {
		return
	}
	if err := h.userService.RevokeAllUserSessions(r.Context(), userUUID, tenant.TenantID); err != nil {
		resp.HandleServiceError(w, r, "Failed to revoke sessions", err)
		return
	}

	var actorUserIDRA *int64
	if authUser := middleware.AuthFromRequest(r).User; authUser != nil {
		actorUserIDRA = &authUser.UserID
	}
	changesJSONRA, _ := json.Marshal(map[string]any{"update": map[string]any{"sessions": "all_revoked"}})
	userUUIDRefRA := userUUID
	h.logAudit(r, tenant.TenantID, actorUserIDRA, "user.revoke_all_sessions", "user", userUUID.String(), &userUUIDRefRA, string(changesJSONRA), "success")

	resp.Success(w, nil, "All sessions revoked successfully")
}

// UnlockUser clears a user's failed-login lockout (admin remediation).
//
// POST /users/{user_uuid}/unlock
func (h *UserHandler) UnlockUser(w http.ResponseWriter, r *http.Request) {
	userUUID, err := uuid.Parse(chi.URLParam(r, "user_uuid"))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid user UUID")
		return
	}

	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}
	if h.lockoutClearer == nil {
		resp.Error(w, http.StatusServiceUnavailable, "Unlock is not available")
		return
	}

	// Tenant-scoped lookup — errors if the user isn't accessible from this tenant.
	u, err := h.userService.GetByUUID(r.Context(), userUUID, tenant.TenantID)
	if err != nil || u == nil {
		resp.HandleServiceError(w, r, "Failed to unlock account", err)
		return
	}

	// Lockouts are keyed by the login identifier (email or username), so clear
	// both to fully unlock regardless of which the user logs in with.
	for _, identifier := range []string{u.Username, u.Email} {
		if strings.TrimSpace(identifier) == "" {
			continue
		}
		if cerr := h.lockoutClearer.ClearLockout(r.Context(), tenant.TenantID, identifier); cerr != nil {
			resp.HandleServiceError(w, r, "Failed to unlock account", cerr)
			return
		}
	}

	var actorUserID *int64
	if authUser := middleware.AuthFromRequest(r).User; authUser != nil {
		actorUserID = &authUser.UserID
	}
	changesJSON, _ := json.Marshal(map[string]any{"update": map[string]any{"lockout": "cleared"}})
	userUUIDRef := userUUID
	h.logAudit(r, tenant.TenantID, actorUserID, "user.unlock", "user", userUUID.String(), &userUUIDRef, string(changesJSON), "success")

	resp.Success(w, nil, "Account unlocked successfully")
}

// LinkUserIdentity links an existing external (federated) identity to a user.
//
// POST /users/{user_uuid}/identities
//
// The missing half of the admin identity surface, which could list and unlink
// but never link. Without it a user who signed up a second time through a new
// IdP was stuck with two accounts and no operator remedy, because the only
// linking path is self-service and requires access to the original account.
func (h *UserHandler) LinkUserIdentity(w http.ResponseWriter, r *http.Request) {
	actor := middleware.AuthFromRequest(r).User
	if actor == nil {
		resp.Error(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	userUUID, err := uuid.Parse(chi.URLParam(r, "user_uuid"))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid user UUID")
		return
	}

	var req UserLinkIdentityRequestDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}
	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	providerUUID, err := uuid.Parse(req.IdentityProviderUUID)
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid identity provider UUID")
		return
	}

	identity, err := h.userService.AdminLinkIdentity(r.Context(), userUUID, tenant.TenantID, providerUUID, req.Sub, actor.UserUUID)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to link identity", err)
		return
	}

	changesJSON, _ := json.Marshal(map[string]any{"update": map[string]any{
		"identity_provider_id": req.IdentityProviderUUID,
		"sub":                  req.Sub,
	}})
	h.logAudit(r, tenant.TenantID, &actor.UserID, "user.link_identity", "user_identity",
		identity.UserIdentityUUID.String(), &identity.UserIdentityUUID, string(changesJSON), "success")

	resp.Success(w, toUserIdentityResponseDTO(*identity), "Identity linked successfully")
}

// UnlinkUserIdentity unlinks an external (federated) identity from a user.
//
// DELETE /users/{user_uuid}/identities/{identity_uuid}
//
// Internal-surface admin operation: it requires a tenant context, records the
// authenticated admin as the actor, and delegates to the idp federation service
// which enforces tenant scoping and rejects unlinking the built-in identity.
func (h *UserHandler) UnlinkUserIdentity(w http.ResponseWriter, r *http.Request) {
	// The acting admin must be authenticated (actor of the audit event).
	actor := middleware.AuthFromRequest(r).User
	if actor == nil {
		resp.Error(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	// Internal surface requires a tenant context (validated by middleware).
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	userUUID, err := uuid.Parse(chi.URLParam(r, "user_uuid"))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid user UUID")
		return
	}

	identityUUID, err := uuid.Parse(chi.URLParam(r, "identity_uuid"))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid identity UUID")
		return
	}

	if h.identityUnlinker == nil {
		resp.Error(w, http.StatusInternalServerError, "Identity unlink service unavailable")
		return
	}
	if err := h.userService.AssertCanManage(r.Context(), userUUID, tenant.TenantID, actor.UserUUID); err != nil {
		resp.HandleServiceError(w, r, "Failed to unlink identity", err)
		return
	}

	if err := h.identityUnlinker.AdminUnlinkIdentity(r.Context(), tenant.TenantID, actor.UserID, userUUID, identityUUID.String()); err != nil {
		resp.HandleServiceError(w, r, "Failed to unlink identity", err)
		return
	}

	actorUserIDUL := &actor.UserID
	changesJSONUL, _ := json.Marshal(map[string]any{"update": map[string]any{"identity_id": identityUUID.String()}})
	h.logAudit(r, tenant.TenantID, actorUserIDUL, "user.unlink_identity", "user_identity", identityUUID.String(), &identityUUID, string(changesJSONUL), "success")

	resp.Success(w, nil, "Identity unlinked successfully")
}
