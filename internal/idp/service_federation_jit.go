package idp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// resolveFederatedEmailVerified decides the email_verified flag for a
// JIT-provisioned federated user. A user authenticated by an external IdP should
// not be forced through maintainerd's OWN email-verification flow (that control
// is for password self-signup). The rule, matching Keycloak's "Trust Email" and
// Auth0's email_verified passthrough:
//   - The upstream explicitly sent email_verified → honor it verbatim (an
//     explicit false is respected, e.g. an unverified Auth0 database user).
//   - The upstream OMITTED email_verified (Entra, Okta do) → the email is
//     trusted only for ENTERPRISE providers, which are admin-configured
//     single-organization trust anchors. Social providers are NOT auto-trusted
//     on omission (anyone can hold such an account).
//   - SAML has no verification claim: HandleSAMLResponse sets the flag from the
//     provider's email_domains allow-list, and a SAML email that reaches here
//     without that answer is not trusted (IDP-010).
//   - Microsoft is never trusted on omission: any Entra tenant admin can set a
//     user's `email` to any address ("nOAuth"), and a common/organizations
//     authority admits every Entra tenant. Only Entra's own `xms_edov` (email
//     domain owner verified, read by extractMetadata) proves it.
//
// It sets the flag for brand-new accounts, and decides whether an email that
// collides with an existing account may be offered as an account link.
func resolveFederatedEmailVerified(idp *IdentityProvider, email string, meta IdentityMetadata) bool {
	if meta.EmailVerifiedPresent {
		return meta.EmailVerified
	}
	if email == "" || idp.Provider == shared.IDPProviderMicrosoft {
		return false
	}
	return idp.ProviderType == shared.IDPTypeEnterprise
}

