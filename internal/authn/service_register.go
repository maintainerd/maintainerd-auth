package authn

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/logging"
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

// Context-aware: the HIBP breach check inside makes an outbound call, so it must
// join the request trace and honour the request's cancellation. The non-context
// wrapper hardcodes context.Background(), which detached the span and made the
// fail-open warning unattributable to a request.
var secValidatePasswordPolicy = security.ValidatePasswordPolicyWithContext
var secHashPassword = security.HashPassword
var secHashPasswordWithPolicy = security.HashPasswordWithPolicy

// A seam, so a test can prove the verifier is never reached when no provider is
// configured. security.VerifyCaptcha currently returns nil for an unset
// CAPTCHA_SECRET; that fail-open is scheduled for removal, and registration must
// not be the thing that discovers it. Only captchaProviderConfigured decides
// "no provider" here, so the removal is a no-op for this path.
var secVerifyCaptcha = security.VerifyCaptcha

// RegisterService is the registration surface actually mounted by the router
// (RegisterPublicRoute). The former internal variants — Register and
// RegisterInvite, mounted only by a RegisterRoute nothing ever called — are
// gone: they were unreachable line-for-line duplicates of these two that still
// had to be kept in sync, so a fix applied to the live path could silently miss
// the copy.
type RegisterService interface {
	RegisterPublic(ctx context.Context, username, fullname, password string, email, phone *string, clientID, tenantID *string, registrationFlowName string) (*RegisterResponseDTO, error)
	RegisterInvitePublic(ctx context.Context, username, password, clientID, tenantID, inviteToken string) (*RegisterResponseDTO, error)
}

type registerService struct {
	db                       *gorm.DB
	clientRepo               ClientRepository
	tenants                  TenantResolver
	userRepo                 UserRepository
	userRoleRepo             UserRoleRepository
	userTokenRepo            UserTokenRepository
	userIdentityRepo         UserIdentityRepository
	roleRepo                 RoleRepository
	inviteRepo               InviteRepository
	securitySettingRepo      secpolicy.SecuritySettingRepository // nil → use defaults
	passwordHistoryRepo      UserPasswordHistoryRepository       // nil → skip history
	registrationFlowRoleRepo RegistrationFlowRoleRepository
	emailVerificationSvc     EmailVerificationService
	consentRecorder          UserConsentRecorder
	// memberships makes an accepted tenant-membership invite a member of the
	// invite's tenant in the registration transaction (MTN-006).
	memberships TenantMembershipJoiner
	// sessionService creates the user_sessions row for a newly registered user.
	// Nil only in tests that never mint tokens.
	sessionService SessionService
	minter         AccessTokenMinter
	// mailer delivers the "you already have an account" notice; nil sends none.
	mailer *email.Mailer
}

