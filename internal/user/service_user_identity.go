package user

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

func (s *userService) GetUserIdentities(ctx context.Context, userUUID uuid.UUID, tenantID int64, filter GetUserIdentitiesFilter) ([]UserIdentityServiceDataResult, int64, error) {
	ctx, span := tracer.Start(ctx, "user.getUserIdentities")
	defer span.End()
	span.SetAttributes(attribute.String("user.uuid", userUUID.String()))

	user, err := s.userRepo.FindByUUID(ctx, userUUID, "UserIdentities")
	if err != nil || user == nil {
		if err != nil {
			span.RecordError(err)
		}
		span.SetStatus(codes.Error, "user not found")
		return nil, 0, apperror.NewNotFound("user not found")
	}

	if !userHasTenantAccess(user, tenantID) {
		span.SetStatus(codes.Error, "user not found or access denied")
		return nil, 0, apperror.NewNotFoundWithReason("user not found or access denied")
	}

	filter.UserID = user.UserID
	result, err := s.userIdentityRepo.FindUserIdentitiesPaginated(ctx, filter)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "get user identities failed")
		return nil, 0, err
	}

	identities := make([]UserIdentityServiceDataResult, len(result.Data))

	// Resolve each identity's PROVIDER for display. This used to resolve the
	// client the identity was created under, which no longer exists — and was
	// never the right thing to show, since an identity is usable from every
	// client connected to its provider.
	idpIDs := make([]int64, 0, len(result.Data))
	seenIDP := make(map[int64]bool, len(result.Data))
	for _, identity := range result.Data {
		if identity.IdentityProviderID > 0 && !seenIDP[identity.IdentityProviderID] {
			seenIDP[identity.IdentityProviderID] = true
			idpIDs = append(idpIDs, identity.IdentityProviderID)
		}
	}
	idpMap := make(map[int64]*IdentityProvider, len(idpIDs))
	for _, id := range idpIDs {
		idp, err := s.identityProviderRepo.FindByID(ctx, id)
		if err != nil || idp == nil {
			continue
		}
		// Tenant check: never surface a provider from another tenant.
		if idp.TenantID != tenantID {
			continue
		}
		idpMap[id] = idp
	}

	for i, identity := range result.Data {
		var idpUUID *uuid.UUID
		var idpName string
		if idp := idpMap[identity.IdentityProviderID]; idp != nil {
			u := idp.IdentityProviderUUID
			idpUUID = &u
			idpName = idp.Name
		}
		identities[i] = UserIdentityServiceDataResult{
			UserIdentityUUID:     identity.UserIdentityUUID,
			Provider:             identity.Provider,
			Sub:                  identity.Sub,
			Metadata:             identity.Metadata,
			IdentityProviderUUID: idpUUID,
			IdentityProviderName: idpName,
			CreatedAt:            identity.CreatedAt,
			UpdatedAt:            identity.UpdatedAt,
		}
	}

	span.SetStatus(codes.Ok, "")
	return identities, result.Total, nil
}

