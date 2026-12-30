package user

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/event"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/cache"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/platform/valid"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

var userHashPasswordWithPolicy = security.HashPasswordWithPolicy

type UserServiceDataResult struct {
	UserUUID        uuid.UUID
	Username        string
	Fullname        string
	Email           string
	Phone           string
	IsEmailVerified bool
	IsPhoneVerified bool
	Status          string
	Metadata        datatypes.JSON
	LastLoginAt     *time.Time
	LoginCount      int
	EmailVerifiedAt *time.Time
	PhoneVerifiedAt *time.Time
	ExternalID      *string
	CreatedBy       *int64
	UpdatedBy       *int64
	Tenant          *TenantServiceDataResult
	UserIdentities  *[]UserIdentityServiceDataResult
	Roles           *[]RoleServiceDataResult
	CreatedAt       time.Time
	UpdatedAt       time.Time
	DeletedAt       *time.Time
	// Set while a self-service deletion is pending (D1).
	DeletionRequestedAt  *time.Time
	DeletionScheduledFor *time.Time
}

type UserIdentityServiceDataResult struct {
	UserIdentityUUID uuid.UUID
	Provider         string
	Sub              string
	Metadata         datatypes.JSON
	// The identity provider that issued this identity. Replaces the former
	// Client field: identities belong to a provider, and which applications may
	// use one is a separate relationship (client_identity_providers).
	IdentityProviderUUID *uuid.UUID
	IdentityProviderName string
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

type UserServiceGetFilter struct {
	Search     *string
	Username   *string
	Email      *string
	Phone      *string
	Fullname   *string
	Status     []string
	TenantID   int64
	RoleUUID   *string
	ClientUUID *string
	Deleted    bool
	Page       int
	Limit      int
	SortBy     string
	SortOrder  string
	Cursor     string
}

type UserServiceGetResult struct {
	Data            []UserServiceDataResult
	Total           int64
	Page            int
	Limit           int
	TotalPages      int
	TotalIsEstimate bool
	NextCursor      string
}

type UserService interface {
	Get(ctx context.Context, filter UserServiceGetFilter) (*UserServiceGetResult, error)
	GetByUUID(ctx context.Context, userUUID uuid.UUID, tenantID int64) (*UserServiceDataResult, error)
	Create(ctx context.Context, username string, email *string, phone *string, password string, status string, metadata datatypes.JSON, tenantUUID string, creatorUserUUID uuid.UUID) (*UserServiceDataResult, error)
	Update(ctx context.Context, userUUID uuid.UUID, tenantID int64, username string, email *string, phone *string, status string, metadata datatypes.JSON, updaterUserUUID uuid.UUID) (*UserServiceDataResult, error)
	SetStatus(ctx context.Context, userUUID uuid.UUID, tenantID int64, status string, updaterUserUUID uuid.UUID) (*UserServiceDataResult, error)
	// VerifyEmail / VerifyPhone mark a contact verified on an administrator's
	// say-so. The actor is held to assertCanManageUser: re-verifying an address an
	// admin just repointed is the second half of an email takeover.
	VerifyEmail(ctx context.Context, userUUID uuid.UUID, tenantID int64, actorUserUUID uuid.UUID) (*UserServiceDataResult, error)
	VerifyPhone(ctx context.Context, userUUID uuid.UUID, tenantID int64, actorUserUUID uuid.UUID) (*UserServiceDataResult, error)
	CompleteAccount(ctx context.Context, userUUID uuid.UUID, tenantID int64) (*UserServiceDataResult, error)
	DeleteByUUID(ctx context.Context, userUUID uuid.UUID, tenantID int64, deleterUserUUID uuid.UUID) (*UserServiceDataResult, error)
	// AnonymizeUser is the canonical GDPR Article 17 erasure implementation. It
	// anonymizes the user's PII in place (rather than hard-deleting the row, so
	// audit/referential integrity is preserved) and cascades to the user's
	// profile, sessions, and consents. Immutable audit tables (auth_events,
	// management_audit_log) are intentionally left untouched: they store only
	// integer user-id references (no PII), and their BEFORE UPDATE triggers
	// forbid mutation.
	AnonymizeUser(ctx context.Context, userID int64) error
	// SetLogoutNotifier wires the back-channel logout sender told before an
	// admin action ends all of a user's sessions. Nil skips it.
	SetLogoutNotifier(LogoutNotifier)
	AssignUserRoles(ctx context.Context, userUUID uuid.UUID, roleUUIDs []uuid.UUID, tenantID int64, actorUserUUID uuid.UUID) (*UserServiceDataResult, error)
	RemoveUserRole(ctx context.Context, userUUID uuid.UUID, roleUUID uuid.UUID, tenantID int64, actorUUID uuid.UUID) (*UserServiceDataResult, error)
	GetUserRoles(ctx context.Context, userUUID uuid.UUID, tenantID int64, filter GetUserRolesFilter) ([]RoleServiceDataResult, int64, error)
	GetUserIdentities(ctx context.Context, userUUID uuid.UUID, tenantID int64, filter GetUserIdentitiesFilter) ([]UserIdentityServiceDataResult, int64, error)
	GetUserSessions(ctx context.Context, userUUID uuid.UUID, tenantID int64) ([]*SessionDataResult, error)
	RevokeUserSession(ctx context.Context, userUUID uuid.UUID, tenantID int64, sessionUUID uuid.UUID) error
	RevokeAllUserSessions(ctx context.Context, userUUID uuid.UUID, tenantID int64) error
	// AssertCanManage applies the IDP-005 rule (self, owner-only-by-owner, no
	// unheld elevated permission) for admin actions that live outside this
	// service: identity unlink, session revocation and erasure requests.
	AssertCanManage(ctx context.Context, userUUID uuid.UUID, tenantID int64, actorUserUUID uuid.UUID) error
	AdminTargets
	// FindBySubAndClientID resolves a user from a JWT sub claim and client ID.
	// Used by UserContextMiddleware to populate the request context.
	FindBySubAndClientID(ctx context.Context, sub string, clientID string) (*User, error)
	// FindClientByIdentifier resolves the request's OAuth client. The client is
	// a property of the REQUEST, not of the identity — identities belong to an
	// identity provider and are usable from every client connected to it.
	FindClientByIdentifier(ctx context.Context, identifier string) (*Client, error)
	// ListMembershipCandidates returns SYSTEM-tenant users, which are the only
	// users tenant.CreateByUserUUID will accept as members. It is deliberately
	// separate from the general user list: that one is pinned to the caller's own
	// tenant, and widening it with a tenant filter would turn it into a
	// cross-tenant enumeration surface.
	//
	// Only a caller in the system tenant may list them (TEN-002): the system
	// tenant holds the platform's operators, and every tenant's admins hold the
	// route permission.
	ListMembershipCandidates(ctx context.Context, search *string, page, limit int) ([]MembershipCandidateDTO, int64, error)
	// FindByUserID loads a user by primary key with roles, permissions,
	// identities, and identity tenants preloaded. Used by multi-issuer
	// middleware to build AuthContext for federated principals.
	FindByUserID(ctx context.Context, userID int64) (*User, error)
	// ForcePasswordChange sets or clears the force_password_change flag for a user.
	ForcePasswordChange(ctx context.Context, userUUID uuid.UUID, tenantID int64, force bool, actorUUID uuid.UUID) error
	// SetPassword sets a user's password administratively, held to the same
	// tenant policy and reuse history as self-service rotation and always
	// evicting the target's live credentials. temporary=true forces the user to
	// choose their own on next login.
	SetPassword(ctx context.Context, userUUID uuid.UUID, tenantID int64, newPassword string, temporary bool, actorUserUUID uuid.UUID) error
	// AdminLinkIdentity attaches an existing external identity (provider + sub)
	// to a user on behalf of an administrator — the operator remedy for a
	// duplicate account created through a new IdP.
	AdminLinkIdentity(ctx context.Context, userUUID uuid.UUID, tenantID int64, providerUUID uuid.UUID, sub string, actorUserUUID uuid.UUID) (*UserIdentityServiceDataResult, error)
	// AdminUnlinkIdentity unlinks a federated identity from a user the actor
	// may manage.
	AdminUnlinkIdentity(ctx context.Context, userUUID uuid.UUID, tenantID int64, identityUUID uuid.UUID, actorUserID int64, actorUserUUID uuid.UUID) error
	// UnlockUser clears a user's failed-login lockout (admin remediation).
	UnlockUser(ctx context.Context, userUUID uuid.UUID, tenantID int64) error
	GetUserMFA(ctx context.Context, userUUID uuid.UUID, tenantID int64) (*UserMFAResponseDTO, error)
	// EnsureUserInTenant copies the user identified by userUUID into the target
	// tenant if they do not already have a record there. Returns the userID in
	// the target tenant (existing or newly created).
	EnsureUserInTenant(ctx context.Context, userUUID uuid.UUID, targetTenantID int64) (int64, error)
	// GrantRoleByName looks up a role by name within the tenant and assigns it to
	// the user identified by userUUID. Used by tenant member provisioning to
	// grant the super-admin role when a user is added as an owner.
	GrantRoleByName(ctx context.Context, userUUID uuid.UUID, tenantID int64, roleName string) error
	// CountByStatus counts the tenant's live users (those with an identity in it); status "" counts them all.
	CountByStatus(ctx context.Context, tenantID int64, status string) (int64, error)
	// MayGrantRole reports whether the user may hand out the role through an
	// invitation or a registration flow (IAM-047).
	MayGrantRole(ctx context.Context, userID, tenantID, roleID int64) (bool, error)
	// EmailTaken reports whether tenantID already has a user with the email,
	// compared case-insensitively (invite.UserEmailReader).
	EmailTaken(ctx context.Context, tenantID int64, email string) (bool, error)
}

type userService struct {
	mailer              *email.Mailer
	db                  *gorm.DB
	userRepo            UserRepository
	userIdentityRepo    UserIdentityRepository
	userRoleRepo        UserRoleRepository
	roleRepo            RoleRepository
	tenants             TenantIDReader
	providers           IdentityProviderReader
	clientRepo          ClientRepository
	cacheInvalidator    cache.Invalidator
	userTokenRepo       UserTokenRepository
	securitySettingRepo secpolicy.SecuritySettingRepository // nil → use defaults
	passwordHistoryRepo UserPasswordHistoryRepository       // nil → skip history
	authEventService    authevent.AuthEventService
	eventService        event.EventService // nil → skip integration events
	logoutNotifier      LogoutNotifier     // nil → no back-channel logout
	lockoutClearer      UserLockoutClearer // nil → UnlockUser unavailable
	identityUnlinker    IdentityUnlinker   // nil → AdminUnlinkIdentity fails closed
	sessions            SessionEnder
	refreshTokens       RefreshTokenRevoker
	factors             FactorEraser
	audit               *auditlog.Recorder
}

// LogoutNotifier sends the OIDC back-channel logout to the relying parties of
// every session of a user (OAU-021). It must run before the refresh tokens are
// revoked: it finds those parties through them. internal/app supplies oauth's
// notifier; importing oauth here would be a cycle.
type LogoutNotifier interface {
	UserSessionsEnded(ctx context.Context, userID int64)
}

func (s *userService) SetLogoutNotifier(n LogoutNotifier) { s.logoutNotifier = n }

// notifyLogout tells the user's relying parties their sessions are ending.
func (s *userService) notifyLogout(ctx context.Context, userID int64) {
	if s.logoutNotifier != nil {
		s.logoutNotifier.UserSessionsEnded(ctx, userID)
	}
}

// UserServiceDeps are the user service's collaborators. Audit is required
// (ARC-002); a nil EventService skips integration events, a nil
// LockoutClearer makes UnlockUser unavailable and a nil IdentityUnlinker makes
// AdminUnlinkIdentity fail closed.
type UserServiceDeps struct {
	DB                  *gorm.DB
	UserRepo            UserRepository
	UserIdentityRepo    UserIdentityRepository
	UserRoleRepo        UserRoleRepository
	RoleRepo            RoleRepository
	Tenants             TenantIDReader
	Providers           IdentityProviderReader
	ClientRepo          ClientRepository
	CacheInvalidator    cache.Invalidator
	UserTokenRepo       UserTokenRepository
	SecuritySettingRepo secpolicy.SecuritySettingRepository
	PasswordHistoryRepo UserPasswordHistoryRepository
	AuthEvents          authevent.AuthEventService
	EventService        event.EventService
	LockoutClearer      UserLockoutClearer
	IdentityUnlinker    IdentityUnlinker
	// Sessions and RefreshTokens end a user's live credentials on disable,
	// credential reset and delete. Both are required. Factors deletes the
	// MFA factors on erasure and is required too.
	Sessions      SessionEnder
	RefreshTokens RefreshTokenRevoker
	Factors       FactorEraser
	Audit         *auditlog.Recorder
	// Mailer caches the template sources the service renders; nil reads the database.
	Mailer *email.Mailer
}

// NewUserService builds the user service.
func NewUserService(d UserServiceDeps) (UserService, error) {
	if d.Audit == nil {
		return nil, errors.New("user: user service needs an audit recorder")
	}
	if d.Sessions == nil || d.RefreshTokens == nil || d.Factors == nil {
		return nil, errors.New("user: user service needs the session and refresh-token revokers and the factor eraser")
	}
	return &userService{
		mailer:              d.Mailer,
		db:                  d.DB,
		userRepo:            d.UserRepo,
		userIdentityRepo:    d.UserIdentityRepo,
		userRoleRepo:        d.UserRoleRepo,
		roleRepo:            d.RoleRepo,
		tenants:             d.Tenants,
		providers:           d.Providers,
		clientRepo:          d.ClientRepo,
		cacheInvalidator:    d.CacheInvalidator,
		userTokenRepo:       d.UserTokenRepo,
		securitySettingRepo: d.SecuritySettingRepo,
		passwordHistoryRepo: d.PasswordHistoryRepo,
		authEventService:    authevent.OrNoop(d.AuthEvents),
		eventService:        d.EventService,
		lockoutClearer:      d.LockoutClearer,
		identityUnlinker:    d.IdentityUnlinker,
		sessions:            d.Sessions,
		refreshTokens:       d.RefreshTokens,
		factors:             d.Factors,
		audit:               d.Audit,
	}, nil
}

// invalidateUserCache clears all cached user-context entries for the given
// user's identities. Call this after any mutation that changes data visible
// in the user-context cache (user fields, roles, status, etc.).
func (s *userService) invalidateUserCache(ctx context.Context, identities []UserIdentity) {
	seen := make(map[string]struct{})
	for _, id := range identities {
		if _, ok := seen[id.Sub]; ok {
			continue
		}
		seen[id.Sub] = struct{}{}
		s.cacheInvalidator.InvalidateUserAll(ctx, id.Sub)
	}
}

// Helper function to find the default role for a tenant
func (s *userService) findDefaultRole(ctx context.Context, roleRepo RoleRepository, tenantID int64) (*Role, error) {
	// First try to find a role marked as default
	filter := RoleRepositoryGetFilter{
		IsDefault: &[]bool{true}[0],
		TenantID:  tenantID,
		Page:      1,
		Limit:     1,
	}

	result, err := roleRepo.FindPaginated(ctx, filter)
	if err != nil {
		return nil, err
	}

	if len(result.Data) > 0 {
		return &result.Data[0], nil
	}

	// Fallback: if no default role found, try to find "registered" role
	role, err := roleRepo.FindByNameAndTenantID(ctx, shared.RoleRegistered, tenantID)
	if err != nil {
		return nil, err
	}
	if role == nil {
		return nil, apperror.NewValidation("no default role found for tenant")
	}

	return role, nil
}

func (s *userService) Get(ctx context.Context, filter UserServiceGetFilter) (*UserServiceGetResult, error) {
	ctx, span := tracer.Start(ctx, "user.list")
	defer span.End()

	// Convert role UUID to ID if provided
	var roleID *int64
	if filter.RoleUUID != nil {
		roleUUIDParsed, err := uuid.Parse(*filter.RoleUUID)
		if err != nil {
			return nil, apperror.NewValidation("invalid role UUID")
		}

		role, err := s.roleRepo.FindByUUID(ctx, roleUUIDParsed)
		if err != nil || role == nil {
			return nil, apperror.OnMiss(err, apperror.NewNotFound("role"))
		}
		roleID = &role.RoleID
	}

	// Convert client UUID to ID if provided
	var clientID *int64
	if filter.ClientUUID != nil {
		clientUUIDParsed, err := uuid.Parse(*filter.ClientUUID)
		if err != nil {
			return nil, apperror.NewValidation("invalid client UUID")
		}
		client, err := s.clientRepo.FindByUUIDAndTenantID(ctx, clientUUIDParsed, filter.TenantID)
		if err != nil || client == nil {
			return nil, apperror.OnMiss(err, apperror.NewNotFound("client"))
		}
		clientID = &client.ClientID
	}

	// Build query filter
	queryFilter := UserRepositoryGetFilter{
		Search:    filter.Search,
		Username:  filter.Username,
		Email:     filter.Email,
		Phone:     filter.Phone,
		Fullname:  filter.Fullname,
		Status:    filter.Status,
		TenantID:  &filter.TenantID,
		RoleID:    roleID,
		ClientID:  clientID,
		Deleted:   filter.Deleted,
		Page:      filter.Page,
		Limit:     filter.Limit,
		SortBy:    filter.SortBy,
		SortOrder: filter.SortOrder,
		Cursor:    filter.Cursor,
	}

	result, err := s.userRepo.FindPaginated(ctx, queryFilter)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "list users failed")
		return nil, err
	}

	// Build response data
	resData := make([]UserServiceDataResult, len(result.Data))
	for i, rdata := range result.Data {
		resData[i] = *toUserServiceDataResult(&rdata)
	}

	span.SetStatus(codes.Ok, "")
	return &UserServiceGetResult{
		Data:            resData,
		Total:           result.Total,
		Page:            result.Page,
		Limit:           result.Limit,
		TotalPages:      result.TotalPages,
		TotalIsEstimate: result.TotalIsEstimate,
		NextCursor:      result.Cursor,
	}, nil
}