func NewRegistrationService(
	db *gorm.DB,
	clientRepo ClientRepository,
	tenants TenantResolver,
	userRepo UserRepository,
	userRoleRepo UserRoleRepository,
	userTokenRepo UserTokenRepository,
	userIdentityRepo UserIdentityRepository,
	roleRepo RoleRepository,
	inviteRepo InviteRepository,
	securitySettingRepo secpolicy.SecuritySettingRepository,
	passwordHistoryRepo UserPasswordHistoryRepository,
	registrationFlowRoleRepo RegistrationFlowRoleRepository,
	minter AccessTokenMinter,
	opts ...RegisterServiceOption,
) RegisterService {
	s := &registerService{
		db:                       db,
		clientRepo:               clientRepo,
		tenants:                  tenants,
		userRepo:                 userRepo,
		userRoleRepo:             userRoleRepo,
		userTokenRepo:            userTokenRepo,
		userIdentityRepo:         userIdentityRepo,
		roleRepo:                 roleRepo,
		inviteRepo:               inviteRepo,
		securitySettingRepo:      securitySettingRepo,
		passwordHistoryRepo:      passwordHistoryRepo,
		registrationFlowRoleRepo: registrationFlowRoleRepo,
		minter:                   minter,
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

type RegisterServiceOption func(*registerService)

func WithEmailVerificationService(svc EmailVerificationService) RegisterServiceOption {
	return func(s *registerService) { s.emailVerificationSvc = svc }
}

func WithConsentRecorder(r UserConsentRecorder) RegisterServiceOption {
	return func(s *registerService) { s.consentRecorder = r }
}

// WithTenantMembershipJoiner lets an accepted membership invite join its
// tenant (MTN-006).
func WithTenantMembershipJoiner(j TenantMembershipJoiner) RegisterServiceOption {
	return func(s *registerService) { s.memberships = j }
}

// WithRegisterSessionService gives registration the same session handling as
// login. Registration signs the user in, so it must create a session like every
// other authentication path — see generateTokenResponse.
func WithRegisterSessionService(svc SessionService) RegisterServiceOption {
	return func(s *registerService) { s.sessionService = svc }
}

// Helper function to find the system default registration role for a tenant.
func (s *registerService) findDefaultRole(ctx context.Context, roleRepo RoleRepository, tenantID int64) (*Role, error) {
	// Registration always assigns the system "registered" role. The fallback to
	// an is_default role keeps legacy/unseeded tenants from blocking signup.
	role, err := roleRepo.FindByNameAndTenantID(ctx, shared.RoleRegistered, tenantID)
	if err != nil {
		return nil, err
	}
	if role != nil {
		return role, nil
	}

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

	return nil, apperror.NewValidation("registered role not found for tenant")
}

// captchaProviderConfigured reports whether this deployment has a CAPTCHA
// verifier wired up, from the secret the verifier itself uses (it used to read
// the environment only, which missed a secret loaded through SECRET_PROVIDER).
// It is a variable so a test can pin the "no provider" shape regardless of
// what the ambient configuration holds.
var captchaProviderConfigured = security.CaptchaConfigured

// warnedCaptchaUnenforceableTenants keeps the "policy asks for CAPTCHA,
// deployment has no provider" notice to one line per tenant per process. It is a
// standing misconfiguration, not a per-request event, so logging it on every
// signup would bury real signal under duplicates — but a single process-wide
// sync.Once would hide every tenant after the first, and this warning is the
// only signal an operator gets that a tenant's CAPTCHA policy is not being
// applied.
var warnedCaptchaUnenforceableTenants sync.Map

func warnCaptchaUnenforceable(ctx context.Context, tenantID int64) {
	if _, alreadyWarned := warnedCaptchaUnenforceableTenants.LoadOrStore(tenantID, struct{}{}); alreadyWarned {
		return
	}
	slog.WarnContext(ctx, "captcha_on_signup is enabled but no CAPTCHA provider is configured; the signup CAPTCHA check is NOT enforced",
		"tenant_id", tenantID)
}

func enforceRegistrationAbuseControls(ctx context.Context, tenantID int64, regPolicy *secpolicy.RegistrationPolicy) error {
	if regPolicy == nil {
		return nil
	}
	if regPolicy.CaptchaOnSignup {
		// The tenant flag alone does not enforce: a CAPTCHA provider must also be
		// configured for this deployment. CAPTCHA is deferred and has no
		// client-side half — no first-party signup form emits a captcha_token —
		// so the flag can be on for a tenant whose deployment has no verifier at
		// all. Denying there would reject 100% of self-service registration on a
		// control that could never have been satisfied, and tenants already carry
		// a persisted captcha_on_signup=true that lowering the seeded default does
		// not clear (migrations are create-only, so nothing backfills the rows).
		// This is the single deliberate non-denial in this function, and it is
		// logged per tenant rather than swallowed; the moment a verifier exists
		// the branch below denies on anything short of a provider pass.
		if !captchaProviderConfigured() {
			warnCaptchaUnenforceable(ctx, tenantID)
		} else {
			// With a provider configured the check is strict: a missing token, a
			// provider rejection, and a provider/network error all mean "not
			// proven human" and all reject.
			captchaToken := registrationCaptchaTokenFromContext(ctx)
			clientIP := middleware.ClientIPFromContext(ctx)
			if err := secVerifyCaptcha(ctx, captchaToken, clientIP); err != nil {
				slog.WarnContext(ctx, "registration rejected: signup CAPTCHA not verified", "tenant_id", tenantID, "error", err)
				return apperror.NewValidation("captcha verification failed")
			}
		}
	}
	if regPolicy.RegistrationRateLimitPerIPPerHour > 0 {
		clientIP := middleware.ClientIPFromContext(ctx)
		if err := security.CheckRegistrationRateLimit(ctx, tenantID, clientIP, regPolicy.RegistrationRateLimitPerIPPerHour); err != nil {
			return apperror.NewValidation("registration rate limit exceeded")
		}
	}
	return nil
}

func enforceIdentityProviderRegistrationGate(client *Client) error {
	if client == nil || client.ConnectedProviders == nil {
		return nil
	}
	for _, connection := range *client.ConnectedProviders {
		provider := connection.IdentityProvider
		if !connection.Enabled || provider == nil || (!provider.IsSystem && provider.ProviderType != shared.IDPTypeSystem) {
			continue
		}
		if provider.Status != shared.StatusActive || !provider.AllowRegistration {
			return apperror.NewForbidden("registration is disabled for this identity provider")
		}
		return nil
	}
	// A client without an in-house provider has no per-IdP registration gate.
	return nil
}

// registrationFlowByName resolves the flow named by a public registration link.
// This is the highest-privilege unauthenticated path in the service — the
// resolved flow decides which roles the new user is granted — so it is scoped by
// client AND tenant, and system flows are refused outright.
func (s *registerService) registrationFlowByName(ctx context.Context, clientID, tenantID int64, name string) (*RegistrationFlow, error) {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		return nil, nil
	}
	if s.registrationFlowRoleRepo == nil {
		return nil, apperror.NewInternal("registration flow repository is unavailable", nil)
	}
	// Tenant is part of the predicate, not an afterthought: matching the client
	// alone proves the flow exists, not that it belongs to the tenant this
	// request resolved to.
	flow, err := s.registrationFlowRoleRepo.FindByNameAndClientTenant(ctx, name, clientID, tenantID)
	if err != nil {
		return nil, apperror.NewInternal("failed to load registration flow", err)
	}
	if flow == nil || flow.TenantID != tenantID {
		return nil, apperror.NewNotFoundWithReason("registration flow not found for this client")
	}
	// System flows (e.g. owner onboarding, which grants super-admin) are
	// invite-only by construction: an invite binds its flow by internal id, so a
	// self-service link must never be able to redeem one. Reported as not-found
	// so the endpoint does not confirm that a system flow exists.
	if flow.IsSystem {
		return nil, apperror.NewNotFoundWithReason("registration flow not found for this client")
	}
	// Inactive is reported as not-found, identically to unknown/wrong-tenant/
	// system. Status is the operator's kill switch for a published link, so a
	// distinguishable "exists but disabled" response would let whoever holds a
	// leaked link poll until the switch is lifted — and would confirm which flow
	// names exist. /oauth/authorize already collapses these for the same reason.
	if flow.Status != shared.StatusActive {
		return nil, apperror.NewNotFoundWithReason("registration flow not found for this client")
	}
	return flow, nil
}

func (s *registerService) validateInviteRegistrationFlow(ctx context.Context, invite *Invite) (*RegistrationFlow, error) {
	if invite == nil || invite.RegistrationFlowID == nil {
		return nil, nil
	}
	if s.registrationFlowRoleRepo == nil {
		return nil, apperror.NewInternal("registration flow repository is unavailable", nil)
	}
	flow, err := s.registrationFlowRoleRepo.FindByID(ctx, *invite.RegistrationFlowID)
	if err != nil {
		return nil, apperror.NewInternal("failed to load invite registration flow", err)
	}
	if flow == nil || flow.TenantID != invite.TenantID {
		return nil, apperror.NewUnauthorized("invite registration flow is invalid")
	}
	if flow.Status != shared.StatusActive {
		return nil, apperror.NewUnauthorized("invite registration flow is inactive")
	}
	return flow, nil
}

func parseRequiredRegistrationFields(raw datatypes.JSON) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var fields []string
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, apperror.NewValidation("registration flow required_fields must be a JSON string array")
	}
	return fields, nil
}

