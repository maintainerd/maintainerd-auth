package user

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

const (
	// erasureRetentionDays is the GDPR Article 17(3) maximum: a request is
	// scheduled 30 days out by default. Compliance teams can schedule earlier.
	erasureRetentionDays = 30
	// erasureBatchSize bounds how many due requests the worker processes per tick.
	erasureBatchSize = 10
	// erasureLease is how long a claimed request may stay in_progress before
	// another worker may take it over: a crash mid-run used to leave it stuck,
	// blocking every new request for that user (IDP-019).
	erasureLease = 30 * time.Minute
)

// UserAnonymizer is the narrow capability the erasure worker needs from the
// user service: the canonical multi-table anonymization cascade.
type UserAnonymizer interface {
	AnonymizeUser(ctx context.Context, userID int64) error
}

// DataErasureRequestResult is the service-layer view of an erasure request.
type DataErasureRequestResult struct {
	UUID        uuid.UUID
	Status      string
	Reason      string
	ScheduledAt time.Time
	CreatedAt   time.Time
}

// RequestErasureInput carries the resolved parameters for creating a request.
type RequestErasureInput struct {
	TenantID int64
	UserID   int64
	// UserUUID names the subject in the audit row.
	UserUUID           uuid.UUID
	RequestedByAdminID *int64
	Reason             string
	// NotifyEmail is the subject's address, told about an admin-requested
	// erasure before it runs (IDP-019). Empty sends nothing.
	NotifyEmail string
}

// DataErasureService manages GDPR Article 17 erasure requests: it records the
// request lifecycle and drives the background anonymization worker.
type DataErasureService interface {
	// RequestErasureByAdmin is RequestErasure for the user an admin names. It
	// also finds a soft-deleted account, whose PII is still held (IDP-019), and
	// refuses a user the admin may not manage (IDP-005).
	RequestErasureByAdmin(ctx context.Context, in AdminErasureInput) (*DataErasureRequestResult, error)
	// RequestErasure records an erasure request for a user, scheduled 30 days
	// out per GDPR Art.17(3). If a pending/in-progress request already exists for
	// the user it is returned unchanged (idempotent).
	RequestErasure(ctx context.Context, in RequestErasureInput) (*DataErasureRequestResult, error)
	// ActiveErasure is the open request of a user the admin may see, or nil.
	ActiveErasure(ctx context.Context, tenantID int64, userUUID uuid.UUID) (*DataErasureRequestResult, error)
	// CancelErasureByAdmin takes back a request that has not started. A
	// self-service deletion is cancelled through the account instead, which also
	// re-enables it.
	CancelErasureByAdmin(ctx context.Context, in AdminErasureInput) error
	// ProcessPendingErasureRequests anonymizes users whose scheduled_at has
	// passed and that are not under legal hold. Invoked by the background worker.
	ProcessPendingErasureRequests(ctx context.Context) error
}

// AdminErasureInput is an admin's erasure request for a user of the tenant.
type AdminErasureInput struct {
	TenantID    int64
	UserUUID    uuid.UUID
	ActorUserID int64
	Reason      string
}

type dataErasureService struct {
	users      UserRepository
	repo       DataErasureRequestRepository
	anonymizer UserAnonymizer
	// mailer delivers the subject notice; nil sends nothing.
	mailer *email.Mailer
	// events records each erasure the worker runs (D9). Nil records nothing.
	events authevent.AuthEventService
	audit  *auditlog.Recorder
}

// DataErasureServiceDeps are the collaborators of NewDataErasureService.
type DataErasureServiceDeps struct {
	// Users finds the subject and the acting admin of an admin's request.
	Users      UserRepository
	Repo       DataErasureRequestRepository
	Anonymizer UserAnonymizer
	// Mailer lets the service email the subject of an admin-requested erasure
	// (IDP-019). Nil sends nothing.
	Mailer *email.Mailer
	// Events records each erasure the worker runs (D9). Nil records nothing.
	Events authevent.AuthEventService
	// Audit records each erasure request (ARC-002). Required.
	Audit *auditlog.Recorder
}

// NewDataErasureService creates a new DataErasureService. It refuses a nil
// audit recorder.
func NewDataErasureService(d DataErasureServiceDeps) (DataErasureService, error) {
	if d.Audit == nil {
		return nil, errors.New("user: data erasure service needs an audit recorder")
	}
	return &dataErasureService{users: d.Users, repo: d.Repo, anonymizer: d.Anonymizer, mailer: d.Mailer, events: d.Events, audit: d.Audit}, nil
}