func (s *userService) GetByUUID(ctx context.Context, userUUID uuid.UUID, tenantID int64) (*UserServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "user.getByUUID")
	defer span.End()
	span.SetAttributes(attribute.String("user.uuid", userUUID.String()), attribute.Int64("tenant.id", tenantID))

	user, err := s.userRepo.FindByUUID(ctx, userUUID, "UserIdentities.Tenant")
	if err != nil || user == nil {
		if err != nil {
			span.RecordError(err)
		}
		span.SetStatus(codes.Error, "user not found")
		return nil, apperror.OnMiss(err, apperror.NewNotFound("user"))
	}

	// Validate tenant ownership - check if user has an identity in this tenant
	if !userHasTenantAccess(user, tenantID) {
		span.SetStatus(codes.Error, "user not found")
		return nil, apperror.NewNotFound("user")
	}

	span.SetStatus(codes.Ok, "")
	return toUserServiceDataResult(user), nil
}

func (s *userService) Create(ctx context.Context, username string, email *string, phone *string, password string, status string, metadata datatypes.JSON, tenantUUID string, creatorUserUUID uuid.UUID) (*UserServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "user.create")
	defer span.End()
	span.SetAttributes(attribute.String("user.username", username))
	// The admin and gRPC create paths apply the same username rule as
	// registration and rename, so no path can mint a username that is someone
	// else's email (IDP-013).
	if err := valid.Username(username, ptr.Deref(email)); err != nil {
		return nil, apperror.NewValidation(err.Error())
	}

	var createdUser *User
	var capturedTenantID, capturedActorID int64

	err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		// Parse tenant UUID
		tenantUUIDParsed, err := uuid.Parse(tenantUUID)
		if err != nil {
			return apperror.NewValidation("invalid tenant UUID")
		}

		// Validate tenant exists
		targetTenantID, err := s.tenants.TenantIDByUUID(txCtx, tenantUUIDParsed)
		if err != nil || targetTenantID == 0 {
			return apperror.OnMiss(err, apperror.NewNotFound("tenant"))
		}
		targetTenant := &Tenant{TenantID: targetTenantID}

		// Get creator user with tenant info
		creatorUser, err := s.userRepo.FindByUUID(txCtx, creatorUserUUID, "UserIdentities.Tenant")
		if err != nil || creatorUser == nil {
			return apperror.OnMiss(err, apperror.NewNotFoundWithReason("creator user not found"))
		}

		// Validate tenant access permissions
		if err := validateActorTenant(txCtx, creatorUser, targetTenant); err != nil {
			return err
		}
		capturedTenantID = targetTenant.TenantID
		capturedActorID = creatorUser.UserID

		// Uniqueness is scoped to the target tenant — the same username/email may
		// exist in other tenants.
		existingUser, err := s.userRepo.FindByUsernameAndTenantID(txCtx, username, targetTenant.TenantID)
		if err != nil {
			return err
		}
		if existingUser != nil {
			return apperror.NewConflict("username already exists")
		}

		// Check if user already exists by email (only if email is provided)
		if email != nil && *email != "" {
			existingUser, err = s.userRepo.FindByEmailAndTenantID(txCtx, *email, targetTenant.TenantID)
			if err != nil {
				return err
			}
			if existingUser != nil {
				return apperror.NewConflict("email already exists")
			}
		}

		// Validate password against tenant policy
		policy, err := secpolicy.LoadPasswordPolicy(txCtx, s.securitySettingRepo, targetTenant.TenantID)
		if err != nil {
			return err
		}
		if err = security.ValidatePasswordPolicyWithContext(txCtx, password, policy); err != nil {
			return apperror.NewValidation(err.Error())
		}

		// Hash password
		hashedPassword, err := userHashPasswordWithPolicy(txCtx, []byte(password), policy)
		if err != nil {
			return err
		}

		// Create user
		hashedPasswordStr := string(hashedPassword)
		now := time.Now()
		temporaryPasswordExpiresAt := now.Add(time.Duration(policy.TempPasswordValidityHours) * time.Hour)

		// Convert optional pointers to strings
		emailStr := ""
		if email != nil {
			emailStr = *email
		}
		phoneStr := ""
		if phone != nil {
			phoneStr = valid.NormalizePhone(*phone)
		}

		newUser := &User{
			TenantID:                   targetTenant.TenantID,
			Username:                   username,
			Email:                      emailStr,
			Phone:                      phoneStr,
			Password:                   &hashedPasswordStr,
			Status:                     status,
			Metadata:                   metadata,
			ForcePasswordChange:        true,
			PasswordChangedAt:          &now,
			TemporaryPasswordExpiresAt: &temporaryPasswordExpiresAt,
		}

		_, err = s.userRepo.Create(txCtx, newUser)
		if err != nil {
			return err
		}

		// Record password history within the same transaction. Using the base
		// (non-tx) repo here inserts before the user row is committed, so the
		// user_password_history.user_id FK fails and history is silently dropped.
		if s.passwordHistoryRepo != nil {
			if err := secpolicy.RecordPasswordHistory(txCtx, s.passwordHistoryRepo, newUser.UserID, policy.HistoryCount, hashedPasswordStr); err != nil {
				return apperror.NewInternal("failed to record password history", err)
			}
		}

		// Find default auth client for this tenant
		defaultClient, err := s.clientRepo.FindDefaultByTenantID(txCtx, targetTenant.TenantID)
		if err != nil || defaultClient == nil {
			return apperror.OnMiss(err, apperror.NewNotFoundWithReason("default auth client not found for tenant"))
		}

		// Resolve the tenant's default identity provider. Clients relate to IdPs
		// via the client_identity_providers join table, so Client.IdentityProviderID
		// is a transient (gorm:"-") field that FindDefaultByTenantID does not
		// populate — using it here would insert identity_provider_id = 0 and violate
		// fk_user_identities_idp. Look the default IdP up directly instead.
		defaultIdPID, err := s.providers.DefaultProviderID(txCtx, targetTenant.TenantID)
		if err != nil || defaultIdPID == 0 {
			return apperror.OnMiss(err, apperror.NewNotFoundWithReason("default identity provider not found for tenant"))
		}

		// Create default user identity
		userIdentity := &UserIdentity{
			TenantID:           targetTenant.TenantID,
			UserID:             newUser.UserID,
			IdentityProviderID: defaultIdPID,
			Provider:           shared.ProviderMaintainerd,
			Sub:                newUser.UserUUID.String(),
			Metadata:           datatypes.JSON([]byte(`{}`)),
		}

		_, err = s.userIdentityRepo.Create(txCtx, userIdentity)
		if err != nil {
			return err
		}

		// Assign default registered role to the user
		defaultRole, err := s.findDefaultRole(txCtx, s.roleRepo, targetTenant.TenantID)
		if err != nil {
			return err
		}

		userRole := &UserRole{
			UserID: newUser.UserID,
			RoleID: defaultRole.RoleID,
		}

		_, err = s.userRoleRepo.Create(txCtx, userRole)
		if err != nil {
			return err
		}

		// Display name is not stored on the user — it is derived from the user's
		// Profile (see computeFullname). A new user has no profile yet, so the
		// response carries an empty fullname until a profile is created.

		// Fetch created user with relationships
		createdUser, err = s.userRepo.FindByUUID(txCtx, newUser.UserUUID, "UserIdentities.IdentityProvider", "UserIdentities.Tenant", "Roles", "Profile")
		if err != nil {
			return err
		}

		// Emit integration event inside the transaction
		if s.eventService != nil {
			if _, emitErr := s.eventService.Emit(txCtx, event.NewIntegrationEvent(
				event.EventTypeUserCreated, 1, targetTenant.TenantID,
			).SetActor(&creatorUser.UserID).SetSubject(&createdUser.UserUUID, "user")); emitErr != nil {
				return emitErr
			}
		}

		s.recordUser(txCtx, targetTenant.TenantID, "user.create", createdUser.UserUUID, auditlog.Change{After: userAuditSnapshot(toUserServiceDataResult(createdUser))})
		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "create user failed")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:     capturedTenantID,
		ActorUserID:  &capturedActorID,
		TargetUserID: &createdUser.UserID,
		IPAddress:    middleware.ClientIPFromContext(ctx),
		UserAgent:    ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:     authevent.AuthEventCategoryUser,
		EventType:    authevent.AuthEventTypeUserCreated,
		Severity:     authevent.AuthEventSeverityInfo,
		Result:       authevent.AuthEventResultSuccess,
		Description:  ptr.Ptr(fmt.Sprintf("User created: %s", createdUser.Username)),
	})
	return toUserServiceDataResult(createdUser), nil
}