func enforceRequiredRegistrationFields(flow *RegistrationFlow, fullname string, email, phone *string) error {
	if flow == nil {
		return nil
	}
	fields, err := parseRequiredRegistrationFields(flow.RequiredFields)
	if err != nil {
		return err
	}
	for _, field := range fields {
		switch strings.ToLower(strings.TrimSpace(field)) {
		case "", "username", "password":
			// Username and password are always required by RegisterRequestDTO.
		case "fullname":
			if strings.TrimSpace(fullname) == "" {
				return apperror.NewValidation("fullname is required by the registration flow")
			}
		case "email":
			if email == nil || strings.TrimSpace(*email) == "" {
				return apperror.NewValidation("email is required by the registration flow")
			}
		case "phone":
			if phone == nil || strings.TrimSpace(*phone) == "" {
				return apperror.NewValidation("phone is required by the registration flow")
			}
		default:
			return apperror.NewValidation("unsupported registration flow required field: " + field)
		}
	}
	return nil
}

func effectiveRegistrationPolicy(base *secpolicy.RegistrationPolicy, flow *RegistrationFlow) *secpolicy.RegistrationPolicy {
	effective := *base
	if flow != nil && flow.VerificationRequired {
		effective.RequireEmailVerification = true
	}
	return &effective
}

func (s *registerService) assignRegistrationFlowRoles(ctx context.Context, userRoleRepo UserRoleRepository, userID, defaultRoleID int64, flow *RegistrationFlow) error {
	if flow == nil || s.registrationFlowRoleRepo == nil {
		return nil
	}
	// Tenant comes from the flow itself, which the caller already verified against
	// the resolved client's tenant.
	roleIDs, err := s.grantableRoleIDs(ctx, flow)
	if err != nil {
		return err
	}
	for _, roleID := range roleIDs {
		if roleID == defaultRoleID {
			continue
		}
		existing, err := userRoleRepo.FindByUserIDAndRoleID(ctx, userID, roleID)
		if err != nil {
			return err
		}
		if existing != nil {
			continue
		}
		if _, err := userRoleRepo.Create(ctx, &UserRole{UserID: userID, RoleID: roleID}); err != nil {
			return err
		}
	}
	return nil
}