// provisionUser creates a new User + default identity + external identity for
// a first-time external login. Runs inside the caller's transaction.
func (s *federationService) provisionUser(
	ctx context.Context,
	idp *IdentityProvider,
	externalSub string,
	email string,
	meta IdentityMetadata,
	clientID *int64,
) (*User, bool, error) {

	// Email-collision detection uses the upstream email to find a candidate
	// existing account. Every collision is surfaced (never merged): the broker
	// flow turns it into an account-link request that only the existing account
	// can confirm. That re-authentication proves ownership of the LOCAL account
	// only — not that the confirmer controls the upstream identity — and the
	// link URL works in any browser. So an upstream account that merely claims
	// the victim's address (unverified) could be planted on the victim by
	// sending them the link. A link is therefore offered only for an email the
	// upstream vouches for; otherwise the user must sign in and link from
	// account settings, which is bound to the browser that started it.
	var user *User
	var isNew bool
	if email != "" {
		existing, err := s.userRepo.FindByEmailAndTenantID(ctx, email, idp.TenantID)
		if err != nil {
			return nil, false, apperror.NewInternal("email lookup failed", err)
		}
		if existing != nil {
			if !resolveFederatedEmailVerified(idp, email, meta) {
				return nil, false, apperror.NewConflict("an account with this email already exists; sign in with it and link this provider from your account settings")
			}
			return nil, false, &errEmailCollision{
				tenantID:           idp.TenantID,
				existingUserID:     existing.UserID,
				identityProviderID: idp.IdentityProviderID,
				providerName:       idp.Provider,
				providerSub:        externalSub,
				providerEmail:      email,
				providerClaims:     func() []byte { b, _ := json.Marshal(meta); return b }(),
			}
		}
	}

	if user == nil {
		// The per-provider JIT toggle is enforced at the CREATE itself, not only
		// in (some) callers: the broker flow called provisionUser without any
		// gate, so disabling allow_jit_provisioning on a provider still let a
		// brand-new upstream user mint an account through browser login. The
		// email-collision path above is deliberately NOT gated — attaching an
		// identity to an EXISTING account (after re-authentication) is not
		// provisioning a new one.
		if !idp.AllowJITProvisioning {
			return nil, false, apperror.NewUnauthorized("user not found and JIT provisioning is disabled for this provider")
		}
		// Social/federated JIT provisioning creates a brand-new account, so the
		// tenant's registration policy applies here exactly as it does to
		// self-signup — otherwise these controls are trivially bypassed by
		// logging in through any enabled social IdP. Existing-user federated
		// LOGIN (handled above) is unaffected; only the CREATE is gated.
		regPolicy, err := secpolicy.LoadRegistrationPolicy(ctx, s.securitySettingRepo, idp.TenantID)
		if err != nil {
			return nil, false, err
		}
		if regPolicy != nil {
			// blocked_email_domains is a hard org policy ("this org will never
			// hold an identity at these domains") and must hold regardless of the
			// provisioning mechanism.
			if regPolicy.EmailDomainBlocked(email) {
				return nil, false, apperror.NewValidation("email domain is not permitted")
			}
			// A closed directory (self_registration_enabled=false) must not be
			// openable via social login. The allowlist is intentionally NOT
			// applied — it is a self-signup gate, whereas federated identity is a
			// separate, admin-configured trust path.
			if !regPolicy.SelfRegistrationEnabled {
				return nil, false, apperror.NewUnauthorized("registration is disabled for this tenant")
			}
		}

		// Create a new user from the external profile. Unlike user.User, this
		// package's User struct has no BeforeCreate hook and no column defaults,
		// so the NOT NULL columns (user_uuid, status, metadata) must be set here
		// explicitly — otherwise the insert writes a zero UUID / empty status /
		// NULL metadata and fails the metadata NOT NULL constraint. A user vouched
		// for by a configured, admin-enabled IdP is provisioned active.
		username, err := availableUsername(ctx, s.userRepo, deriveUsername(meta, email), idp.TenantID)
		if err != nil {
			return nil, false, err
		}
		newUser := &User{
			UserUUID:        uuid.New(),
			TenantID:        idp.TenantID,
			Email:           email,
			Username:        username,
			IsEmailVerified: resolveFederatedEmailVerified(idp, email, meta),
			Status:          shared.StatusActive,
			Metadata:        datatypes.JSON([]byte("{}")),
		}
		created, err := s.userRepo.Create(ctx, newUser)
		if err != nil || created == nil {
			// Defense in depth: the collision check above already routes an existing
			// email to the account-link flow, so reaching a uniqueness violation here
			// means a concurrent provision of the same email raced between that check
			// and this insert. Surface it as the same actionable collision rather
			// than an opaque "failed to provision user" — the caller turns it into an
			// account-link request / conflict, never a silent merge.
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				if email == "" {
					// No email, so the username index fired: a concurrent JIT took
					// the name. Never look up '' — it matched a stranger's account.
					return nil, false, apperror.NewConflict("could not allocate a username; try again")
				}
				existing, lookupErr := s.userRepo.FindByEmailAndTenantID(ctx, email, idp.TenantID)
				if lookupErr == nil && existing != nil && resolveFederatedEmailVerified(idp, email, meta) {
					return nil, false, &errEmailCollision{
						tenantID:           idp.TenantID,
						existingUserID:     existing.UserID,
						identityProviderID: idp.IdentityProviderID,
						providerName:       idp.Provider,
						providerSub:        externalSub,
						providerEmail:      email,
						providerClaims:     func() []byte { b, _ := json.Marshal(meta); return b }(),
					}
				}
				return nil, false, apperror.NewConflict("an account with this email already exists; sign in with it and link this provider from your account settings")
			}
			return nil, false, apperror.NewInternal("failed to provision user", err)
		}
		user = created
		isNew = true

		// Assign default role if available.
		if defaultRole, _ := s.findDefaultRole(ctx, s.roleRepo, idp.TenantID); defaultRole != nil {
			if err := database.Conn(ctx, s.db).Create(&UserRole{UserRoleUUID: uuid.New(), UserID: user.UserID, RoleID: defaultRole.RoleID}).Error; err != nil {
				return nil, false, apperror.NewInternal("failed to assign default role", err)
			}
		}
	}

	// Create the built-in (system maintainerd) identity if it doesn't exist yet.
	// This ensures our RBAC system always has a stable sub for the user. The
	// built-in identity is keyed to the tenant's system IdP — never the provider
	// string — so it stays distinct from any external "maintainerd" identity
	// federated in as an enterprise IdP.
	systemIDP, sysErr := s.idpRepo.FindSystemByTenantID(ctx, idp.TenantID)
	if sysErr != nil {
		return nil, false, apperror.NewInternal("system identity provider lookup failed", sysErr)
	}
	if systemIDP == nil {
		return nil, false, apperror.NewInternal("tenant has no system identity provider", nil)
	}
	defaultIdentity, err := s.userIdentityRepo.FindByUserIDAndIdentityProviderID(ctx, user.UserID, systemIDP.IdentityProviderID)
	if err != nil {
		return nil, false, apperror.NewInternal("default identity lookup failed", err)
	}
	if defaultIdentity == nil {
		systemIDPID := systemIDP.IdentityProviderID
		defIdentity := &UserIdentity{
			UserIdentityUUID:   uuid.New(),
			TenantID:           idp.TenantID,
			UserID:             user.UserID,
			IdentityProviderID: systemIDPID,
			Provider:           shared.ProviderMaintainerd,
			Sub:                uuid.New().String(),
			Metadata:           datatypes.JSON([]byte(`{}`)),
		}
		if _, err := s.userIdentityRepo.Create(ctx, defIdentity); err != nil {
			return nil, false, apperror.NewInternal("failed to create default identity", err)
		}
	}

	// Create the external identity.
	idpID := idp.IdentityProviderID
	metaJSON, _ := json.Marshal(meta)
	jitNow := time.Now()
	provisioningSource := "jit"
	extIdentity := &UserIdentity{
		UserIdentityUUID:   uuid.New(),
		TenantID:           idp.TenantID,
		UserID:             user.UserID,
		IdentityProviderID: idpID,
		Provider:           idp.Provider,
		Sub:                externalSub,
		Metadata:           datatypes.JSON(metaJSON),
		JITProvisionedAt:   &jitNow,
		ProvisioningSource: &provisioningSource,
	}
	existing, created, err := s.userIdentityRepo.CreateByTenantProviderSubIfAbsent(ctx, extIdentity)
	if err != nil {
		return nil, false, apperror.NewInternal("failed to create external identity", err)
	}
	if !created {
		// The insert was refused, so something already owns this subject. Never
		// fall through here: the user row was created moments ago and has no
		// external identity, so continuing would mint tokens for a half-built
		// account and do it again on every retry.
		switch {
		case existing == nil:
			return nil, false, apperror.NewInternal("external identity could not be resolved after a conflict", nil)
		case existing.IdentityProviderID != idpID:
			// A DIFFERENT provider in this tenant already issued this subject.
			// `sub` is unique per issuer (OIDC Core §2) and the tenant is the
			// issuer, so this is unresolvable without operator input — refuse
			// rather than guess which human the subject refers to.
			return nil, false, apperror.NewConflict(
				"this provider returned a subject that is already in use by another identity provider in this tenant")
		case existing.UserID != user.UserID:
			// Same provider, same subject, different user: a concurrent request
			// won the race. The caller re-resolves against the winning row.
			return nil, false, errIdentityCreatedConcurrently
		}
	}

	return user, isNew, nil
}