func (s *userService) Update(ctx context.Context, userUUID uuid.UUID, tenantID int64, username string, email *string, phone *string, status string, metadata datatypes.JSON, updaterUserUUID uuid.UUID) (*UserServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "user.update")
	defer span.End()
	span.SetAttributes(attribute.String("user.uuid", userUUID.String()), attribute.Int64("tenant.id", tenantID))

	var updatedUser *User
	var capturedActorID int64
	// Captured for the out-of-band notice sent AFTER the commit: the old address
	// is the only party who can tell that a takeover just happened.
	var previousEmail, replacementEmail string

	err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		// Check if target user exists. Preload the identity's Tenant so the
		// tenant-access check below has a non-nil tenant to validate against.
		user, err := s.userRepo.FindByUUID(txCtx, userUUID, "UserIdentities.Tenant")
		if err != nil || user == nil {
			return apperror.OnMiss(err, apperror.NewNotFound("user"))
		}

		// Validate tenant ownership.
		if !userHasTenantAccess(user, tenantID) {
			return apperror.NewNotFound("user")
		}

		// Get updater user with tenant info
		updaterUser, err := s.userRepo.FindByUUID(txCtx, updaterUserUUID, "UserIdentities.Tenant")
		if err != nil || updaterUser == nil {
			return apperror.OnMiss(err, apperror.NewNotFoundWithReason("updater user not found"))
		}

		// Validate tenant access permissions
		if err := validateActorTenant(txCtx, updaterUser, user.UserIdentities[0].Tenant); err != nil {
			return err
		}
		if err := assertCanManageUser(txCtx, s.userRepo, updaterUser, user, tenantID); err != nil {
			return err
		}
		newStatus := status
		if newStatus == "" {
			newStatus = user.Status
		}
		if err := refuseActivationWhileDeletionPending(user, newStatus); err != nil {
			return err
		}
		capturedActorID = updaterUser.UserID
		beforeSnapshot := userModelAuditSnapshot(user)

		// A username that is the account's email follows it to the new address.
		newEmail := user.Email
		if email != nil {
			newEmail = *email
		}
		if username == user.Username && newEmail != "" && user.Email != "" && strings.EqualFold(username, user.Email) {
			username = newEmail
		}
		if err := valid.UsernameOwnsEmail(username, newEmail); err != nil {
			return apperror.NewValidation(err.Error())
		}

		// Check if username is taken by another user in the same tenant
		if username != user.Username {
			// A rename follows the registration rule (IDP-013); an unchanged
			// legacy name is left alone so the rest of the row stays editable.
			if err := valid.UsernameCharset(username); err != nil {
				return apperror.NewValidation(err.Error())
			}
			existingUser, err := s.userRepo.FindByUsernameAndTenantID(txCtx, username, user.TenantID)
			if err != nil {
				return err
			}
			if existingUser != nil && existingUser.UserID != user.UserID {
				return apperror.NewConflict("username already exists")
			}
		}

		// Convert optional pointers to strings
		emailStr := ""
		if email != nil {
			emailStr = *email
		}
		phoneStr := ""
		if phone != nil {
			phoneStr = valid.NormalizePhone(*phone)
		}

		// Check if email is taken by another user in the same tenant (only if email is provided and different)
		if email != nil && *email != "" && *email != user.Email {
			existingUser, err := s.userRepo.FindByEmailAndTenantID(txCtx, *email, user.TenantID)
			if err != nil {
				return err
			}
			if existingUser != nil && existingUser.UserID != user.UserID {
				return apperror.NewConflict("email already exists")
			}
		}

		// Update user - build changed fields list
		//
		// The write is a map, not the User struct it used to be: GORM's
		// Updates(struct) skips zero values, so `is_email_verified = false` and a
		// nil `email_verified_at` — the whole point of the reset below — would have
		// been silently dropped from the statement.
		var changed []string
		updates := map[string]any{"username": username}
		if username != user.Username {
			changed = append(changed, "username")
		}
		// Written only when the caller names it: writing back the status read above
		// would undo a concurrent suspension.
		if status != "" {
			updates["status"] = status
		}
		if newStatus != user.Status {
			changed = append(changed, "status")
		}
		emailChanged := email != nil && emailStr != user.Email
		phoneChanged := phone != nil && phoneStr != user.Phone
		// A map update bypasses the model's nullempty serializer, so a cleared
		// address is written as NULL here (DAT-007).
		if email != nil {
			updates["email"] = ptr.PtrOrNil(emailStr)
		}
		if emailChanged {
			changed = append(changed, "email")
			// An admin rewriting the sign-in address must not inherit the previous
			// address's proof of control. Leaving is_email_verified set turned
			// "user:update" into an account-takeover primitive: point the account at
			// an attacker-controlled inbox and the already-verified flag let the
			// recovery flows (forgot-password, magic link) treat it as proven.
			// Verification is a statement about an address, never about a row.
			updates["is_email_verified"] = false
			updates["email_verified_at"] = nil
			changed = append(changed, "is_email_verified")
			previousEmail, replacementEmail = user.Email, emailStr
		}
		if phone != nil {
			updates["phone"] = ptr.PtrOrNil(phoneStr)
		}
		if phoneChanged {
			changed = append(changed, "phone")
			// Same rule for the phone channel, which carries SMS OTP and recovery.
			updates["is_phone_verified"] = false
			updates["phone_verified_at"] = nil
			changed = append(changed, "is_phone_verified")
		}
		if metadata != nil {
			updates["metadata"] = metadata
			changed = append(changed, "metadata")
		}

		_, err = s.userRepo.UpdateByUUID(txCtx, userUUID, updates)
		if err != nil {
			return err
		}

		// Two reasons to evict, one call:
		//
		//   deactivated  — a status change made through the general update endpoint
		//                  disables the account exactly as PATCH /status does.
		//                  Routing round the dedicated endpoint cannot be a way to
		//                  keep a disabled user signed in.
		//   identity moved — the live sessions and refresh tokens were minted for a
		//                  sign-in identity the account no longer has, so the
		//                  rewrite cannot hand an account over with its existing
		//                  tokens still working.
		deactivated := newStatus != user.Status && newStatus != shared.StatusActive
		if emailChanged {
			// Links mailed to the previous address must not open the account.
			if e := s.userTokenRepo.RevokeEmailedByUserID(txCtx, user.UserID); e != nil {
				return e
			}
		}
		if deactivated || emailChanged || username != user.Username {
			s.notifyLogout(txCtx, user.UserID)
			if e := s.revokeLiveCredentials(txCtx, user.UserID, shared.SessionRevokeAdmin); e != nil {
				return e
			}
		}

		// Fetch updated user with relationships
		updatedUser, err = s.userRepo.FindByUUID(txCtx, userUUID, "UserIdentities.IdentityProvider", "UserIdentities.Tenant", "Roles", "Profile")
		if err != nil {
			return err
		}

		// Emit integration event inside the transaction
		if s.eventService != nil && len(changed) > 0 {
			if _, emitErr := s.eventService.Emit(txCtx, event.NewIntegrationEvent(
				event.EventTypeUserUpdated, 1, tenantID,
			).SetActor(&updaterUser.UserID).
				SetSubject(&updatedUser.UserUUID, "user").
				SetChangedFields(changed...)); emitErr != nil {
				return emitErr
			}
		}

		s.recordUser(txCtx, tenantID, "user.update", userUUID, auditlog.Change{Before: beforeSnapshot, After: userAuditSnapshot(toUserServiceDataResult(updatedUser))})
		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "update user failed")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	s.invalidateUserCache(ctx, updatedUser.UserIdentities)
	// Best-effort and deliberately after the commit: the change has already
	// landed, so a broken SMTP config must not roll it back or fail the call.
	s.notifyEmailReplacedByAdmin(ctx, updatedUser, previousEmail, replacementEmail)
	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:     tenantID,
		ActorUserID:  &capturedActorID,
		TargetUserID: &updatedUser.UserID,
		IPAddress:    middleware.ClientIPFromContext(ctx),
		UserAgent:    ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:     authevent.AuthEventCategoryUser,
		EventType:    authevent.AuthEventTypeUserUpdated,
		Severity:     authevent.AuthEventSeverityInfo,
		Result:       authevent.AuthEventResultSuccess,
		Description:  ptr.Ptr(fmt.Sprintf("User updated: %s", updatedUser.Username)),
	})
	return toUserServiceDataResult(updatedUser), nil
}