// grantableRoleIDs is the AUTHORITATIVE redeem-time gate on what a
// registration flow may grant: only the flow's roles that are same-tenant,
// active, non-system, not soft-deleted, and carry no management-plane
// permission.
//
// The cap is also applied when an admin attaches a role (idp
// assertRolesGrantable), but that is a time-of-check test: a role's
// permissions can change afterwards. This is the time-of-use test, so a role
// that later gained an administrative permission stops being granted. Both use
// shared.FirstElevatedPermission, so they cannot drift.
func (s *registerService) grantableRoleIDs(ctx context.Context, flow *RegistrationFlow) ([]int64, error) {
	flowRoleIDs, err := s.registrationFlowRoleRepo.FlowRoleIDs(ctx, flow.RegistrationFlowID)
	if err != nil {
		return nil, err
	}
	roles, err := s.registrationFlowRoleRepo.ActiveNonSystemRoles(ctx, flow.TenantID, flowRoleIDs)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(roles))
	for _, role := range roles {
		permNames, err := s.registrationFlowRoleRepo.PermissionNamesByRoleID(ctx, role.RoleID)
		if err != nil {
			return nil, err
		}
		if elevated := shared.FirstElevatedPermission(permNames); elevated != "" {
			// Refuse silently rather than failing the registration: the user did
			// nothing wrong, and a misconfigured flow must not become a signup
			// outage. The omission is recorded so it is diagnosable.
			slog.WarnContext(ctx, "registration flow role skipped: administrative permission",
				"registration_flow_id", flow.RegistrationFlowID,
				"role_id", role.RoleID,
				"role", role.Name,
				"permission", elevated)
			continue
		}
		ids = append(ids, role.RoleID)
	}
	return ids, nil
}

