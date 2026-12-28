package user

import (
	"context"
	"html"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/codes"
)

// accountDeletionTemplate is the seeded email that confirms a scheduled
// self-service deletion and carries its cancel link (D1).
const accountDeletionTemplate = "user:account:deletion"

// accountDeletionReason is the reason recorded on the erasure request a
// self-service deletion files.
const accountDeletionReason = "Account deletion requested by the user"

// accountDeletionCancelPath is the identity-app page the cancel link opens.
const accountDeletionCancelPath = "/account/deletion/cancel"

// errDeletionCancelInvalid is the one answer to every failed public cancel:
// unknown, expired, spent or too-late tokens look the same (no oracle).
var errDeletionCancelInvalid = apperror.NewUnauthorized("invalid or expired cancellation link")

// refuseActivationWhileDeletionPending stops an admin status change from
// re-enabling an account whose erasure is still scheduled: it would be erased
// anyway. Cancelling the deletion is the one way back.
func refuseActivationWhileDeletionPending(user *User, status string) error {
	if status == shared.StatusActive && user.DeletionScheduledFor != nil {
		return apperror.NewConflict("a deletion is scheduled for this account; cancel it first")
	}
	return nil
}

// AccountDeletionResult says when the account is erased.
type AccountDeletionResult struct {
	ScheduledFor time.Time
	// Erased is true when the grace period was 0 and the erasure already ran.
	Erased bool
}

// DeleteAccount schedules the caller's account for erasure through the data
// erasure pipeline (D1). The current password proves the request; a
// password-less account relies on the route's recent-authentication gate. In
// one transaction the account is disabled, the deletion is recorded and every
// session, refresh token and consent grant is revoked. The user is then
// emailed a single-use cancel link that works until the erasure runs. With a
// grace period of 0 the erasure runs now.
func (s *accountService) DeleteAccount(ctx context.Context, userID int64, currentPassword string) (*AccountDeletionResult, error) {
	ctx, span := tracer.Start(ctx, "account.deleteAccount")
	defer span.End()

	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil || user == nil {
		return nil, apperror.OnMiss(err, apperror.NewNotFound("user"))
	}
	if user.Password != nil && !security.ComparePassword([]byte(*user.Password), []byte(currentPassword)) {
		return nil, apperror.NewUnauthorizedWithCode(apperror.CodeInvalidPassword, "invalid current password")
	}
	// A tenant without its owner has nobody who can hand it on (IDP-054).
	owner, err := s.userRepo.IsTenantOwner(ctx, userID, user.TenantID)
	if err != nil {
		return nil, apperror.NewInternal("could not resolve tenant ownership", err)
	}
	if owner {
		return nil, apperror.NewConflict("You are the owner of this organization. Transfer the ownership to another member before you delete your account.")
	}
	if s.anonymizer == nil || s.erasureRepo == nil || s.db == nil {
		return nil, apperror.NewInternal("account deletion is unavailable", nil)
	}

	grace, err := s.DeletionGraceDays(ctx, user.TenantID)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	scheduledFor := now.AddDate(0, 0, grace)
	cancelToken := ""
	if grace > 0 {
		if cancelToken, err = crypto.GenerateRandomString(32); err != nil {
			return nil, apperror.NewInternal("failed to create cancellation link", err)
		}
	}

	var request *DataErasureRequest
	err = database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		tx := database.Conn(txCtx, s.db)
		active, e := s.erasureRepo.FindActiveByUserID(txCtx, userID)
		if e != nil {
			return e
		}
		if active != nil {
			return apperror.NewConflict("an erasure of this account is already scheduled")
		}
		pending := &DataErasureRequest{
			TenantID:          user.TenantID,
			UserID:            userID,
			RequestedByUserID: &userID,
			Status:            "pending",
			Reason:            accountDeletionReason,
			ScheduledAt:       scheduledFor,
		}
		if grace == 0 {
			// Claimed here and erased right after commit, so the worker leaves it.
			pending.Status, pending.StartedAt = "in_progress", &now
		}
		if request, e = s.erasureRepo.Create(txCtx, pending); e != nil {
			return e
		}
		if _, e = s.userRepo.UpdateByID(txCtx, userID, map[string]any{
			"status":                 shared.StatusInactive,
			"deletion_requested_at":  now,
			"deletion_scheduled_for": scheduledFor,
		}); e != nil {
			return e
		}
		if s.sessionRepo != nil {
			if e = s.sessionRepo.RevokeAllByUserID(txCtx, userID, shared.SessionRevokeUserDeleted); e != nil {
				return e
			}
		}
		if s.refreshRevoker != nil {
			if _, e = s.refreshRevoker.RevokeByUserID(txCtx, userID); e != nil {
				return e
			}
		}
		// The user must consent again to every app if the deletion is cancelled.
		if e = tx.Exec("DELETE FROM oauth_consent_grants WHERE user_id = ?", userID).Error; e != nil {
			return e
		}
		if grace > 0 {
			if _, e = s.userTokenRepo.Create(txCtx, &UserToken{
				UserID:    userID,
				TokenType: shared.TokenTypeAccountDeletionCancel,
				Token:     crypto.HashAuthorizationCode(cancelToken),
				ExpiresAt: &scheduledFor,
			}); e != nil {
				return e
			}
		}
		s.recordSelf(txCtx, "account.delete", map[string]any{"deletion_scheduled_for": scheduledFor, "immediate": grace == 0})
		return nil
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "deletion request failed")
		return nil, err
	}
	s.invalidateUserContext(ctx, userID)
	s.logDeletionEvent(ctx, user, authevent.AuthEventTypeUserDeletionRequested, authevent.AuthEventSeverityWarn,
		"Account deletion requested; scheduled for "+scheduledFor.UTC().Format(time.RFC3339))

	if grace > 0 {
		s.sendDeletionScheduledEmail(ctx, user, cancelToken, scheduledFor)
		span.SetStatus(codes.Ok, "")
		return &AccountDeletionResult{ScheduledFor: scheduledFor}, nil
	}

	if e := s.anonymizer.AnonymizeUser(ctx, userID); e != nil {
		// The account is already disabled; back to pending so the worker retries.
		slog.ErrorContext(ctx, "account deletion: immediate erasure failed", "user_id", userID, "error", e)
		if re := s.erasureRepo.MarkPending(ctx, request.DataErasureRequestID); re != nil {
			slog.WarnContext(ctx, "account deletion: revert to pending failed", "request_id", request.DataErasureRequestID, "error", re)
		}
		span.SetStatus(codes.Ok, "erasure deferred to the worker")
		return &AccountDeletionResult{ScheduledFor: scheduledFor}, nil
	}
	if e := s.erasureRepo.MarkCompleted(ctx, request.DataErasureRequestID, time.Now()); e != nil {
		slog.WarnContext(ctx, "account deletion: mark completed failed", "request_id", request.DataErasureRequestID, "error", e)
	}
	s.logDeletionEvent(ctx, user, authevent.AuthEventTypeUserErased, authevent.AuthEventSeverityWarn, "Account erased")
	span.SetStatus(codes.Ok, "")
	return &AccountDeletionResult{ScheduledFor: scheduledFor, Erased: true}, nil
}

