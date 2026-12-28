package user

import (
	"context"
	"errors"
	"log/slog"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/platform/logging"
)

type UserConsentService interface {
	// Record writes a consent row, inside the transaction ctx carries
	// (database.RunInTx). Registration uses it inside its own transaction; it
	// writes no management audit row.
	Record(ctx context.Context, userID, tenantID int64, consentType, policyVersion, ipAddress, userAgent string) error
	// Grant records the caller's own consent and audits it (POST /me/consent).
	Grant(ctx context.Context, userID, tenantID int64, consentType, policyVersion, ipAddress, userAgent string) error
	FindByUserID(ctx context.Context, userID int64) ([]UserConsent, error)
	// Withdraw appends a withdrawal row and audits it.
	Withdraw(ctx context.Context, in ConsentWithdrawal) error
}

// ConsentWithdrawal is one withdrawal of a granted consent.
type ConsentWithdrawal struct {
	UserID int64
	// UserUUID names the subject in the audit row of an admin withdrawal. It is
	// zero on self-service, where the row names no resource.
	UserUUID uuid.UUID
	TenantID int64
	// ActorUserID is the admin acting on the subject's behalf, or nil when the
	// subject withdraws themselves.
	ActorUserID *int64
	ConsentType string
	IPAddress   string
	UserAgent   string
}

type userConsentService struct {
	repo  UserConsentRepository
	audit *auditlog.Recorder
}

// NewUserConsentService builds the consent service. The audit recorder is
// required (ARC-002).
func NewUserConsentService(repo UserConsentRepository, audit *auditlog.Recorder) (UserConsentService, error) {
	if audit == nil {
		return nil, errors.New("user: user consent service needs an audit recorder")
	}
	return &userConsentService{repo: repo, audit: audit}, nil
}

func (s *userConsentService) Grant(ctx context.Context, userID, tenantID int64, consentType, policyVersion, ipAddress, userAgent string) error {
	return s.audit.InTx(ctx, func(ctx context.Context) error {
		if err := s.Record(ctx, userID, tenantID, consentType, policyVersion, ipAddress, userAgent); err != nil {
			return err
		}
		s.audit.Record(ctx, auditlog.Event{
			TenantID: tenantID, Action: "consent.record", ResourceType: "user_consent",
			Change: auditlog.Change{After: map[string]string{"consent_type": consentType, "policy_version": policyVersion}},
		})
		return nil
	})
}

func (s *userConsentService) Record(ctx context.Context, userID, tenantID int64, consentType, policyVersion, ipAddress, userAgent string) error {
	// Idempotent (IDP-048): when the newest row of this type is already an
	// accepted grant of this version, a retry or a double click changes nothing.
	// After a withdrawal the newest row is the withdrawal, so a re-grant of the
	// same version appends a new accepted row.
	latest, err := s.repo.FindLatestByUserAndType(ctx, userID, consentType)
	if err != nil {
		slog.ErrorContext(ctx, "failed to read the latest user consent",
			"user_id", userID, "error", err)
		return err
	}
	if latest != nil && latest.Accepted && latest.PolicyVersion == policyVersion {
		return nil
	}

	consent := &UserConsent{
		UserID:        userID,
		TenantID:      tenantID,
		ConsentType:   consentType,
		PolicyVersion: policyVersion,
		Accepted:      true,
		IPAddress:     &ipAddress,
		UserAgent:     &userAgent,
	}

	if err := s.repo.CreateConsent(ctx, consent); err != nil {
		slog.ErrorContext(ctx, "failed to record user consent",
			"user_id", userID,
			"consent_type", logging.Sanitize(consentType),
			"error", err,
		)
		return err
	}

	slog.InfoContext(ctx, "user consent recorded",
		"user_id", userID,
		"consent_type", logging.Sanitize(consentType),
		"policy_version", logging.Sanitize(policyVersion),
	)
	return nil
}

func (s *userConsentService) FindByUserID(ctx context.Context, userID int64) ([]UserConsent, error) {
	return s.repo.FindByUserID(ctx, userID)
}

// Withdraw records a withdrawal of a previously-granted consent. Per GDPR
// Art. 7(3), withdrawal must be as easy as giving consent and is logged rather
// than erased — so this appends a new row with Accepted=false (preserving the
// full consent history), carrying the version of the most recent matching grant.
func (s *userConsentService) Withdraw(ctx context.Context, in ConsentWithdrawal) error {
	userID, consentType := in.UserID, in.ConsentType
	version := "n/a"
	// FindByUserID is newest first, so the first grant of this type is the
	// latest one. The loop used to keep overwriting and recorded the OLDEST
	// version (IDP-031).
	if existing, err := s.repo.FindByUserID(ctx, userID); err == nil {
		for _, c := range existing {
			if c.ConsentType == consentType && c.Accepted && c.PolicyVersion != "" {
				version = c.PolicyVersion
				break
			}
		}
	}

	consent := &UserConsent{
		UserID:        userID,
		TenantID:      in.TenantID,
		ConsentType:   consentType,
		PolicyVersion: version,
		Accepted:      false,
		IPAddress:     &in.IPAddress,
		UserAgent:     &in.UserAgent,
		ActorUserID:   in.ActorUserID,
	}
	e := auditlog.Event{
		TenantID: in.TenantID, Action: "consent.withdraw", ResourceType: "user_consent",
		Change: auditlog.Change{After: map[string]string{"consent_type": consentType}},
	}
	if in.UserUUID != uuid.Nil {
		id := in.UserUUID
		e.ResourceID, e.ResourceUUID = id.String(), &id
	}
	err := s.audit.InTx(ctx, func(ctx context.Context) error {
		if err := s.repo.CreateConsent(ctx, consent); err != nil {
			return err
		}
		s.audit.Record(ctx, e)
		return nil
	})
	if err != nil {
		slog.ErrorContext(ctx, "failed to withdraw user consent",
			"user_id", userID, "consent_type", logging.Sanitize(consentType), "error", err)
		return err
	}
	slog.InfoContext(ctx, "user consent withdrawn",
		"user_id", userID, "consent_type", logging.Sanitize(consentType))
	return nil
}