// RegisterPublic registers new users for public-facing applications.  clientID
// and tenantID are optional (pointer params).  When omitted the system client
// is used.  When clientID is set the tenant is derived from the client record
// (clients.identifier is globally unique); when only tenantID is set the
// is_system client under that tenant is selected.
// Used on port 8081 (public).
func (s *registerService) RegisterPublic(
	ctx context.Context,
	username,
	fullname,
	password string,
	email,
	phone *string,
	clientID,
	tenantID *string,
	registrationFlowName string,
) (*RegisterResponseDTO, error) {
	ctx, span := tracer.Start(ctx, "register.public")
	defer span.End()
	if clientID != nil {
		span.SetAttributes(attribute.String("client.id", *clientID))
	}
	if tenantID != nil {
		span.SetAttributes(attribute.String("tenant.id", *tenantID))
	}

	// Rate limiting check to prevent registration abuse. Usernames are unique only
	// within a tenant, so the budget is the client tenant's, as the pre-auth gates
	// resolved it (MTN-015).
	throttleIdentity := username
	if throttleIdentity == "" && email != nil {
		throttleIdentity = strings.ToLower(strings.TrimSpace(*email))
	}
	throttleKey := identifierThrottleKey(publicClientTenant(ctx, clientID), "register", throttleIdentity)
	if err := security.CheckRateLimit(ctx, throttleKey); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "register public failed")
		return nil, loginRateLimitError(err, nil)
	}

	var createdUser *User
	var Client *Client
	var userIdentitySub string
	var needEmailVerification bool
	var registrationFlow *RegistrationFlow
	// existingOwner is set when the email already has an account: the caller is
	// answered as for a new sign-up and the owner is told by mail (AUN-027).
	var existingOwner *User

	err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		var txErr error
		Client, txErr = resolvePublicClient(txCtx, s.tenants, s.clientRepo, clientID, tenantID)
		if txErr != nil {
			return txErr
		}
		if Client == nil ||
			Client.Status != shared.StatusActive {
			return apperror.NewValidation("invalid or inactive auth client")
		}

		tenantId := clientTenantID(Client)
		if tenantId == 0 {
			return apperror.NewValidation("auth client tenant could not be resolved")
		}

		// Enforce tenant registration policy (self-service path).
		regPolicy, txErr := secpolicy.LoadRegistrationPolicy(txCtx, s.securitySettingRepo, tenantId)
		if txErr != nil {
			return txErr
		}
		if !regPolicy.SelfRegistrationEnabled {
			return apperror.NewForbidden("self-registration is disabled for this tenant")
		}
		if !Client.AllowRegistration {
			return apperror.NewForbidden("self-registration is disabled for this client")
		}
		if err := enforceIdentityProviderRegistrationGate(Client); err != nil {
			return err
		}
		registrationFlow, txErr = s.registrationFlowByName(txCtx, Client.ClientID, tenantId, registrationFlowName)
		if txErr != nil {
			return txErr
		}
		if txErr = enforceRequiredRegistrationFields(registrationFlow, fullname, email, phone); txErr != nil {
			return txErr
		}
		regPolicy = effectiveRegistrationPolicy(regPolicy, registrationFlow)
		needEmailVerification = regPolicy.RequireEmailVerification
		if registrationFlow != nil && registrationFlow.VerificationRequired && (email == nil || strings.TrimSpace(*email) == "") {
			return apperror.NewValidation("email is required when signup verification is enabled")
		}
		if err := enforceRegistrationAbuseControls(txCtx, tenantId, regPolicy); err != nil {
			return err
		}
		if email != nil && *email != "" && !regPolicy.EmailDomainAllowed(*email) {
			return apperror.NewValidation("email domain is not permitted for registration")
		}
		if regPolicy.RequirePhoneVerification && (phone == nil || *phone == "") {
			return apperror.NewValidation("phone number is required for registration")
		}

		if username == "" {
			// The form identifies a person by email and asks for no username
			// (AUN-023): derive one that obeys the username rule and is free.
			if email == nil || strings.TrimSpace(*email) == "" {
				return apperror.NewValidation("username or email is required")
			}
			if username, txErr = s.availableUsername(txCtx, valid.UsernameFromEmail(*email), tenantId); txErr != nil {
				return txErr
			}
		} else if !strings.Contains(username, "@") {
			// The email check below covers one with an @; "taken" would tell who has an account (AUN-027).
			existingUser, txErr := s.userRepo.FindByUsernameAndTenantID(txCtx, username, tenantId)
			if txErr != nil {
				return txErr
			}
			if existingUser != nil {
				return apperror.NewConflict("username already taken")
			}
		}

		// Account enumeration (AUN-027, ASVS V2.2.3): an address that already has
		// an account is answered like a new one, and its owner is mailed instead.
		// The password is still checked and hashed below so the answer and its
		// timing do not tell the two apart.
		if email != nil && *email != "" {
			existingEmailUser, txErr := s.userRepo.FindByEmailAndTenantID(txCtx, *email, tenantId)
			if txErr != nil {
				return txErr
			}
			existingOwner = existingEmailUser
		}

		if phone != nil && *phone != "" {
			existingPhoneUser, txErr := s.userRepo.FindByPhoneAndTenantID(txCtx, *phone, tenantId)
			if txErr != nil {
				return txErr
			}
			if existingPhoneUser != nil {
				return apperror.NewConflict("registration could not be completed with the provided details")
			}
		}

		policy, txErr := secpolicy.LoadPasswordPolicy(txCtx, s.securitySettingRepo, tenantId)
		if txErr != nil {
			return txErr
		}
		if txErr = secValidatePasswordPolicy(txCtx, password, policy); txErr != nil {
			return apperror.NewValidation(txErr.Error())
		}

		hashed, txErr := secHashPasswordWithPolicy(txCtx, []byte(password), policy)
		if txErr != nil {
			return txErr
		}
		if existingOwner != nil {
			return nil // nothing is created for an address that has an account
		}

		now := time.Now()
		newUser := &User{
			TenantID: tenantId,
			Username: username,
			Fullname: fullname,
			Password: ptr.Ptr(string(hashed)),
			Status:   registrationInitialStatus(regPolicy, email),
			// email_verified reflects PROVEN control, never policy. A tenant that
			// auto-confirms or does not require verification still has an
			// unproven address, so this stays false until the address is actually
			// confirmed via the verification flow (OIDC Core §5.1). Account
			// activation is handled separately by registrationInitialStatus above.
			IsEmailVerified:   false,
			IsPhoneVerified:   false,
			PasswordChangedAt: &now,
		}

		if email != nil && *email != "" {
			newUser.Email = *email
		}

		if phone != nil && *phone != "" {
			newUser.Phone = *phone
		}

		createdUser, txErr = s.userRepo.Create(txCtx, newUser)
		if txErr != nil {
			return txErr
		}

		// Use the transaction-scoped repo: the base repo writes on a separate
		// connection where the user row is not yet committed, so the
		// user_password_history FK fails and the entry is lost. Returning the
		// error rolls the whole registration back rather than creating a user
		// whose first password is not in their reuse history.
		if s.passwordHistoryRepo != nil {
			if txErr = secpolicy.RecordPasswordHistory(txCtx, s.passwordHistoryRepo, createdUser.UserID, policy.HistoryCount, string(hashed)); txErr != nil {
				return apperror.NewInternal("failed to record password history", txErr)
			}
		}

		identityProviderID, idpErr := clientIdentityProviderID(Client)
		if idpErr != nil {
			return idpErr
		}
		userIdentity := &UserIdentity{
			TenantID:           tenantId,
			UserID:             createdUser.UserID,
			IdentityProviderID: identityProviderID,
			Provider:           shared.ProviderMaintainerd,
			Sub:                uuid.New().String(),
			Metadata:           datatypes.JSON([]byte(`{}`)),
		}

		_, txErr = s.userIdentityRepo.Create(txCtx, userIdentity)
		if txErr != nil {
			return txErr
		}
		userIdentitySub = userIdentity.Sub

		defaultRole, txErr := s.findDefaultRole(txCtx, s.roleRepo, tenantId)
		if txErr != nil {
			return txErr
		}

		userRole := &UserRole{
			UserID: createdUser.UserID,
			RoleID: defaultRole.RoleID,
		}
		_, txErr = s.userRoleRepo.Create(txCtx, userRole)
		if txErr != nil {
			return txErr
		}
		if txErr = s.assignRegistrationFlowRoles(txCtx, s.userRoleRepo, createdUser.UserID, defaultRole.RoleID, registrationFlow); txErr != nil {
			return txErr
		}
		if s.consentRecorder != nil {
			_ = s.consentRecorder.Record(txCtx, createdUser.UserID, tenantId, "terms_of_service", "1.0", middleware.ClientIPFromContext(txCtx), "")
		}

		return nil
	})

	if err != nil {
		security.RecordFailedAttempt(ctx, throttleKey)
		span.RecordError(err)
		span.SetStatus(codes.Error, "register public failed")
		return nil, err
	}
	security.ResetFailedAttempts(ctx, throttleKey)

	if existingOwner != nil {
		s.notifyExistingAccount(ctx, existingOwner)
		span.SetStatus(codes.Ok, "")
		return &RegisterResponseDTO{EmailVerificationRequired: true}, nil
	}

	if email != nil && *email != "" && needEmailVerification && s.emailVerificationSvc != nil {
		if _, err := s.emailVerificationSvc.SendVerificationEmail(ctx, *email, clientID, tenantID); err != nil {
			slog.WarnContext(ctx, "failed to send verification email during registration", "email", logging.Sanitize(*email), "error", err)
		}
	}

	span.SetStatus(codes.Ok, "")
	// An account the policy left pending may not authenticate (login refuses it
	// too), so it gets no session or tokens until the address is verified.
	if createdUser.Status == shared.StatusPending {
		return &RegisterResponseDTO{EmailVerificationRequired: true}, nil
	}
	return s.generateTokenResponse(ctx, userIdentitySub, createdUser, Client)
}

