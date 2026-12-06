package dashboard

import (
	"context"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// The auth-event types the summary counts (authevent.AuthEventTypeLogin*).
const (
	eventTypeLoginSuccess = "authn_login_success"
	eventTypeLoginFail    = "authn_login_fail"
)

type Service interface {
	GetSummary(ctx context.Context, tenantID int64) (*SummaryResponseDTO, error)
}

// ServiceDeps are the owning services the summary counts through (ADR-0005).
type ServiceDeps struct {
	Users             StatusCounter
	Services          StatusCounter
	Clients           StatusCounter
	IdentityProviders StatusCounter
	Roles             StatusCounter
	AuthEvents        AuthEventCounter
}

type service struct {
	deps ServiceDeps
}

func NewService(deps ServiceDeps) Service {
	return &service{deps: deps}
}

func (s *service) GetSummary(ctx context.Context, tenantID int64) (*SummaryResponseDTO, error) {
	var summary SummaryResponseDTO

	if err := s.countUsers(ctx, tenantID, &summary.Users); err != nil {
		return nil, err
	}
	resources := []struct {
		counter StatusCounter
		out     *ResourceCount
	}{
		{s.deps.Services, &summary.Services},
		{s.deps.Clients, &summary.Clients},
		{s.deps.IdentityProviders, &summary.IdentityProviders},
		{s.deps.Roles, &summary.Roles},
	}
	for _, r := range resources {
		if err := countResource(ctx, r.counter, tenantID, r.out); err != nil {
			return nil, err
		}
	}
	if err := s.countAuthEvents(ctx, tenantID, &summary); err != nil {
		return nil, err
	}

	return &summary, nil
}

func (s *service) countUsers(ctx context.Context, tenantID int64, out *UserCount) error {
	counts := []struct {
		status string
		out    *int64
	}{
		{"", &out.Total},
		{shared.StatusActive, &out.Active},
		{shared.StatusInactive, &out.Inactive},
		{shared.StatusSuspended, &out.Suspended},
		{shared.StatusPending, &out.Pending},
	}
	for _, c := range counts {
		n, err := s.deps.Users.CountByStatus(ctx, tenantID, c.status)
		if err != nil {
			return err
		}
		*c.out = n
	}
	return nil
}

func countResource(ctx context.Context, counter StatusCounter, tenantID int64, out *ResourceCount) error {
	total, err := counter.CountByStatus(ctx, tenantID, "")
	if err != nil {
		return err
	}
	active, err := counter.CountByStatus(ctx, tenantID, shared.StatusActive)
	if err != nil {
		return err
	}
	out.Total, out.Active, out.Inactive = total, active, total-active
	return nil
}

func (s *service) countAuthEvents(ctx context.Context, tenantID int64, out *SummaryResponseDTO) error {
	since := time.Now().Add(-24 * time.Hour)

	var err error
	if out.RecentLogins24h, err = s.deps.AuthEvents.CountByEventTypeSince(ctx, eventTypeLoginSuccess, tenantID, since); err != nil {
		return err
	}
	out.FailedLogins24h, err = s.deps.AuthEvents.CountByEventTypeSince(ctx, eventTypeLoginFail, tenantID, since)
	return err
}
