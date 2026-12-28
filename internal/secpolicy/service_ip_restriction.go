package secpolicy

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

// IPRestrictionRuleServiceDataResult is the service-layer representation of a
// single IP restriction rule.
type IPRestrictionRuleServiceDataResult struct {
	IPRestrictionRuleUUID uuid.UUID
	TenantID              int64
	Description           string
	Type                  string
	IPAddress             string
	Status                string
	CreatedAt             time.Time
	UpdatedAt             time.Time
}

// IPRestrictionRuleServiceListResult is the paginated result returned by
// listing IP restriction rules.
type IPRestrictionRuleServiceListResult struct {
	Data       []IPRestrictionRuleServiceDataResult
	Total      int64
	Page       int
	Limit      int
	TotalPages int
}

// IPRestrictionRuleService defines business operations on IP restriction rules.
type IPRestrictionRuleService interface {
	GetAll(ctx context.Context, tenantID int64, ruleType *string, status []string, ipAddress, description *string, page, limit int, sortBy, sortOrder string) (*IPRestrictionRuleServiceListResult, error)
	GetByUUID(ctx context.Context, tenantID int64, ipRestrictionRuleUUID uuid.UUID) (*IPRestrictionRuleServiceDataResult, error)
	Create(ctx context.Context, tenantID int64, description, ruleType, ipAddress, status string, createdBy int64) (*IPRestrictionRuleServiceDataResult, error)
	Update(ctx context.Context, tenantID int64, ipRestrictionRuleUUID uuid.UUID, description, ruleType, ipAddress, status string, updatedBy int64) (*IPRestrictionRuleServiceDataResult, error)
	UpdateStatus(ctx context.Context, tenantID int64, ipRestrictionRuleUUID uuid.UUID, status string, updatedBy int64) (*IPRestrictionRuleServiceDataResult, error)
	Delete(ctx context.Context, tenantID int64, ipRestrictionRuleUUID uuid.UUID) (*IPRestrictionRuleServiceDataResult, error)
}

type ipRestrictionRuleService struct {
	ipRestrictionRuleRepo IPRestrictionRuleRepository
	audit                 *auditlog.Recorder
}

// NewIPRestrictionRuleService creates a new IPRestrictionRuleService. The audit
// recorder is required: every rule change records what it changed (ARC-002).
func NewIPRestrictionRuleService(
	ipRestrictionRuleRepo IPRestrictionRuleRepository,
	audit *auditlog.Recorder,
) (IPRestrictionRuleService, error) {
	if audit == nil {
		return nil, apperror.NewInternal("ip restriction rule service needs an audit recorder", nil)
	}
	return &ipRestrictionRuleService{
		ipRestrictionRuleRepo: ipRestrictionRuleRepo,
		audit:                 audit,
	}, nil
}

// ipRuleSnapshot is the audited view of a rule.
func ipRuleSnapshot(r *IPRestrictionRule) map[string]any {
	return map[string]any{"type": r.Type, "ip_address": r.IPAddress, "status": r.Status, "description": r.Description}
}

// record writes the audit row of a rule change.
func (s *ipRestrictionRuleService) record(ctx context.Context, action string, r *IPRestrictionRule, change auditlog.Change) {
	s.audit.Record(ctx, auditlog.Event{
		TenantID: r.TenantID, Action: "ip_restriction_rule." + action, ResourceType: "ip_restriction_rule",
		ResourceID: r.IPRestrictionRuleUUID.String(), ResourceUUID: &r.IPRestrictionRuleUUID, Change: change,
	})
}

// change runs a rule change in one transaction and takes it back when it would
// shut out the address it came from. One wrong rule locked its author and the
// whole tenant out, and only the database could undo it (IDP-052). Somebody who
// is shut out already may still repair the rules step by step, and the rules of
// another tenant do not concern root IT's own sign-in.
func (s *ipRestrictionRuleService) change(ctx context.Context, tenantID int64, write func(ctx context.Context) error) error {
	ip := middleware.ClientIPFromContext(ctx)
	if scope := tenancy.FromContext(ctx); scope != nil && scope.CrossTenant {
		ip = ""
	}
	return s.audit.InTx(ctx, func(ctx context.Context) error {
		before, err := s.allows(ctx, tenantID, ip)
		if err != nil {
			return err
		}
		if err := write(ctx); err != nil {
			return err
		}
		after, err := s.allows(ctx, tenantID, ip)
		if err != nil {
			return err
		}
		if before && !after {
			return apperror.NewValidation("this would block your own address, " + ip + ", and you could not sign in again; allow that address first")
		}
		return nil
	})
}