// DeletionGraceDays implements AccountService.
func (s *accountService) DeletionGraceDays(ctx context.Context, tenantID int64) (int, error) {
	policy, err := secpolicy.LoadRegistrationPolicy(ctx, s.securitySettingRepo, tenantID)
	if err != nil {
		return 0, err
	}
	return policy.AccountDeletionGraceDays, nil
}

// CancelAccountDeletion spends an emailed cancel token and restores the
// account. Every failure answers the same generic error.
func (s *accountService) CancelAccountDeletion(ctx context.Context, token string) error {
	ctx, span := tracer.Start(ctx, "account.cancelDeletion")
	defer span.End()

	token = strings.TrimSpace(token)
	if token == "" || s.db == nil || s.erasureRepo == nil {
		return errDeletionCancelInvalid
	}
	var userID int64
	err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		live, e := s.userTokenRepo.FindLiveByToken(txCtx, shared.TokenTypeAccountDeletionCancel, crypto.HashAuthorizationCode(token))
		if e != nil {
			return e
		}
		if live == nil {
			return errDeletionCancelInvalid
		}
		spent, e := s.userTokenRepo.ConsumeByUUID(txCtx, live.UserTokenUUID)
		if e != nil {
			return e
		}
		if !spent {
			return errDeletionCancelInvalid
		}
		userID = live.UserID
		user, e := s.userRepo.FindByID(txCtx, userID)
		if e != nil || user == nil {
			return errDeletionCancelInvalid
		}
		return s.cancelPendingDeletion(txCtx, user)
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "cancel failed")
		return err
	}
	s.afterDeletionCancelled(ctx, userID, nil)
	span.SetStatus(codes.Ok, "")
	return nil
}

// CancelAccountDeletionByAdmin cancels a user's pending deletion on behalf of
// an administrator who may manage that user.
func (s *accountService) CancelAccountDeletionByAdmin(ctx context.Context, userUUID uuid.UUID, tenantID, actorUserID int64) error {
	ctx, span := tracer.Start(ctx, "account.cancelDeletionByAdmin")
	defer span.End()

	target, err := s.userRepo.FindByUUID(ctx, userUUID)
	if err != nil || target == nil || target.TenantID != tenantID {
		return apperror.OnMiss(err, apperror.NewNotFound("user"))
	}
	actor, err := s.userRepo.FindByID(ctx, actorUserID)
	if err != nil || actor == nil {
		return apperror.OnMiss(err, apperror.NewUnauthorized("unauthorized"))
	}
	if err := assertCanManageUser(ctx, s.userRepo, actor, target, tenantID); err != nil {
		return err
	}
	if target.DeletionScheduledFor == nil || s.db == nil || s.erasureRepo == nil {
		return apperror.NewNotFound("pending account deletion")
	}
	err = database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		if e := s.cancelPendingDeletion(txCtx, target); e != nil {
			return e
		}
		// The emailed link is spent with the deletion it would cancel.
		if e := s.userTokenRepo.RevokeAllByUserID(txCtx, target.UserID); e != nil {
			return e
		}
		s.audit.Record(txCtx, auditlog.Event{
			TenantID: tenantID, Action: "user.deletion_cancel", ResourceType: "user",
			ResourceID: userUUID.String(), ResourceUUID: &userUUID,
			Change: auditlog.Change{After: map[string]any{"deletion": "cancelled"}},
		})
		return nil
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "cancel failed")
		return err
	}
	s.afterDeletionCancelled(ctx, target.UserID, &actorUserID)
	span.SetStatus(codes.Ok, "")
	return nil
}