// RegisterInvitePublic registers new users via invite token for public-facing applications.
// clientID and tenantID identify the auth client (resolution priority: clientID > tenantID).
// When both are empty the system client is used.
// Used by external applications on port 8081.
func (s *registerService) RegisterInvitePublic(
	ctx context.Context,
	username,
	password,
	clientID,
	tenantID,
	inviteToken string,
) (*RegisterResponseDTO, error) {
	ctx, span := tracer.Start(ctx, "register.invitePublic")
	defer span.End()
	span.SetAttributes(attribute.String("client.id", clientID))

	var createdUser *User
	var Client, sessionClient *Client
	var userIdentitySub string

	// All database operations in transaction
	err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		tx := database.Conn(txCtx, s.db)

		var txErr error
		Client, txErr = resolvePublicClient(txCtx, s.tenants, s.clientRepo, stringPtrOrNil(clientID), stringPtrOrNil(tenantID))
		if txErr != nil {
			return txErr
		}
		if Client == nil ||
			Client.Status != shared.StatusActive {
			return apperror.NewValidation("invalid or inactive auth client")
		}

		tenantId := clientTenantID(Client)
		if tenantId == 0 {
			return apperror.NewValidation("auth client tenant could not be resolved")
		}

		// Validate invite token
		invite, txErr := s.inviteRepo.FindByTokenForUpdate(txCtx, inviteToken)
		if txErr != nil {
			return apperror.NewUnauthorized("invalid invite token")
		}
		if invite == nil {
			return apperror.NewNotFound("invite")
		}

		// Check invite status and expiration
		if invite.Status != shared.StatusPending {
			return apperror.NewUnauthorized("invite has already been used or is no longer valid")
		}
		if invite.ExpiresAt != nil && time.Now().After(*invite.ExpiresAt) {
			return apperror.NewUnauthorized("invite has expired")
		}
		if invite.TenantID == 0 || invite.TenantID != tenantId {
			return apperror.NewUnauthorized("invite does not belong to the auth client tenant")
		}
		inviteFlow, txErr := s.validateInviteRegistrationFlow(txCtx, invite)
		if txErr != nil {
			return txErr
		}
		// The link of a flow invite names the flow's client (its callback and
		// branding), usually a third-party app. The session this registration
		// opens belongs to the hosted login: a token minted for the app cannot
		// read the account, so the invitee would be bounced to the sign-in page
		// with an account and no session (C-INV-60).
		sessionClient = s.hostedSessionClient(txCtx, Client)

		if username == "" {
			// The invited email is the account's email; the form asks for no
			// username, so one is derived from it (AUN-023).
			if username, txErr = s.availableUsername(txCtx, valid.UsernameFromEmail(invite.InvitedEmail), tenantId); txErr != nil {
				return txErr
			}
		} else {
			// A bad username is the caller's to fix: never reach the database
			// check (chk_users_username_own_email) and answer 500.
			if err := valid.Username(username, invite.InvitedEmail); err != nil {
				return apperror.NewValidation(err.Error())
			}
			// Check if username already exists (scoped to the invite's tenant)
			existingUser, txErr := s.userRepo.FindByUsernameAndTenantID(txCtx, username, tenantId)
			if txErr != nil {
				return txErr
			}
			if existingUser != nil {
				return apperror.NewConflict("username already taken")
			}
		}

		// blocked_email_domains is a hard org policy and must hold even for
		// invites — an invite is an explicit grant that legitimately overrides the
		// self-signup allowlist and self_registration_enabled, but it must not be
		// able to provision an identity at a domain the tenant has hard-blocked.
		regPolicy, txErr := secpolicy.LoadRegistrationPolicy(txCtx, s.securitySettingRepo, tenantId)
		if txErr != nil {
			return txErr
		}
		if regPolicy.EmailDomainBlocked(invite.InvitedEmail) {
			return apperror.NewValidation("email domain is not permitted")
		}

		// Check if invited email already exists (scoped to the invite's tenant)
		existingEmailUser, txErr := s.userRepo.FindByEmailAndTenantID(txCtx, invite.InvitedEmail, tenantId)
		if txErr != nil {
			return txErr
		}
		if existingEmailUser != nil {
			return apperror.NewConflict("invited email already registered")
		}

		// Validate password against tenant policy
		policy, txErr := secpolicy.LoadPasswordPolicy(txCtx, s.securitySettingRepo, tenantId)
		if txErr != nil {
			return txErr
		}
		if txErr = secValidatePasswordPolicy(txCtx, password, policy); txErr != nil {
			return apperror.NewValidation(txErr.Error())
		}

		// Hash password
		hashed, txErr := secHashPasswordWithPolicy(txCtx, []byte(password), policy)
		if txErr != nil {
			return txErr
		}

		now := time.Now()
		// Create user
		newUser := &User{
			TenantID:          tenantId,
			Username:          username,
			Email:             invite.InvitedEmail, // Always use the invited email
			Password:          ptr.Ptr(string(hashed)),
			Status:            shared.StatusActive,
			IsEmailVerified:   true, // Auto-verify email for invited users
			PasswordChangedAt: &now,
		}

		createdUser, txErr = s.userRepo.Create(txCtx, newUser)
		if txErr != nil {
			return txErr
		}

		// Auto-enroll email OTP MFA — the invite link already proves email ownership.
		// Best-effort: if it fails (e.g. table not ready), registration still succeeds.
		_ = tx.Exec(
			`INSERT INTO user_mfa_emails (mfa_email_uuid, user_id, email, is_verified, verified_at, created_at, updated_at) VALUES (gen_random_uuid(), ?, ?, true, ?, ?, ?) ON CONFLICT (user_id) DO NOTHING`,
			createdUser.UserID, invite.InvitedEmail, now, now, now,
		).Error

		// Record password history
		// Use the transaction-scoped repo: the base repo writes on a separate
		// connection where the user row is not yet committed, so the
		// user_password_history FK fails and the entry is lost. Returning the
		// error rolls the whole registration back rather than creating a user
		// whose first password is not in their reuse history.
		if s.passwordHistoryRepo != nil {
			if txErr = secpolicy.RecordPasswordHistory(txCtx, s.passwordHistoryRepo, createdUser.UserID, policy.HistoryCount, string(hashed)); txErr != nil {
				return apperror.NewInternal("failed to record password history", txErr)
			}
		}

		// Create user identity
		identityProviderID, idpErr := clientIdentityProviderID(Client)
		if idpErr != nil {
			return idpErr
		}
		userIdentity := &UserIdentity{
			TenantID:           tenantId,
			UserID:             createdUser.UserID,
			IdentityProviderID: identityProviderID,
			Provider:           shared.ProviderMaintainerd,
			Sub:                uuid.New().String(),
			Metadata:           datatypes.JSON([]byte(`{}`)),
		}

		_, txErr = s.userIdentityRepo.Create(txCtx, userIdentity)
		if txErr != nil {
			return txErr
		}
		userIdentitySub = userIdentity.Sub

		// Get default role and assign it first
		defaultRole, txErr := s.findDefaultRole(txCtx, s.roleRepo, tenantId)
		if txErr != nil {
			return txErr
		}

		// Assign default role to user
		defaultUserRole := &UserRole{
			UserID: createdUser.UserID,
			RoleID: defaultRole.RoleID,
		}
		_, txErr = s.userRoleRepo.Create(txCtx, defaultUserRole)
		if txErr != nil {
			return txErr
		}

		if txErr = s.assignRegistrationFlowRoles(txCtx, s.userRoleRepo, createdUser.UserID, defaultRole.RoleID, inviteFlow); txErr != nil {
			return txErr
		}
		if s.consentRecorder != nil {
			_ = s.consentRecorder.Record(txCtx, createdUser.UserID, tenantId, "terms_of_service", "1.0", middleware.ClientIPFromContext(txCtx), "")
		}

		// A membership invite makes the new tenant-local account a member of
		// the invite's tenant, atomically with the account (MTN-006).
		if invite.MemberRole != nil && *invite.MemberRole != "" {
			if s.memberships == nil {
				return apperror.NewInternal("tenant membership invites are not available", nil)
			}
			if txErr = s.memberships.JoinByInvite(txCtx, tenantId, createdUser.UserID, *invite.MemberRole); txErr != nil {
				return txErr
			}
		}

		// Mark invite as used
		txErr = s.inviteRepo.MarkAsUsed(txCtx, invite.InviteUUID)
		if txErr != nil {
			return txErr
		}

		return nil // commit
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "register invite public failed")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	// Return token response
	return s.generateTokenResponse(ctx, userIdentitySub, createdUser, sessionClient)
}