// revokeLiveCredentials ends every credential a user currently holds, in the
// transaction txCtx carries.
//
// Setting users.status alone never signed anyone out: the access token stayed
// valid until expiry and the refresh token kept minting replacements, so
// "suspend this account" was a label, not an eviction. Offboarding has to reach
// all three stores at once —
//
//	user_sessions        the canonical browser/app session (authn)
//	oauth_refresh_tokens the long-lived credential that re-mints access tokens
//	user_tokens          legacy session rows the admin session console still lists
//
// The first two go through their owners' ports (ADR-0005); every write joins
// the caller's transaction, so it commits or rolls back WITH the status change.
// An error aborts the status change entirely — a user reported as suspended
// while still holding live credentials is the exact failure this prevents.
func (s *userService) revokeLiveCredentials(txCtx context.Context, userID int64, reason string) error {
	if e := s.sessions.EndSessions(txCtx, userID, nil, reason); e != nil {
		return apperror.NewInternal("failed to revoke sessions", e)
	}

	if _, e := s.refreshTokens.RevokeByUserID(txCtx, userID); e != nil {
		return apperror.NewInternal("failed to revoke refresh tokens", e)
	}

	if e := database.Conn(txCtx, s.db).Model(&UserToken{}).
		Where("user_id = ? AND token_type = ? AND is_revoked = false", userID, shared.TokenTypeSession).
		Update("is_revoked", true).Error; e != nil {
		return apperror.NewInternal("failed to revoke session tokens", e)
	}

	return nil
}