// recordRequest writes the audit row of an erasure request, including an
// idempotent repeat that returned the open request.
func (s *dataErasureService) recordRequest(ctx context.Context, in RequestErasureInput) {
	s.audit.Record(ctx, auditlog.Event{
		TenantID: in.TenantID, Action: "erasure.request_create", ResourceType: "data_erasure_request",
		Change: auditlog.Change{After: map[string]string{"target_user_id": in.UserUUID.String(), "reason": in.Reason}},
	})
}

func toErasureResult(r *DataErasureRequest) *DataErasureRequestResult {
	return &DataErasureRequestResult{
		UUID:        r.DataErasureRequestUUID,
		Status:      r.Status,
		Reason:      r.Reason,
		ScheduledAt: r.ScheduledAt,
		CreatedAt:   r.CreatedAt,
	}
}

// RequestErasureByAdmin implements DataErasureService.
func (s *dataErasureService) RequestErasureByAdmin(ctx context.Context, in AdminErasureInput) (*DataErasureRequestResult, error) {
	request, err := adminErasureRequest(ctx, s.users, in)
	if err != nil {
		return nil, err
	}
	return s.RequestErasure(ctx, request)
}

// ActiveErasure implements DataErasureService.
func (s *dataErasureService) ActiveErasure(ctx context.Context, tenantID int64, userUUID uuid.UUID) (*DataErasureRequestResult, error) {
	target, err := s.users.FindByUUIDIncludingDeleted(ctx, userUUID)
	if err != nil || target == nil || target.TenantID != tenantID {
		return nil, apperror.OnMiss(err, apperror.NewNotFoundWithReason("User not found"))
	}
	request, err := s.repo.FindActiveByUserID(ctx, target.UserID)
	if err != nil || request == nil {
		return nil, err
	}
	return toErasureResult(request), nil
}

// CancelErasureByAdmin implements DataErasureService.
func (s *dataErasureService) CancelErasureByAdmin(ctx context.Context, in AdminErasureInput) error {
	request, err := adminErasureRequest(ctx, s.users, in)
	if err != nil {
		return err
	}
	target, err := s.users.FindByUUIDIncludingDeleted(ctx, in.UserUUID)
	if err != nil {
		return err
	}
	if target.DeletionScheduledFor != nil {
		return apperror.NewConflict("the user asked for this deletion: cancel the account deletion instead")
	}
	return s.audit.InTx(ctx, func(ctx context.Context) error {
		cancelled, err := s.repo.CancelPendingByUserID(ctx, in.TenantID, request.UserID)
		if err != nil {
			return err
		}
		if cancelled == 0 {
			return apperror.NewNotFoundWithReason("There is no scheduled erasure that can still be cancelled")
		}
		s.audit.Record(ctx, auditlog.Event{
			TenantID: in.TenantID, Action: "erasure.request_cancel", ResourceType: "data_erasure_request",
			Change: auditlog.Change{After: map[string]string{"target_user_id": in.UserUUID.String()}},
		})
		return nil
	})
}

// adminErasureRequest finds the subject and checks the acting admin may erase
// them.
func adminErasureRequest(ctx context.Context, users UserRepository, in AdminErasureInput) (RequestErasureInput, error) {
	target, err := users.FindByUUIDIncludingDeleted(ctx, in.UserUUID)
	if err != nil || target == nil || target.TenantID != in.TenantID {
		return RequestErasureInput{}, apperror.OnMiss(err, apperror.NewNotFoundWithReason("User not found"))
	}
	actor, err := users.FindByID(ctx, in.ActorUserID)
	if err != nil || actor == nil {
		return RequestErasureInput{}, apperror.OnMiss(err, apperror.NewUnauthorized("Unauthorized"))
	}
	if err := assertCanManageUser(ctx, users, actor, target, in.TenantID); err != nil {
		return RequestErasureInput{}, err
	}
	return RequestErasureInput{
		TenantID: in.TenantID, UserID: target.UserID, UserUUID: in.UserUUID,
		RequestedByAdminID: &in.ActorUserID, Reason: in.Reason, NotifyEmail: target.Email,
	}, nil
}