// resolveExistingUserIdentity is the fallback taken when the external identity
// was created concurrently. It resolves the user by the IdP that issued the
// external identity and its sub — never by the provider slug, which an external
// "maintainerd" IdP shares with every built-in identity. When
// useSystemIdentity is true the returned sub is that of the user's built-in
// system identity (resolved via the tenant's system IdP id); otherwise it is the
// external identity's own sub.
func (s *federationService) resolveExistingUserIdentity(ctx context.Context, idp *IdentityProvider, externalSub string, useSystemIdentity bool) (*User, string, error) {
	existing, err := s.userIdentityRepo.FindByIdentityProviderAndSub(ctx, idp.TenantID, idp.IdentityProviderID, externalSub)
	if err != nil {
		return nil, "", apperror.NewInternal("identity lookup failed", err)
	}
	if existing == nil {
		return nil, "", apperror.NewUnauthorized("unable to resolve provider identity")
	}
	user, err := s.userRepo.FindByID(ctx, existing.UserID)
	if err != nil || user == nil {
		return nil, "", apperror.NewInternal("user lookup failed", err)
	}
	if err := assertUserCanAuthenticate(user); err != nil {
		return nil, "", err
	}
	if !useSystemIdentity {
		return user, existing.Sub, nil
	}
	systemIDPID, err := s.systemIdentityProviderID(ctx, idp.TenantID)
	if err != nil {
		return nil, "", err
	}
	identity, err := s.userIdentityRepo.FindByUserIDAndIdentityProviderID(ctx, user.UserID, systemIDPID)
	if err != nil || identity == nil {
		return nil, "", apperror.NewInternal("identity resolution failed", err)
	}
	return user, identity.Sub, nil
}