// notifyEmailReplacedByAdmin warns the address an admin just replaced.
//
// The admin path had no notice at all, which is what made it a usable takeover
// primitive: an operator (or anyone holding a stolen admin session) could move
// the sign-in identity to a mailbox they control and the real owner's first
// clue would be a password reset they never asked for. The out-of-band notice
// to the OLD address is the only channel the attacker does not already own.
// It mirrors accountService.notifyPreviousEmailOfChange, which covers the
// self-service half of the same change.
//
// The body is composed inline for the same reason as the self-service twin:
// there is no seeded "email changed" template, and rendering an unrelated one
// would send the wrong message.
func (s *userService) notifyEmailReplacedByAdmin(ctx context.Context, user *User, previousEmail, newEmail string) {
	if previousEmail == "" || previousEmail == newEmail {
		return
	}
	bodyPlain := fmt.Sprintf(
		"An administrator just changed the email address on your account from %s to %s.\n\n"+
			"If you did not expect this, contact your administrator immediately — "+
			"whoever made the change can now receive your sign-in and password-reset mail.",
		previousEmail, newEmail)
	if err := email.SendEmail(ctx, s.mailer, email.SendEmailParams{
		TenantID:  user.TenantID,
		To:        previousEmail,
		Subject:   "Your account email address was changed",
		BodyHTML:  fmt.Sprintf("<p>%s</p>", bodyPlain),
		BodyPlain: bodyPlain,
	}); err != nil {
		slog.ErrorContext(ctx, "user: failed to notify previous email of an administrative address change",
			"error", err, "user_id", user.UserID)
	}
}