// RequestErasure implements DataErasureService.
func (s *dataErasureService) RequestErasure(ctx context.Context, in RequestErasureInput) (*DataErasureRequestResult, error) {
	ctx, span := tracer.Start(ctx, "dataErasure.request")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", in.TenantID), attribute.Int64("user.id", in.UserID))

	// Idempotency: an existing pending/in-progress request is returned as-is.
	existing, err := s.repo.FindActiveByUserID(ctx, in.UserID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "lookup failed")
		return nil, apperror.NewInternal("failed to check existing erasure requests", err)
	}
	if existing != nil {
		s.recordRequest(ctx, in)
		span.SetStatus(codes.Ok, "existing")
		return toErasureResult(existing), nil
	}

	req := &DataErasureRequest{
		TenantID:           in.TenantID,
		UserID:             in.UserID,
		RequestedByAdminID: in.RequestedByAdminID,
		Status:             "pending",
		Reason:             in.Reason,
		ScheduledAt:        time.Now().Add(erasureRetentionDays * 24 * time.Hour),
	}
	var created *DataErasureRequest
	err = s.audit.InTx(ctx, func(ctx context.Context) error {
		var err error
		if created, err = s.repo.Create(ctx, req); err != nil {
			return err
		}
		s.recordRequest(ctx, in)
		return nil
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "create failed")
		return nil, err
	}
	if s.mailer != nil && in.RequestedByAdminID != nil {
		email.SendSecurityNotice(ctx, s.mailer, in.TenantID, in.NotifyEmail, email.NoticeErasureRequested)
	}

	span.SetStatus(codes.Ok, "")
	return toErasureResult(created), nil
}

// ProcessPendingErasureRequests implements DataErasureService. It is a named job
// in the background worker, distinct from the DELETE-expired cleanup jobs
// because erasure is a complex multi-table anonymization, not a simple DELETE.
func (s *dataErasureService) ProcessPendingErasureRequests(ctx context.Context) error {
	now := time.Now()
	staleBefore := now.Add(-erasureLease)
	due, err := s.repo.FindDueForProcessing(ctx, now, staleBefore, erasureBatchSize)
	if err != nil {
		return err
	}

	for i := range due {
		req := due[i]
		// Compare-and-set claim: two replicas ticking together both see the
		// request, and only the one whose update lands may anonymize.
		claimed, e := s.repo.MarkInProgress(ctx, req.DataErasureRequestID, time.Now(), staleBefore)
		if e != nil {
			slog.WarnContext(ctx, "erasure worker: mark in_progress failed", "request_id", req.DataErasureRequestID, "error", e)
			continue
		}
		if claimed == 0 {
			continue
		}
		if e := s.anonymizer.AnonymizeUser(ctx, req.UserID); e != nil {
			slog.ErrorContext(ctx, "erasure worker: anonymize failed", "request_id", req.DataErasureRequestID, "user_id", req.UserID, "error", e)
			// Revert to pending so the request is retried next tick. 'failed' is
			// not an allowed status per chk_data_erasure_requests_status.
			if re := s.repo.MarkPending(ctx, req.DataErasureRequestID); re != nil {
				slog.WarnContext(ctx, "erasure worker: revert to pending failed", "request_id", req.DataErasureRequestID, "error", re)
			}
			continue
		}
		if e := s.repo.MarkCompleted(ctx, req.DataErasureRequestID, time.Now()); e != nil {
			slog.WarnContext(ctx, "erasure worker: mark completed failed", "request_id", req.DataErasureRequestID, "error", e)
			continue
		}
		slog.InfoContext(ctx, "erasure worker: user anonymized", "request_id", req.DataErasureRequestID, "user_id", req.UserID)
		if s.events != nil {
			userID := req.UserID
			s.events.Log(ctx, authevent.AuthEventInput{
				TenantID:     req.TenantID,
				TargetUserID: &userID,
				IPAddress:    "0.0.0.0", // the worker, not a client
				Category:     authevent.AuthEventCategoryUser,
				EventType:    authevent.AuthEventTypeUserErased,
				Severity:     authevent.AuthEventSeverityWarn,
				Result:       authevent.AuthEventResultSuccess,
				Description:  ptr.Ptr("Account erased by the scheduled erasure worker"),
			})
		}
	}
	return nil
}