// AdminLinkIdentity attaches an existing external identity to a user on behalf
// of an administrator.
//
// The admin surface could list and unlink identities but never link one, so the
// one case an operator is actually called about — a user who signed up again
// through a new IdP and now owns two accounts — had no remedy but asking the
// user to perform the self-service link themselves, which they often cannot do
// because they can no longer reach the original account.
//
// The safety properties are the ones the (tenant_id, sub) UNIQUE constraint
// implies but does not explain: a sub already linked anywhere in the tenant is
// refused rather than moved (silently re-pointing an identity would transfer a
// live login from one account to another), and the provider must be an active,
// non-deleted provider OF THIS TENANT, so this cannot be used to attach an
// identity from a provider the tenant does not own.
func (s *userService) AdminLinkIdentity(ctx context.Context, userUUID uuid.UUID, tenantID int64, providerUUID uuid.UUID, sub string, actorUserUUID uuid.UUID) (*UserIdentityServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "user.adminLinkIdentity")
	defer span.End()
	span.SetAttributes(attribute.String("user.uuid", userUUID.String()), attribute.Int64("tenant.id", tenantID))

	sub = strings.TrimSpace(sub)
	if sub == "" {
		return nil, apperror.NewValidation("sub is required")
	}

	user, err := s.userRepo.FindByUUID(ctx, userUUID, "UserIdentities.Tenant")
	if err != nil || user == nil {
		span.SetStatus(codes.Error, "user not found")
		return nil, apperror.NewNotFound("user not found")
	}
	if !userHasTenantAccess(user, tenantID) {
		span.SetStatus(codes.Error, "tenant access denied")
		return nil, apperror.NewNotFoundWithReason("user not found or access denied")
	}

	actor, err := s.userRepo.FindByUUID(ctx, actorUserUUID, "UserIdentities.Tenant")
	if err != nil || actor == nil {
		return nil, apperror.NewNotFoundWithReason("actor user not found")
	}
	if err := validateActorTenant(ctx, actor, user.UserIdentities[0].Tenant); err != nil {
		return nil, err
	}
	if err := assertCanManageUser(ctx, s.userRepo, actor, user, tenantID); err != nil {
		return nil, err
	}

	// Resolved here rather than through identityProviderRepo, whose interface
	// exposes no by-UUID lookup. deleted_at is filtered explicitly: the
	// projection in types.go declares no gorm.DeletedAt, so GORM applies no
	// soft-delete scope and a deleted provider would otherwise still resolve.
	// A cross-tenant or deleted provider is reported as missing rather than
	// forbidden so the endpoint cannot be used to probe other tenants' providers.
	var provider IdentityProvider
	pErr := s.db.WithContext(ctx).
		Where("identity_provider_uuid = ? AND tenant_id = ? AND deleted_at IS NULL", providerUUID, tenantID).
		First(&provider).Error
	if errors.Is(pErr, gorm.ErrRecordNotFound) {
		return nil, apperror.NewNotFound("identity provider not found")
	}
	if pErr != nil {
		span.RecordError(pErr)
		return nil, apperror.NewInternal("failed to resolve identity provider", pErr)
	}
	if provider.Status != shared.StatusActive {
		return nil, apperror.NewValidation("identity provider is not active")
	}

	// Matched on (tenant_id, sub) — the shape of the real uniqueness constraint
	// (migration 022) — and NOT on (tenant, provider, sub): the tenant is the OIDC
	// issuer, so a sub identifies one person per tenant regardless of which
	// provider slug it arrived under. Checking the narrower triple would let a
	// link through that the database then rejects, turning an operator mistake
	// into a 500 instead of a conflict.
	var existing UserIdentity
	eErr := s.db.WithContext(ctx).
		Where("tenant_id = ? AND sub = ?", tenantID, sub).
		First(&existing).Error
	switch {
	case eErr == nil && existing.UserID == user.UserID:
		return nil, apperror.NewConflict("this identity is already linked to this user")
	case eErr == nil:
		// Never silently re-point: moving a sub would transfer a live login from
		// one account to another without either being told.
		return nil, apperror.NewConflict("this identity is already linked to another user")
	case !errors.Is(eErr, gorm.ErrRecordNotFound):
		span.RecordError(eErr)
		// Fail CLOSED: an unreadable existing-link check is not "no existing link".
		return nil, apperror.NewInternal("failed to check existing identity links", eErr)
	}

	identity := &UserIdentity{
		TenantID:           tenantID,
		UserID:             user.UserID,
		IdentityProviderID: provider.IdentityProviderID,
		Provider:           provider.Provider,
		Sub:                sub,
		Metadata:           datatypes.JSON([]byte("{}")),
		ProvisioningSource: ptr.Ptr("admin_link"),
	}
	created, err := s.userIdentityRepo.Create(ctx, identity)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "link identity failed")
		return nil, apperror.NewInternal("failed to link identity", err)
	}

	// A new identity changes which subs resolve to this user, and the cached
	// user context is keyed on sub.
	s.invalidateUserCache(ctx, append(user.UserIdentities, *created))
	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:     tenantID,
		ActorUserID:  &actor.UserID,
		TargetUserID: &user.UserID,
		IPAddress:    middleware.ClientIPFromContext(ctx),
		UserAgent:    ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:     authevent.AuthEventCategoryUser,
		EventType:    authevent.AuthEventTypeUserUpdated,
		Severity:     authevent.AuthEventSeverityInfo,
		Result:       authevent.AuthEventResultSuccess,
		Description:  ptr.Ptr(fmt.Sprintf("Identity linked by an administrator: %s", provider.Name)),
	})
	email.SendSecurityNotice(ctx, s.db, tenantID, user.Email, email.NoticeIdentityLinked)

	span.SetStatus(codes.Ok, "")
	idpUUID := provider.IdentityProviderUUID
	return &UserIdentityServiceDataResult{
		UserIdentityUUID:     created.UserIdentityUUID,
		Provider:             created.Provider,
		Sub:                  created.Sub,
		Metadata:             created.Metadata,
		IdentityProviderUUID: &idpUUID,
		IdentityProviderName: provider.Name,
		CreatedAt:            created.CreatedAt,
		UpdatedAt:            created.UpdatedAt,
	}, nil
}

// FindBySubAndClientID resolves a *User from a JWT sub claim and client
// identifier. This satisfies the middleware.UserContextProvider interface so
// the middleware can be wired without a direct repository dependency.
func (s *userService) FindBySubAndClientID(ctx context.Context, sub string, clientID string) (*User, error) {
	ctx, span := tracer.Start(ctx, "user.findBySubAndClientID")
	defer span.End()
	span.SetAttributes(attribute.String("user.sub", sub), attribute.String("client.id", clientID))

	user, err := s.userRepo.FindBySubAndClientID(ctx, sub, clientID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "find user by sub and client id failed")
		return nil, err
	}
	// This is THE request-path status check: UserContextMiddleware turns a nil
	// user into 401. Every mutation that changes status also invalidates the
	// user-context cache, so a disabled user stops being served within one
	// request rather than at token expiry.
	if !isAuthenticatable(user) {
		span.SetStatus(codes.Ok, "user is not active")
		return nil, nil
	}
	span.SetStatus(codes.Ok, "")
	return user, nil
}

func (s *userService) FindByUserID(ctx context.Context, userID int64) (*User, error) {
	user, err := s.userRepo.FindByID(ctx, userID,
		"UserIdentities.Tenant",
		"UserIdentities.IdentityProvider",
		"UserRoles.Role.RolePermissions.Permission",
		"Profile",
	)
	if err != nil {
		return nil, err
	}
	// Same gate as FindBySubAndClientID: this feeds the multi-issuer middleware's
	// AuthContext, which is the second way a request reaches a handler. Leaving it
	// ungated would have let a suspended user keep working through federated
	// tokens after the first-party path started refusing them.
	if !isAuthenticatable(user) {
		return nil, nil
	}
	return user, nil
}