// assertUserCanAuthenticate is the rule every first-party login path enforces
// (authn login and refresh): only an active account may sign in. Federation
// mints its own tokens and sessions, so it must apply the same rule before it
// touches the account — a suspended user must not get in through their IdP.
func assertUserCanAuthenticate(user *User) error {
	if user.Status != shared.StatusActive {
		return apperror.NewUnauthorized("account is not active")
	}
	return nil
}

// findDefaultRole mirrors the logic in registerService to locate the tenant's
// default role without requiring a separate repository method.
func (s *federationService) findDefaultRole(ctx context.Context, roleRepo RoleRepository, tenantID int64) (*Role, error) {
	isDefault := true
	result, err := roleRepo.FindPaginated(ctx, RoleRepositoryGetFilter{
		IsDefault: &isDefault,
		TenantID:  tenantID,
		Page:      1,
		Limit:     1,
	})
	if err == nil && len(result.Data) > 0 {
		return &result.Data[0], nil
	}
	return roleRepo.FindByNameAndTenantID(ctx, shared.RoleRegistered, tenantID)
}

// Username rule shared with registration and rename (authn
// validation_register.go): 3–50 chars of [A-Za-z0-9._-]. Above all no `@`:
// password login resolves the username column first, so a JIT user named
// "alice@corp.com" would capture Alice's email login (IDP-013).
const (
	minUsernameLen = 3
	maxUsernameLen = 50
)

// deriveUsername turns the upstream display name (or the email local part) into
// a username that obeys that rule. The upstream controls the input, so anything
// outside the allow-list is dropped, not trusted.
func deriveUsername(meta IdentityMetadata, email string) string {
	local, _, _ := strings.Cut(email, "@")
	for _, candidate := range []string{meta.Name, local} {
		if u := sanitizeUsername(candidate); len(u) >= minUsernameLen {
			return u
		}
	}
	return randomUsername()
}

func sanitizeUsername(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '.', r == '_', r == '-':
			b.WriteRune(r)
		case r == ' ':
			b.WriteRune('_')
		}
		if b.Len() == maxUsernameLen {
			break
		}
	}
	return b.String()
}

func randomUsername() string { return "user_" + uuid.New().String()[:8] }

// availableUsername returns base, or base with a short random suffix when it is
// taken, so two "John Smith"s can both be provisioned. Checked before the insert
// because a failed insert aborts the surrounding transaction.
func availableUsername(ctx context.Context, repo UserRepository, base string, tenantID int64) (string, error) {
	candidate := base
	for range 5 {
		taken, err := repo.FindByUsernameAndTenantID(ctx, candidate, tenantID)
		if err != nil {
			return "", apperror.NewInternal("username lookup failed", err)
		}
		if taken == nil {
			return candidate, nil
		}
		candidate = base[:min(len(base), maxUsernameLen-7)] + "_" + uuid.New().String()[:6]
	}
	return randomUsername(), nil
}