func (s *registerService) generateTokenResponse(ctx context.Context, sub string, user *User, client *Client) (*RegisterResponseDTO, error) {
	policy := resolveEffectiveSessionPolicy(ctx, s.securitySettingRepo, client)
	tokenPolicy := resolveEffectiveTokenPolicy(ctx, s.securitySettingRepo, client)

	// Registration signs the user in, so it must create a session exactly like
	// login and SMS login do. It previously passed an empty session id and
	// created no user_sessions row at all, which quietly exempted every
	// registered user from the entire session layer: they never appeared in
	// /account/sessions, SessionValidationMiddleware skipped them (so no idle
	// timeout and no absolute lifetime), the concurrent-session limit did not
	// apply, and logout had no session to revoke. Their refresh token was also
	// unbound, so it survived every revocation control.
	var sessionID string
	if s.sessionService != nil {
		if err := enforceConcurrentLimitWithPolicy(ctx, s.sessionService, user.UserUUID, user.UserID, policy); err != nil {
			return nil, err
		}
		attrs := SessionAttributes{
			AMR:                []string{jwt.AMRPassword},
			ACR:                jwt.ACRLevel1,
			IdentityProviderID: connectedSystemIdentityProviderID(client),
		}
		if client != nil && client.ClientID > 0 {
			cid := client.ClientID
			attrs.ClientID = &cid
		}
		sess, err := createSessionWithPolicy(ctx, s.sessionService, user.UserID, clientTenantID(client), middleware.ClientIPFromContext(ctx), middleware.UserAgentFromContext(ctx), policy, attrs)
		if err != nil {
			return nil, err
		}
		sessionID = sess.UserSessionUUID.String()
	}

	authCtx := tokenAuthContextWithPolicy([]string{jwt.AMRPassword}, jwt.ACRLevel1, sessionID, policy, tokenPolicy)
	authCtx.Roles = s.userRepo
	accessToken, idToken, refreshToken, err := generateTokenSetWithAuthContext(ctx, s.minter, sub, user, client, authCtx)
	if err != nil {
		return nil, err
	}
	resp := buildRegisterTokenResponse(accessToken, idToken, refreshToken, time.Now().Unix())
	applyRegisterCookiePolicy(resp, policy)
	if policy.AccessTokenTTLSeconds > 0 {
		resp.ExpiresIn = int64(policy.AccessTokenTTLSeconds)
	}
	// Mirror login: the client needs the session id it was just given.
	if sessionID != "" {
		resp.SessionID = &sessionID
	}
	return resp, nil
}

func registrationInitialStatus(policy *secpolicy.RegistrationPolicy, email *string) string {
	emailValue := ""
	if email != nil {
		emailValue = *email
	}
	if policy != nil && policy.InitialUserStatus(emailValue) == shared.StatusPending {
		return shared.StatusPending
	}
	return shared.StatusActive
}