func (s *userService) SetStatus(ctx context.Context, userUUID uuid.UUID, tenantID int64, status string, updaterUserUUID uuid.UUID) (*UserServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "user.setStatus")
	defer span.End()
	span.SetAttributes(attribute.String("user.uuid", userUUID.String()), attribute.Int64("tenant.id", tenantID), attribute.String("user.status", status))

	// Check if target user exists. Preload the identity's Tenant so the
	// tenant-access check below has a non-nil tenant to validate against.
	user, err := s.userRepo.FindByUUID(ctx, userUUID, "UserIdentities.Tenant")
	if err != nil || user == nil {
		return nil, apperror.OnMiss(err, apperror.NewNotFound("user"))
	}

	// Validate tenant ownership - check if user has an identity in this tenant
	if !userHasTenantAccess(user, tenantID) {
		return nil, apperror.NewNotFound("user")
	}

	// Get updater user with tenant info
	updaterUser, err := s.userRepo.FindByUUID(ctx, updaterUserUUID, "UserIdentities.Tenant")
	if err != nil || updaterUser == nil {
		return nil, apperror.OnMiss(err, apperror.NewNotFoundWithReason("updater user not found"))
	}

	// Validate tenant access permissions
	if err := validateActorTenant(ctx, updaterUser, user.UserIdentities[0].Tenant); err != nil {
		return nil, err
	}
	if err := assertCanManageUser(ctx, s.userRepo, updaterUser, user, tenantID); err != nil {
		return nil, err
	}
	if err := refuseActivationWhileDeletionPending(user, status); err != nil {
		return nil, err
	}

	var updatedUser *User
	err = database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		if e := s.userRepo.SetStatus(txCtx, userUUID, status); e != nil {
			return e
		}
		// Disabling an account has to evict it, not just relabel it.
		if status != shared.StatusActive {
			s.notifyLogout(txCtx, user.UserID)
			if e := s.revokeLiveCredentials(txCtx, user.UserID, shared.SessionRevokeAdmin); e != nil {
				return e
			}
		}
		u, e := s.userRepo.FindByUUID(txCtx, userUUID, "UserIdentities.IdentityProvider", "UserIdentities.Tenant", "Roles")
		if e != nil {
			return e
		}
		updatedUser = u
		if s.eventService != nil {
			if _, emitErr := s.eventService.Emit(txCtx, event.NewIntegrationEvent(
				event.EventTypeUserStatusChanged, 1, tenantID,
			).SetActor(&updaterUser.UserID).
				SetSubject(&updatedUser.UserUUID, "user").
				SetChangedFields("status")); emitErr != nil {
				return emitErr
			}
		}
		s.recordUser(txCtx, tenantID, "user.set_status", userUUID, auditlog.Change{
			Before: map[string]any{auditKeyStatus: user.Status}, After: map[string]any{auditKeyStatus: status},
		})
		return nil
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "set user status failed")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	s.invalidateUserCache(ctx, updatedUser.UserIdentities)
	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:     tenantID,
		ActorUserID:  &updaterUser.UserID,
		TargetUserID: &updatedUser.UserID,
		IPAddress:    middleware.ClientIPFromContext(ctx),
		UserAgent:    ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:     authevent.AuthEventCategoryUser,
		EventType:    authevent.AuthEventTypeUserUpdated,
		Severity:     authevent.AuthEventSeverityInfo,
		Result:       authevent.AuthEventResultSuccess,
		Description:  ptr.Ptr(fmt.Sprintf("User status set to %s: %s", status, user.Username)),
	})
	return toUserServiceDataResult(updatedUser), nil
}

func (s *userService) VerifyEmail(ctx context.Context, userUUID uuid.UUID, tenantID int64, actorUserUUID uuid.UUID) (*UserServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "user.verifyEmail")
	defer span.End()
	span.SetAttributes(attribute.String("user.uuid", userUUID.String()), attribute.Int64("tenant.id", tenantID))

	// Check if target user exists and preload identities for tenant validation
	user, err := s.userRepo.FindByUUID(ctx, userUUID, "UserIdentities.Tenant")
	if err != nil || user == nil {
		return nil, apperror.OnMiss(err, apperror.NewNotFound("user"))
	}

	// Validate tenant ownership - check if user has an identity in this tenant
	if !userHasTenantAccess(user, tenantID) {
		return nil, apperror.NewNotFound("user")
	}

	if err := s.assertActorCanManageUser(ctx, actorUserUUID, user, tenantID); err != nil {
		return nil, err
	}

	var updatedUser *User
	err = database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		_, e := s.userRepo.UpdateByUUID(txCtx, userUUID, map[string]any{
			"is_email_verified": true,
			"email_verified_at": time.Now(),
			"phone":             gorm.Expr(shared.ClearUnverifiedPhoneSQL),
		})
		if e != nil {
			return e
		}
		u, e := s.userRepo.FindByUUID(txCtx, userUUID, "UserIdentities.IdentityProvider", "UserIdentities.Tenant", "Roles")
		if e != nil {
			return e
		}
		updatedUser = u
		s.recordUser(txCtx, tenantID, "user.verify_email", userUUID, auditlog.Change{After: map[string]any{auditKeyEmailVerified: true}})
		return nil
	})
	if err != nil {
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	s.invalidateUserCache(ctx, updatedUser.UserIdentities)

	return toUserServiceDataResult(updatedUser), nil
}

