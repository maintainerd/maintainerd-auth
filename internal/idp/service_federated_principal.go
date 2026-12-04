package idp

import (
	"context"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"gorm.io/gorm"
)

type PrincipalResolver interface {
	ResolvePrincipal(ctx context.Context, rawToken string, idp *IdentityProvider, audAllowed func(aud string) bool) (*FederatedPrincipal, error)
}

type FederatedPrincipal struct {
	UserID   int64
	UserUUID string
	TenantID int64
	Sub      string
	IsNew    bool
}

func (s *federationService) ResolvePrincipal(
	ctx context.Context,
	rawToken string,
	idp *IdentityProvider,
	audAllowed func(aud string) bool,
) (*FederatedPrincipal, error) {
	return s.resolveFederatedPrincipal(ctx, rawToken, idp, audAllowed, 0)
}

func (s *federationService) ResolveFederatedPrincipal(
	ctx context.Context,
	rawToken string,
	idp *IdentityProvider,
	audAllowed func(aud string) bool,
) (*FederatedPrincipal, error) {
	return s.resolveFederatedPrincipal(ctx, rawToken, idp, audAllowed, 0)
}

func (s *federationService) resolveFederatedPrincipal(
	ctx context.Context,
	rawToken string,
	idp *IdentityProvider,
	audAllowed func(aud string) bool,
	clientID int64,
) (*FederatedPrincipal, error) {
	claims, err := idpValidateOIDCToken(s, ctx, idp.IssuerOrEmpty(), idp.ProviderClientIDOrEmpty(), rawToken)
	if err == nil {
		err = checkMicrosoftTenantAllowed(idp, claims)
	}
	if err != nil {
		return nil, apperror.NewUnauthorized("external token validation failed")
	}

	externalSub := stringClaim(claims, "sub")
	if externalSub == "" {
		return nil, apperror.NewValidation("external token missing 'sub' claim")
	}

	if tokenUse, ok := claims["token_use"].(string); ok && tokenUse != "id" {
		return nil, apperror.NewUnauthorized("token_use must be 'id'")
	}

	// No allow-list is no trust, not "any audience" (TST-004 case 16).
	if audAllowed == nil || !validateAudience(claims, audAllowed) {
		return nil, apperror.NewUnauthorized("invalid token audience")
	}
	// OIDC Core §3.1.3.7: azp names the party the token was issued to. When
	// present it must be the upstream client or an allowed audience (IDP-029).
	if azp := stringClaim(claims, "azp"); azp != "" && azp != idp.ProviderClientIDOrEmpty() && (audAllowed == nil || !audAllowed(azp)) {
		return nil, apperror.NewUnauthorized("invalid token azp")
	}

	cfg, _ := buildOIDCConfig(idp)
	meta := extractMetadata(claims, cfg.AttributeMapping)
	email := meta.Email
	if email == "" {
		email = stringClaim(claims, "email")
	}

	var user *User
	var isNew bool
	var userSub string

	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txUserIdentityRepo := s.userIdentityRepo.WithTx(tx)
		txUserRepo := s.userRepo.WithTx(tx)

		existing, txErr := txUserIdentityRepo.FindByIdentityProviderAndSub(ctx, idp.TenantID, idp.IdentityProviderID, externalSub)
		if txErr != nil {
			return apperror.NewInternal("identity lookup failed", txErr)
		}
		if existing != nil {
			user, txErr = txUserRepo.FindByID(ctx, existing.UserID)
			if txErr != nil || user == nil {
				return apperror.NewInternal("user not found for existing identity", txErr)
			}
			if txErr = assertUserCanAuthenticate(user); txErr != nil {
				return txErr
			}
			// No metadata rewrite here: this runs on every API request, and the
			// interactive logins already refresh it (IDP-029).
		} else {
			// JIT enforcement lives once in provisionUser (collision-checked first),
			// so an existing account matched by email surfaces as a collision rather
			// than being blocked by a premature JIT check; provisionUser still
			// refuses a genuinely new principal when JIT is disabled.
			var provisionErr error
			user, isNew, provisionErr = s.provisionUser(ctx, tx, idp, externalSub, email, meta, &clientID)
			if provisionErr != nil {
				return provisionErr
			}
		}

		systemIDPID, sysErr := s.systemIdentityProviderID(ctx, idp.TenantID)
		if sysErr != nil {
			return sysErr
		}
		defaultIdentity, txErr := txUserIdentityRepo.FindByUserIDAndIdentityProviderID(ctx, user.UserID, systemIDPID)
		if txErr != nil {
			return apperror.NewInternal("default identity lookup failed", txErr)
		}
		if defaultIdentity == nil {
			return apperror.NewInternal("user has no default identity", nil)
		}
		userSub = defaultIdentity.Sub
		return nil
	})
	// A verified-email collision must be surfaced (never silently merged),
	// consistent with every other federation flow: provisionUser returns it and
	// handleEmailCollision turns it into an account-link request + conflict.
	if collisionErr := s.handleEmailCollision(ctx, err); collisionErr != nil {
		return nil, collisionErr
	}
	if err != nil {
		return nil, err
	}

	return &FederatedPrincipal{
		UserID:   user.UserID,
		UserUUID: user.UserUUID.String(),
		TenantID: idp.TenantID,
		Sub:      userSub,
		IsNew:    isNew,
	}, nil
}

func validateAudience(claims map[string]interface{}, audAllowed func(aud string) bool) bool {
	switch a := claims["aud"].(type) {
	case string:
		return a != "" && audAllowed(a)
	case []interface{}:
		for _, v := range a {
			if s, ok := v.(string); ok && s != "" && audAllowed(s) {
				return true
			}
		}
	}
	return false
}
