package user

import (
	"context"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

// GetUserSessions returns the active sessions for a user (admin view). The user
// must belong to the requesting tenant.
func (s *userService) GetUserSessions(ctx context.Context, userUUID uuid.UUID, tenantID int64) ([]*SessionDataResult, error) {
	ctx, span := tracer.Start(ctx, "user.getUserSessions")
	defer span.End()
	span.SetAttributes(attribute.String("user.uuid", userUUID.String()))

	user, err := s.userRepo.FindByUUID(ctx, userUUID, "UserIdentities")
	if err != nil || user == nil {
		if err != nil {
			span.RecordError(err)
		}
		return nil, apperror.NewNotFound("user not found")
	}
	if !userHasTenantAccess(user, tenantID) {
		return nil, apperror.NewNotFoundWithReason("user not found or access denied")
	}

	tokens, err := s.userTokenRepo.FindActiveSessions(ctx, user.UserID)
	if err != nil {
		span.RecordError(err)
		return nil, err
	}

	sessions := make([]*SessionDataResult, len(tokens))
	for i := range tokens {
		t := tokens[i]
		sessions[i] = &SessionDataResult{
			SessionID:         t.UserTokenUUID.String(),
			IPAddress:         t.IPAddress,
			UserAgent:         t.UserAgent,
			LastUsedAt:        t.LastUsedAt,
			ExpiresAt:         t.ExpiresAt,
			AbsoluteExpiresAt: t.AbsoluteExpiresAt,
			CreatedAt:         t.CreatedAt,
		}
	}

	span.SetStatus(codes.Ok, "")
	return sessions, nil
}

// RevokeUserSession revokes a single active session for a user (admin action).
// The user must belong to the requesting tenant; revoke is idempotent.
func (s *userService) RevokeUserSession(ctx context.Context, userUUID uuid.UUID, tenantID int64, sessionUUID uuid.UUID) error {
	ctx, span := tracer.Start(ctx, "user.revokeUserSession")
	defer span.End()
	span.SetAttributes(attribute.String("user.uuid", userUUID.String()))

	user, err := s.userRepo.FindByUUID(ctx, userUUID, "UserIdentities")
	if err != nil || user == nil {
		if err != nil {
			span.RecordError(err)
		}
		return apperror.NewNotFound("user not found")
	}
	if !userHasTenantAccess(user, tenantID) {
		return apperror.NewNotFoundWithReason("user not found or access denied")
	}

	if err := s.userTokenRepo.RevokeSessionByUUID(ctx, user.UserID, sessionUUID); err != nil {
		span.RecordError(err)
		return err
	}

	span.SetStatus(codes.Ok, "")
	return nil
}

// RevokeAllUserSessions revokes every active session for a user (admin action —
// force global sign-out). The user must belong to the requesting tenant; the
// operation is idempotent.
func (s *userService) RevokeAllUserSessions(ctx context.Context, userUUID uuid.UUID, tenantID int64) error {
	ctx, span := tracer.Start(ctx, "user.revokeAllUserSessions")
	defer span.End()
	span.SetAttributes(attribute.String("user.uuid", userUUID.String()))

	user, err := s.userRepo.FindByUUID(ctx, userUUID, "UserIdentities")
	if err != nil || user == nil {
		if err != nil {
			span.RecordError(err)
		}
		return apperror.NewNotFound("user not found")
	}
	if !userHasTenantAccess(user, tenantID) {
		return apperror.NewNotFoundWithReason("user not found or access denied")
	}

	if err := s.userTokenRepo.RevokeAllSessionsByUserID(ctx, user.UserID); err != nil {
		span.RecordError(err)
		return err
	}

	span.SetStatus(codes.Ok, "")
	return nil
}