func (s *userService) VerifyPhone(ctx context.Context, userUUID uuid.UUID, tenantID int64, actorUserUUID uuid.UUID) (*UserServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "user.verifyPhone")
	defer span.End()
	span.SetAttributes(attribute.String("user.uuid", userUUID.String()), attribute.Int64("tenant.id", tenantID))

	// Check if target user exists and preload identities for tenant validation
	user, err := s.userRepo.FindByUUID(ctx, userUUID, "UserIdentities.Tenant")
	if err != nil || user == nil {
		return nil, apperror.OnMiss(err, apperror.NewNotFound("user"))
	}

	// Validate tenant ownership - check if user has an identity in this tenant
	if !userHasTenantAccess(user, tenantID) {
		return nil, apperror.NewNotFound("user")
	}

	if err := s.assertActorCanManageUser(ctx, actorUserUUID, user, tenantID); err != nil {
		return nil, err
	}

	var updatedUser *User
	err = database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		_, e := s.userRepo.UpdateByUUID(txCtx, userUUID, map[string]any{
			"is_phone_verified": true,
			"phone_verified_at": time.Now(),
		})
		if errors.Is(e, gorm.ErrDuplicatedKey) {
			return apperror.NewConflictWithCode("phone_in_use", "another account in this tenant already uses this phone number")
		}
		if e != nil {
			return e
		}
		u, e := s.userRepo.FindByUUID(txCtx, userUUID, "UserIdentities.IdentityProvider", "UserIdentities.Tenant", "Roles")
		if e != nil {
			return e
		}
		updatedUser = u
		s.recordUser(txCtx, tenantID, "user.verify_phone", userUUID, auditlog.Change{After: map[string]any{auditKeyPhoneVerified: true}})
		return nil
	})
	if err != nil {
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	s.invalidateUserCache(ctx, updatedUser.UserIdentities)

	return toUserServiceDataResult(updatedUser), nil
}

func (s *userService) CompleteAccount(ctx context.Context, userUUID uuid.UUID, tenantID int64) (*UserServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "user.completeAccount")
	defer span.End()
	span.SetAttributes(attribute.String("user.uuid", userUUID.String()), attribute.Int64("tenant.id", tenantID))

	// Check if target user exists and preload identities for tenant validation
	user, err := s.userRepo.FindByUUID(ctx, userUUID, "UserIdentities.Tenant")
	if err != nil || user == nil {
		return nil, apperror.OnMiss(err, apperror.NewNotFound("user"))
	}

	// Validate tenant ownership - check if user has an identity in this tenant
	if !userHasTenantAccess(user, tenantID) {
		return nil, apperror.NewNotFound("user")
	}

	_, err = s.userRepo.UpdateByUUID(ctx, userUUID, map[string]any{})
	if err != nil {
		return nil, err
	}

	// Fetch updated user with relationships
	updatedUser, err := s.userRepo.FindByUUID(ctx, userUUID, "UserIdentities.IdentityProvider", "UserIdentities.Tenant", "Roles")
	if err != nil {
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	s.invalidateUserCache(ctx, updatedUser.UserIdentities)

	return toUserServiceDataResult(updatedUser), nil
}

// assertNotLastSuperAdmin refuses removing the only active holder of the
// tenant's super-admin role, which would leave nobody able to administer it.
func (s *userService) assertNotLastSuperAdmin(user *User, tenantID int64) error {
	holds := false
	for _, r := range user.Roles {
		if r.Name == shared.RoleSuperAdmin && r.TenantID == tenantID {
			holds = true
			break
		}
	}
	if !holds {
		return nil
	}
	var others int64
	if err := s.db.Table("user_roles").
		Joins("JOIN roles ON roles.role_id = user_roles.role_id AND roles.deleted_at IS NULL").
		Joins("JOIN users ON users.user_id = user_roles.user_id AND users.deleted_at IS NULL AND users.status = ?", shared.StatusActive).
		Where("roles.name = ? AND roles.tenant_id = ? AND user_roles.user_id <> ?", shared.RoleSuperAdmin, tenantID, user.UserID).
		Count(&others).Error; err != nil {
		return apperror.NewInternal("check remaining super-admins", err)
	}
	if others == 0 {
		return apperror.NewValidation("cannot delete the last active super-admin of the tenant")
	}
	return nil
}

func (s *userService) DeleteByUUID(ctx context.Context, userUUID uuid.UUID, tenantID int64, deleterUserUUID uuid.UUID) (*UserServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "user.delete")
	defer span.End()
	span.SetAttributes(attribute.String("user.uuid", userUUID.String()), attribute.Int64("tenant.id", tenantID))

	// An admin removing their own access by accident is refused here, not only
	// hidden in the console. Self-service deletion is DELETE /account.
	if userUUID == deleterUserUUID {
		return nil, apperror.NewValidation("you cannot delete your own account here; use account settings to delete it")
	}

	// Check if target user exists
	user, err := s.userRepo.FindByUUID(ctx, userUUID, "UserIdentities.IdentityProvider", "UserIdentities.Tenant", "Roles")
	if err != nil || user == nil {
		return nil, apperror.OnMiss(err, apperror.NewNotFound("user"))
	}

	// Validate tenant ownership - check if user has an identity in this tenant
	if !userHasTenantAccess(user, tenantID) {
		return nil, apperror.NewNotFound("user")
	}

	// Get deleter user with tenant info
	deleterUser, err := s.userRepo.FindByUUID(ctx, deleterUserUUID, "UserIdentities.Tenant")
	if err != nil || deleterUser == nil {
		return nil, apperror.OnMiss(err, apperror.NewNotFoundWithReason("deleter user not found"))
	}

	// Validate tenant access permissions
	if err := validateActorTenant(ctx, deleterUser, user.UserIdentities[0].Tenant); err != nil {
		return nil, err
	}

	// Guard: cannot delete a user who is a tenant owner
	type ownershipCheck struct {
		TenantID int64
		IsSystem bool
	}
	var ownerships []ownershipCheck
	if err := s.db.Table("tenant_members").
		Select("tenant_members.tenant_id, tenants.is_system").
		Joins("JOIN tenants ON tenants.tenant_id = tenant_members.tenant_id").
		Where("tenant_members.user_id = ? AND tenant_members.role = ? AND tenant_members.deleted_at IS NULL",
			user.UserID, shared.TenantRoleOwner).
		Find(&ownerships).Error; err != nil {
		return nil, apperror.NewInternal("check tenant ownership", err)
	}
	for _, o := range ownerships {
		if o.IsSystem {
			return nil, apperror.NewValidation("cannot delete the owner of the system tenant")
		}
	}
	if len(ownerships) > 0 {
		return nil, apperror.NewValidation("cannot delete a user who is a tenant owner — remove their ownership first")
	}

	if err := s.assertNotLastSuperAdmin(user, tenantID); err != nil {
		return nil, err
	}

	// Invalidate cache before deletion (identities are removed below).
	s.invalidateUserCache(ctx, user.UserIdentities)

	err = database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		tx := database.Conn(txCtx, s.db)
		// First: the apps know the user by an identity that is deleted below (OAU-052).
		s.notifyLogout(txCtx, user.UserID)
		// The user row is SOFT-deleted (deleted_at) for audit/compliance
		// retention, but user_identities has no soft-delete and its (tenant, sub)
		// uniqueness is NOT partial. A lingering identity would therefore (a) still
		// resolve a federated re-login to the now-deleted user — the OAuth token
		// exchange then fails loading that user (500 / server_error) — and (b)
		// block re-provisioning under the same sub. So hard-delete the identities:
		// a deleted user's federated re-login then cleanly provisions a fresh
		// account (matching Keycloak's post-delete behaviour), while the user row
		// is retained for audit. Nothing references user_identity_id, so this is safe.
		if e := tx.Exec("DELETE FROM user_identities WHERE user_id = ?", user.UserID).Error; e != nil {
			return apperror.NewInternal("delete user identities", e)
		}
		// Revoke active sessions + refresh tokens so already-issued credentials stop
		// working immediately (Keycloak revokes on delete). The FK ON DELETE CASCADE
		// only fires on a HARD delete; this is a soft delete, so revoke explicitly.
		// (Access-token JWTs stay valid until they expire — short-lived — but every
		// session/refresh lookup for a deleted user fails regardless.)
		if e := s.sessions.EndSessions(txCtx, user.UserID, nil, shared.SessionRevokeUserDeleted); e != nil {
			return apperror.NewInternal("revoke user sessions", e)
		}
		if _, e := s.refreshTokens.RevokeByUserID(txCtx, user.UserID); e != nil {
			return apperror.NewInternal("revoke user refresh tokens", e)
		}
		if e := s.userRepo.DeleteByUUID(txCtx, userUUID); e != nil {
			return e
		}
		if s.eventService != nil {
			if _, emitErr := s.eventService.Emit(txCtx, event.NewIntegrationEvent(
				event.EventTypeUserDeleted, 1, tenantID,
			).SetActor(&deleterUser.UserID).SetSubject(&user.UserUUID, "user")); emitErr != nil {
				return emitErr
			}
		}
		s.recordUser(txCtx, tenantID, "user.delete", userUUID, auditlog.Change{Before: map[string]any{"id": userUUID.String()}})
		return nil
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "delete user failed")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:     tenantID,
		ActorUserID:  &deleterUser.UserID,
		TargetUserID: &user.UserID,
		IPAddress:    middleware.ClientIPFromContext(ctx),
		UserAgent:    ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:     authevent.AuthEventCategoryUser,
		EventType:    authevent.AuthEventTypeUserDeleted,
		Severity:     authevent.AuthEventSeverityWarn,
		Result:       authevent.AuthEventResultSuccess,
		Description:  ptr.Ptr(fmt.Sprintf("User deleted: %s", user.Username)),
	})
	return toUserServiceDataResult(user), nil
}