// allows reports whether the tenant's active rules let ip in; no ip is let in.
func (s *ipRestrictionRuleService) allows(ctx context.Context, tenantID int64, ip string) (bool, error) {
	if ip == "" {
		return true, nil
	}
	active, err := s.ipRestrictionRuleRepo.FindByTenantIDAndStatus(ctx, tenantID, shared.StatusActive)
	if err != nil {
		return false, err
	}
	rules := make([]middleware.IPRestriction, len(active))
	for i, r := range active {
		rules[i] = middleware.IPRestriction{Type: r.Type, IPAddress: r.IPAddress}
	}
	return middleware.IPAllowed(ip, rules), nil
}

// save writes a changed rule and its audit row in one transaction.
func (s *ipRestrictionRuleService) save(ctx context.Context, action string, rule *IPRestrictionRule, before map[string]any) (*IPRestrictionRule, error) {
	var updated *IPRestrictionRule
	err := s.change(ctx, rule.TenantID, func(ctx context.Context) error {
		var err error
		if updated, err = s.ipRestrictionRuleRepo.UpdateByUUID(ctx, rule.IPRestrictionRuleUUID, rule); err != nil {
			return err
		}
		s.record(ctx, action, updated, auditlog.Change{Before: before, After: ipRuleSnapshot(updated)})
		return nil
	})
	return updated, err
}

func (s *ipRestrictionRuleService) GetAll(ctx context.Context, tenantID int64, ruleType *string, status []string, ipAddress, description *string, page, limit int, sortBy, sortOrder string) (*IPRestrictionRuleServiceListResult, error) {
	ctx, span := tracer.Start(ctx, "ipRestrictionRule.list")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", tenantID))

	filter := IPRestrictionRuleRepositoryGetFilter{
		TenantID:    &tenantID,
		Type:        ruleType,
		Status:      status,
		IPAddress:   ipAddress,
		Description: description,
		Page:        page,
		Limit:       limit,
		SortBy:      sortBy,
		SortOrder:   sortOrder,
	}

	result, err := s.ipRestrictionRuleRepo.FindPaginated(ctx, filter)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to list ip restriction rules")
		return nil, err
	}

	data := make([]IPRestrictionRuleServiceDataResult, len(result.Data))
	for i, rule := range result.Data {
		data[i] = toIPRestrictionRuleServiceDataResult(&rule)
	}

	span.SetStatus(codes.Ok, "")
	return &IPRestrictionRuleServiceListResult{
		Data:       data,
		Total:      result.Total,
		Page:       result.Page,
		Limit:      result.Limit,
		TotalPages: result.TotalPages,
	}, nil
}

func (s *ipRestrictionRuleService) GetByUUID(ctx context.Context, tenantID int64, ipRestrictionRuleUUID uuid.UUID) (*IPRestrictionRuleServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "ipRestrictionRule.get")
	defer span.End()
	span.SetAttributes(
		attribute.String("ip_rule.uuid", ipRestrictionRuleUUID.String()),
		attribute.Int64("tenant.id", tenantID),
	)

	rule, err := s.ipRestrictionRuleRepo.FindByUUID(ctx, ipRestrictionRuleUUID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to fetch ip restriction rule")
		return nil, err
	}

	if rule == nil {
		span.SetStatus(codes.Error, "ip restriction rule not found")
		return nil, apperror.NewNotFoundWithReason("ip restriction rule not found")
	}

	// Verify tenant ownership
	if rule.TenantID != tenantID {
		span.SetStatus(codes.Error, "ip restriction rule not found")
		return nil, apperror.NewNotFoundWithReason("ip restriction rule not found")
	}

	span.SetStatus(codes.Ok, "")
	result := toIPRestrictionRuleServiceDataResult(rule)
	return &result, nil
}

