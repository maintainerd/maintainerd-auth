package idp

import (
	"context"
	"fmt"

	"github.com/maintainerd/maintainerd-auth/internal/auditlog"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/event"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

// UnlinkIdentity removes one of the user's federated identities.
func (s *federationService) UnlinkIdentity(ctx context.Context, userID int64, identityUUIDStr string) error {
	tenantID, err := s.unlinkIdentity(ctx, userID, identityUUIDStr)
	if err != nil {
		return err
	}
	s.recordIdentity(ctx, tenantID, "federated_identity.unlink", identityUUIDStr,
		auditlog.Change{Before: map[string]any{"id": identityUUIDStr}})
	return nil
}

// unlinkIdentity returns the tenant of the identity it removed.
func (s *federationService) unlinkIdentity(ctx context.Context, userID int64, identityUUIDStr string) (int64, error) {
	ctx, span := tracer.Start(ctx, "federation.unlink_identity")
	defer span.End()
	span.SetAttributes(
		attribute.Int64("user.id", userID),
		attribute.String("identity.uuid", identityUUIDStr),
	)

	identities, err := s.userIdentityRepo.FindByUserID(ctx, userID)
	if err != nil {
		return 0, apperror.NewInternal("identity lookup failed", err)
	}

	var target *UserIdentity
	for i := range identities {
		if identities[i].UserIdentityUUID.String() == identityUUIDStr {
			target = &identities[i]
			break
		}
	}
	if target == nil {
		return 0, apperror.NewNotFound("identity")
	}
	isBuiltin, err := s.isSystemBuiltinIdentity(ctx, target)
	if err != nil {
		return 0, err
	}
	if isBuiltin {
		return 0, apperror.NewValidation("the built-in identity cannot be unlinked")
	}
	if err := s.refuseLastSignInMethod(ctx, userID, identities, target); err != nil {
		return 0, err
	}

	if err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		if e := s.userIdentityRepo.DeleteByID(txCtx, target.UserIdentityID); e != nil {
			return e
		}
		if s.eventService != nil {
			if _, emitErr := s.eventService.Emit(txCtx, event.NewIntegrationEvent(
				event.EventTypeIdentityUnlinked, 1, target.TenantID,
			).SetActor(&userID).SetSubject(&target.UserIdentityUUID, "identity")); emitErr != nil {
				return emitErr
			}
		}
		return nil
	}); err != nil {
		return 0, apperror.NewInternal("failed to unlink identity", err)
	}

	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:    target.TenantID,
		ActorUserID: &userID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthn,
		EventType:   authevent.AuthEventTypeTokenCreated,
		Severity:    authevent.AuthEventSeverityInfo,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr(fmt.Sprintf("unlinked external identity: %s", target.Provider)),
	})

	span.SetStatus(codes.Ok, "")
	return target.TenantID, nil
}

// errLastSignInMethod is what the identity app shows when self-service unlink
// would leave the account with no way to sign in.
const errLastSignInMethod = "this is your only way to sign in: set a password (use \"Forgot password\" on the sign-in page) or connect another account before disconnecting it"

// refuseLastSignInMethod keeps a self-service unlink from locking the user out
// (IDP-035). JIT users have no password, and the built-in identity carries no
// credential for them, so unlinking their only external identity left an
// account nobody could sign in to. Another external identity or a password is
// enough to proceed. Passkeys are MFA-only here, so they do not count.
func (s *federationService) refuseLastSignInMethod(ctx context.Context, userID int64, identities []UserIdentity, target *UserIdentity) error {
	for i := range identities {
		other := &identities[i]
		if other.UserIdentityID == target.UserIdentityID {
			continue
		}
		builtin, err := s.isSystemBuiltinIdentity(ctx, other)
		if err != nil {
			return err
		}
		if !builtin {
			return nil
		}
	}
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil || user == nil {
		return apperror.NewInternal("user lookup failed", err)
	}
	if user.Password != nil && *user.Password != "" {
		return nil
	}
	return apperror.NewValidation(errLastSignInMethod)
}

func (s *federationService) AdminUnlinkIdentity(ctx context.Context, tenantID int64, actorUserID int64, userUUID uuid.UUID, identityUUID string) error {
	ctx, span := tracer.Start(ctx, "federation.admin_unlink_identity")
	defer span.End()
	span.SetAttributes(
		attribute.Int64("tenant.id", tenantID),
		attribute.Int64("actor.user.id", actorUserID),
		attribute.String("user.uuid", userUUID.String()),
		attribute.String("identity.uuid", identityUUID),
	)

	// Resolve the target user, strictly scoped to the admin's tenant. A missing
	// or cross-tenant target is reported as NotFound so we never leak whether a
	// user exists in another tenant.
	target, err := s.userRepo.FindByUUID(ctx, userUUID)
	if err != nil {
		return apperror.NewInternal("user lookup failed", err)
	}
	if target == nil || target.TenantID != tenantID {
		return apperror.NewNotFound("user")
	}

	identities, err := s.userIdentityRepo.FindByUserID(ctx, target.UserID)
	if err != nil {
		return apperror.NewInternal("identity lookup failed", err)
	}

	var targetIdentity *UserIdentity
	for i := range identities {
		if identities[i].UserIdentityUUID.String() == identityUUID {
			targetIdentity = &identities[i]
			break
		}
	}
	if targetIdentity == nil {
		return apperror.NewNotFound("identity")
	}
	// Defense-in-depth: the identity itself must belong to the admin's tenant.
	if targetIdentity.TenantID != tenantID {
		return apperror.NewNotFound("identity")
	}
	isBuiltin, err := s.isSystemBuiltinIdentity(ctx, targetIdentity)
	if err != nil {
		return err
	}
	if isBuiltin {
		return apperror.NewValidation("the built-in identity cannot be unlinked")
	}

	if err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		if e := s.userIdentityRepo.DeleteByID(txCtx, targetIdentity.UserIdentityID); e != nil {
			return e
		}
		if s.eventService != nil {
			if _, emitErr := s.eventService.Emit(txCtx, event.NewIntegrationEvent(
				event.EventTypeIdentityUnlinked, 1, targetIdentity.TenantID,
			).SetActor(&actorUserID).SetSubject(&targetIdentity.UserIdentityUUID, "identity")); emitErr != nil {
				return emitErr
			}
		}
		return nil
	}); err != nil {
		return apperror.NewInternal("failed to unlink identity", err)
	}

	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:    tenantID,
		ActorUserID: &actorUserID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthn,
		EventType:   authevent.AuthEventTypeTokenCreated,
		Severity:    authevent.AuthEventSeverityInfo,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr(fmt.Sprintf("admin unlinked external identity %s from user %s", targetIdentity.Provider, target.UserUUID)),
	})

	span.SetStatus(codes.Ok, "")
	return nil
}