// Helper functions
func toUserServiceDataResult(user *User) *UserServiceDataResult {
	if user == nil {
		return nil
	}

	// Fullname is derived from Profile (DisplayName, or FirstName + LastName)
	// since users.fullname column was removed. computeFullname returns "" when
	// Profile isn't preloaded or has no name set.
	derivedFullname := computeFullname(user)
	if derivedFullname == "" {
		// Fall back to the transient in-memory value (e.g. just-created users
		// where Profile hasn't been refetched yet).
		derivedFullname = user.Fullname
	}
	result := &UserServiceDataResult{
		UserUUID:        user.UserUUID,
		Username:        user.Username,
		Fullname:        derivedFullname,
		Email:           user.Email,
		Phone:           user.Phone,
		IsEmailVerified: user.IsEmailVerified,
		IsPhoneVerified: user.IsPhoneVerified,
		Status:          user.Status,
		Metadata:        user.Metadata,
		LastLoginAt:     user.LastLoginAt,
		LoginCount:      user.LoginCount,
		EmailVerifiedAt: user.EmailVerifiedAt,
		PhoneVerifiedAt: user.PhoneVerifiedAt,
		ExternalID:      user.ExternalID,
		CreatedBy:       user.CreatedBy,
		UpdatedBy:       user.UpdatedBy,
		CreatedAt:       user.CreatedAt,
		UpdatedAt:       user.UpdatedAt,

		DeletionRequestedAt:  user.DeletionRequestedAt,
		DeletionScheduledFor: user.DeletionScheduledFor,
	}
	if user.DeletedAt.Valid {
		result.DeletedAt = &user.DeletedAt.Time
	}

	// Map Tenant if present - get from UserIdentities
	if len(user.UserIdentities) > 0 && user.UserIdentities[0].Tenant != nil {
		result.Tenant = toTenantServiceDataResult(user.UserIdentities[0].Tenant)
	}

	// Map UserIdentities if present
	if user.UserIdentities != nil {
		userIdentities := make([]UserIdentityServiceDataResult, len(user.UserIdentities))
		for i, ui := range user.UserIdentities {
			userIdentities[i] = UserIdentityServiceDataResult{
				UserIdentityUUID: ui.UserIdentityUUID,
				Provider:         ui.Provider,
				Sub:              ui.Sub,
				Metadata:         ui.Metadata,
				CreatedAt:        ui.CreatedAt,
				UpdatedAt:        ui.UpdatedAt,
			}
			// Populated when the caller preloaded UserIdentities.IdentityProvider.
			// The identity's owner is the provider — there is no client to report.
			if ui.IdentityProvider != nil {
				idpUUID := ui.IdentityProvider.IdentityProviderUUID
				userIdentities[i].IdentityProviderUUID = &idpUUID
				userIdentities[i].IdentityProviderName = ui.IdentityProvider.Name
			}
		}
		result.UserIdentities = &userIdentities
	}

	// Map Roles if present
	if user.Roles != nil {
		roles := make([]RoleServiceDataResult, len(user.Roles))
		for i, role := range user.Roles {
			roles[i] = *toRoleServiceDataResult(&role)
		}
		result.Roles = &roles
	}

	return result
}

// profileFullname renders a display name for a picker: the explicit display
// name when set, otherwise first + last. Empty when no profile was preloaded —
// the picker falls back to username/email rather than showing a blank row.
func profileFullname(p *Profile) string {
	if p == nil {
		return ""
	}
	if p.DisplayName != nil && strings.TrimSpace(*p.DisplayName) != "" {
		return *p.DisplayName
	}
	name := p.FirstName
	if p.LastName != nil && *p.LastName != "" {
		if name != "" {
			name += " "
		}
		name += *p.LastName
	}
	return name
}

func (s *userService) FindClientByIdentifier(ctx context.Context, identifier string) (*Client, error) {
	return s.clientRepo.FindByIdentifier(ctx, identifier)
}

// isAuthenticatable reports whether a resolved user may still act on a request.
//
// Deactivating, suspending, or un-completing an account only wrote users.status;
// nothing on the request path ever read it back, so an already-issued access
// token kept working until it expired and its refresh token kept minting new
// ones forever. Offboarding an employee was therefore advisory. Every login path
// already refuses a non-active user (authn service_login.go:328, service_sms_login.go:128,
// service_magic_link.go:130), so requiring "active" here only closes the window
// between the login that minted the token and the status change — it cannot lock
// out anyone who could otherwise have signed in.
//
// nil is treated as not authenticatable so a caller that forgets the nil check
// cannot accidentally admit a missing user.
func isAuthenticatable(user *User) bool {
	return user != nil && user.Status == shared.StatusActive
}

func (s *userService) CountByStatus(ctx context.Context, tenantID int64, status string) (int64, error) {
	return s.userRepo.CountByStatus(ctx, tenantID, status)
}