func (s *ipRestrictionRuleService) Create(ctx context.Context, tenantID int64, description, ruleType, ipAddress, status string, createdBy int64) (*IPRestrictionRuleServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "ipRestrictionRule.create")
	defer span.End()
	span.SetAttributes(
		attribute.Int64("tenant.id", tenantID),
		attribute.String("ip_rule.type", ruleType),
	)

	rule := &IPRestrictionRule{
		TenantID:    tenantID,
		Description: description,
		Type:        ruleType,
		IPAddress:   ipAddress,
		Status:      status,
		CreatedBy:   &createdBy,
	}

	var createdRule *IPRestrictionRule
	err := s.change(ctx, tenantID, func(ctx context.Context) error {
		var err error
		if createdRule, err = s.ipRestrictionRuleRepo.Create(ctx, rule); err != nil {
			return err
		}
		s.record(ctx, "create", createdRule, auditlog.Change{After: ipRuleSnapshot(createdRule)})
		return nil
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to create ip restriction rule")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	result := toIPRestrictionRuleServiceDataResult(createdRule)
	return &result, nil
}

func (s *ipRestrictionRuleService) Update(ctx context.Context, tenantID int64, ipRestrictionRuleUUID uuid.UUID, description, ruleType, ipAddress, status string, updatedBy int64) (*IPRestrictionRuleServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "ipRestrictionRule.update")
	defer span.End()
	span.SetAttributes(
		attribute.String("ip_rule.uuid", ipRestrictionRuleUUID.String()),
		attribute.Int64("tenant.id", tenantID),
	)

	rule, err := s.ipRestrictionRuleRepo.FindByUUID(ctx, ipRestrictionRuleUUID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to fetch ip restriction rule")
		return nil, err
	}

	if rule == nil {
		span.SetStatus(codes.Error, "ip restriction rule not found")
		return nil, apperror.NewNotFoundWithReason("ip restriction rule not found")
	}

	// Verify tenant ownership
	if rule.TenantID != tenantID {
		span.SetStatus(codes.Error, "ip restriction rule not found")
		return nil, apperror.NewNotFoundWithReason("ip restriction rule not found")
	}

	before := ipRuleSnapshot(rule)
	rule.Description = description
	rule.Type = ruleType
	rule.IPAddress = ipAddress
	rule.Status = status
	rule.UpdatedBy = &updatedBy

	updatedRule, err := s.save(ctx, "update", rule, before)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to update ip restriction rule")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	result := toIPRestrictionRuleServiceDataResult(updatedRule)
	return &result, nil
}

func (s *ipRestrictionRuleService) UpdateStatus(ctx context.Context, tenantID int64, ipRestrictionRuleUUID uuid.UUID, status string, updatedBy int64) (*IPRestrictionRuleServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "ipRestrictionRule.updateStatus")
	defer span.End()
	span.SetAttributes(
		attribute.String("ip_rule.uuid", ipRestrictionRuleUUID.String()),
		attribute.Int64("tenant.id", tenantID),
		attribute.String("ip_rule.status", status),
	)

	rule, err := s.ipRestrictionRuleRepo.FindByUUID(ctx, ipRestrictionRuleUUID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to fetch ip restriction rule")
		return nil, err
	}

	if rule == nil {
		span.SetStatus(codes.Error, "ip restriction rule not found")
		return nil, apperror.NewNotFoundWithReason("ip restriction rule not found")
	}

	// Verify tenant ownership
	if rule.TenantID != tenantID {
		span.SetStatus(codes.Error, "ip restriction rule not found")
		return nil, apperror.NewNotFoundWithReason("ip restriction rule not found")
	}

	before := ipRuleSnapshot(rule)
	rule.Status = status
	rule.UpdatedBy = &updatedBy

	updatedRule, err := s.save(ctx, "set_status", rule, before)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to update ip restriction rule status")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	result := toIPRestrictionRuleServiceDataResult(updatedRule)
	return &result, nil
}

func (s *ipRestrictionRuleService) Delete(ctx context.Context, tenantID int64, ipRestrictionRuleUUID uuid.UUID) (*IPRestrictionRuleServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "ipRestrictionRule.delete")
	defer span.End()
	span.SetAttributes(
		attribute.String("ip_rule.uuid", ipRestrictionRuleUUID.String()),
		attribute.Int64("tenant.id", tenantID),
	)

	rule, err := s.ipRestrictionRuleRepo.FindByUUID(ctx, ipRestrictionRuleUUID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to fetch ip restriction rule")
		return nil, err
	}

	if rule == nil {
		span.SetStatus(codes.Error, "ip restriction rule not found")
		return nil, apperror.NewNotFoundWithReason("ip restriction rule not found")
	}

	// Verify tenant ownership
	if rule.TenantID != tenantID {
		span.SetStatus(codes.Error, "ip restriction rule not found")
		return nil, apperror.NewNotFoundWithReason("ip restriction rule not found")
	}

	err = s.change(ctx, tenantID, func(ctx context.Context) error {
		if err := s.ipRestrictionRuleRepo.DeleteByUUID(ctx, ipRestrictionRuleUUID); err != nil {
			return err
		}
		s.record(ctx, "delete", rule, auditlog.Change{Before: ipRuleSnapshot(rule)})
		return nil
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to delete ip restriction rule")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	result := toIPRestrictionRuleServiceDataResult(rule)
	return &result, nil
}

// toIPRestrictionRuleServiceDataResult converts a IPRestrictionRule into
// its service-layer representation.
func toIPRestrictionRuleServiceDataResult(rule *IPRestrictionRule) IPRestrictionRuleServiceDataResult {
	return IPRestrictionRuleServiceDataResult{
		IPRestrictionRuleUUID: rule.IPRestrictionRuleUUID,
		TenantID:              rule.TenantID,
		Description:           rule.Description,
		Type:                  rule.Type,
		IPAddress:             rule.IPAddress,
		Status:                rule.Status,
		CreatedAt:             rule.CreatedAt,
		UpdatedAt:             rule.UpdatedAt,
	}
}