// cancelPendingDeletion cancels the erasure request and re-enables the
// account in the transaction ctx carries. A request the worker already claimed
// cannot be cancelled.
func (s *accountService) cancelPendingDeletion(ctx context.Context, user *User) error {
	cancelled, err := s.erasureRepo.CancelPendingByUserID(ctx, user.TenantID, user.UserID)
	if err != nil {
		return err
	}
	if cancelled == 0 {
		return apperror.NewConflict("the account deletion can no longer be cancelled")
	}
	_, err = s.userRepo.UpdateByID(ctx, user.UserID, map[string]any{
		"status":                 shared.StatusActive,
		"deletion_requested_at":  nil,
		"deletion_scheduled_for": nil,
	})
	return err
}

func (s *accountService) afterDeletionCancelled(ctx context.Context, userID int64, adminID *int64) {
	s.invalidateUserContext(ctx, userID)
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil || user == nil {
		return
	}
	description := "Account deletion cancelled by the user"
	if adminID != nil {
		description = "Account deletion cancelled by an administrator"
	}
	s.logDeletionEventAs(ctx, user, adminID, authevent.AuthEventTypeUserDeletionCancelled, authevent.AuthEventSeverityInfo, description)
}

func (s *accountService) logDeletionEvent(ctx context.Context, user *User, eventType, severity, description string) {
	s.logDeletionEventAs(ctx, user, nil, eventType, severity, description)
}

// logDeletionEventAs writes the D9 auth event for a deletion step. actorID is
// the administrator for an admin action; nil means the user acted.
func (s *accountService) logDeletionEventAs(ctx context.Context, user *User, actorID *int64, eventType, severity, description string) {
	if s.authEventService == nil {
		return
	}
	target := user.UserID
	actor := &target
	if actorID != nil {
		actor = actorID
	}
	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:     user.TenantID,
		ActorUserID:  actor,
		TargetUserID: &target,
		IPAddress:    middleware.ClientIPFromContext(ctx),
		UserAgent:    ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:     authevent.AuthEventCategoryUser,
		EventType:    eventType,
		Severity:     severity,
		Result:       authevent.AuthEventResultSuccess,
		Description:  ptr.Ptr(description),
	})
}

// accountDeletionCancelURL is the identity-app link that cancels a deletion.
func accountDeletionCancelURL(tenantName string, isSystem bool, token string) string {
	return shared.FrontendURL(shared.FrontendSurfaceIdentity, tenantName, isSystem, accountDeletionCancelPath) +
		"?token=" + url.QueryEscape(token)
}

// sendDeletionScheduledEmail tells the user when the account is erased and how
// to cancel. Best effort: a mail outage never undoes the request.
func (s *accountService) sendDeletionScheduledEmail(ctx context.Context, user *User, token string, scheduledFor time.Time) {
	to := strings.TrimSpace(user.Email)
	if to == "" {
		return
	}
	var tenant Tenant
	if err := s.db.WithContext(ctx).Select("name", "is_system").Where("tenant_id = ?", user.TenantID).Take(&tenant).Error; err != nil {
		slog.WarnContext(ctx, "account deletion: tenant lookup for email failed", "tenant_id", user.TenantID, "error", err)
		return
	}
	data := struct{ CancelURL, ScheduledFor, LogoURL string }{
		CancelURL:    accountDeletionCancelURL(tenant.Name, tenant.IsSystem, token),
		ScheduledFor: scheduledFor.UTC().Format("January 2, 2006 15:04 MST"),
		LogoURL:      email.GetLogoURL(ctx, s.mailer, user.TenantID),
	}
	msg, err := email.RenderTemplate(ctx, s.mailer, accountDeletionTemplate, user.TenantID, data)
	if err != nil {
		text := "Your account is scheduled for deletion on " + data.ScheduledFor + ". To keep it, cancel the deletion before then: " + data.CancelURL
		msg = &email.RenderedEmail{
			Subject:   "Your account is scheduled for deletion",
			BodyHTML:  "<p>" + html.EscapeString(text) + "</p>",
			BodyPlain: text,
		}
	}
	if err := email.SendEmail(ctx, s.mailer, email.SendEmailParams{
		TenantID: user.TenantID, To: to, Subject: msg.Subject, BodyHTML: msg.BodyHTML, BodyPlain: msg.BodyPlain,
	}); err != nil {
		slog.WarnContext(ctx, "account deletion: email not delivered", "tenant_id", user.TenantID, "error", err)
	}
}
