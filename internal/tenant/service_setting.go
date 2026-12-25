package tenant

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jsonutil"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

// TenantSettingServiceDataResult is the service-layer representation of a
// tenant_settings record.
type TenantSettingServiceDataResult struct {
	TenantSettingUUID uuid.UUID
	RateLimitConfig   map[string]any
	AuditConfig       map[string]any
	MaintenanceConfig map[string]any
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

// TenantSettingService defines business operations on tenant settings.
type TenantSettingService interface {
	Get(ctx context.Context, tenantID int64) (*TenantSettingServiceDataResult, error)
	GetRateLimitConfig(ctx context.Context, tenantID int64) (map[string]any, error)
	GetAuditConfig(ctx context.Context, tenantID int64) (map[string]any, error)
	GetMaintenanceConfig(ctx context.Context, tenantID int64) (map[string]any, error)
	UpdateRateLimitConfig(ctx context.Context, tenantID int64, config map[string]any) (*TenantSettingServiceDataResult, error)
	UpdateAuditConfig(ctx context.Context, tenantID int64, config map[string]any) (*TenantSettingServiceDataResult, error)
	UpdateMaintenanceConfig(ctx context.Context, tenantID int64, config map[string]any) (*TenantSettingServiceDataResult, error)
}

type tenantSettingService struct {
	tenantSettingRepo TenantSettingRepository
	audit             *auditlog.Recorder
}

// NewTenantSettingService creates a new TenantSettingService. The audit
// recorder is required.
func NewTenantSettingService(tenantSettingRepo TenantSettingRepository, audit *auditlog.Recorder) (TenantSettingService, error) {
	if audit == nil {
		return nil, errors.New("tenant: tenant setting service needs an audit recorder")
	}
	return &tenantSettingService{tenantSettingRepo: tenantSettingRepo, audit: audit}, nil
}

// toTenantSettingServiceDataResult converts a TenantSetting into its
// service-layer representation by unmarshalling each JSONB column.
func toTenantSettingServiceDataResult(ts *TenantSetting) *TenantSettingServiceDataResult {
	return &TenantSettingServiceDataResult{
		TenantSettingUUID: ts.TenantSettingUUID,
		RateLimitConfig:   jsonutil.JSONToMap(ts.RateLimitConfig),
		AuditConfig:       jsonutil.JSONToMap(ts.AuditConfig),
		MaintenanceConfig: jsonutil.JSONToMap(ts.MaintenanceConfig),
		CreatedAt:         ts.CreatedAt,
		UpdatedAt:         ts.UpdatedAt,
	}
}

// Get retrieves the full tenant setting record, auto-creating if missing.
func (s *tenantSettingService) Get(ctx context.Context, tenantID int64) (*TenantSettingServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "tenantSetting.get")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", tenantID))

	setting, err := s.getOrCreate(ctx, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "get tenant setting failed")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	return toTenantSettingServiceDataResult(setting), nil
}

// GetRateLimitConfig retrieves the rate_limit_config JSONB section.
func (s *tenantSettingService) GetRateLimitConfig(ctx context.Context, tenantID int64) (map[string]any, error) {
	ctx, span := tracer.Start(ctx, "tenantSetting.getRateLimit")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", tenantID))

	setting, err := s.getOrCreate(ctx, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "get rate limit config failed")
		return nil, err
	}
	span.SetStatus(codes.Ok, "")
	return jsonutil.JSONToMap(setting.RateLimitConfig), nil
}

// GetAuditConfig retrieves the audit_config JSONB section.
func (s *tenantSettingService) GetAuditConfig(ctx context.Context, tenantID int64) (map[string]any, error) {
	ctx, span := tracer.Start(ctx, "tenantSetting.getAudit")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", tenantID))

	setting, err := s.getOrCreate(ctx, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "get audit config failed")
		return nil, err
	}
	span.SetStatus(codes.Ok, "")
	return jsonutil.JSONToMap(setting.AuditConfig), nil
}

// GetMaintenanceConfig retrieves the maintenance_config JSONB section.
func (s *tenantSettingService) GetMaintenanceConfig(ctx context.Context, tenantID int64) (map[string]any, error) {
	ctx, span := tracer.Start(ctx, "tenantSetting.getMaintenance")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", tenantID))

	setting, err := s.getOrCreate(ctx, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "get maintenance config failed")
		return nil, err
	}
	span.SetStatus(codes.Ok, "")
	return jsonutil.JSONToMap(setting.MaintenanceConfig), nil
}

// UpdateRateLimitConfig updates the rate_limit_config JSONB section.
func (s *tenantSettingService) UpdateRateLimitConfig(ctx context.Context, tenantID int64, config map[string]any) (*TenantSettingServiceDataResult, error) {
	return s.updateConfig(ctx, tenantID, "rate_limit", config)
}

// UpdateAuditConfig updates the audit_config JSONB section.
func (s *tenantSettingService) UpdateAuditConfig(ctx context.Context, tenantID int64, config map[string]any) (*TenantSettingServiceDataResult, error) {
	return s.updateConfig(ctx, tenantID, "audit", config)
}

// UpdateMaintenanceConfig updates the maintenance_config JSONB section.
func (s *tenantSettingService) UpdateMaintenanceConfig(ctx context.Context, tenantID int64, config map[string]any) (*TenantSettingServiceDataResult, error) {
	return s.updateConfig(ctx, tenantID, "maintenance", config)
}

func (s *tenantSettingService) updateConfig(ctx context.Context, tenantID int64, configType string, config map[string]any) (*TenantSettingServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "tenantSetting.update."+configType)
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", tenantID))

	before, err := s.getOrCreate(ctx, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "get tenant setting for update failed")
		return nil, err
	}

	var column string
	switch configType {
	case "rate_limit":
		column = "rate_limit_config"
	case "audit":
		column = "audit_config"
	case "maintenance":
		column = "maintenance_config"
	default:
		return nil, apperror.NewValidation("invalid config type")
	}

	// Merge the incoming keys over the stored config rather than replacing the
	// whole JSONB column. Each console form posts only the fields it renders, so
	// a whole-column replace silently deleted the rest: saving the audit form
	// dropped event_types, saving rate limits dropped exempt_ips and
	// endpoint_overrides. The merge runs in one UPDATE, so concurrent saves of
	// different sections or keys never write back a stale copy (DAT-013).
	patch, err := json.Marshal(config)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "marshal config failed")
		return nil, apperror.NewValidation("invalid config payload")
	}
	if config == nil {
		patch = []byte("{}")
	}

	var result *TenantSettingServiceDataResult
	err = s.audit.InTx(ctx, func(ctx context.Context) error {
		updated, err := s.tenantSettingRepo.MergeConfig(ctx, tenantID, column, patch)
		if err != nil {
			return err
		}
		if updated == nil {
			return apperror.NewNotFoundWithReason("tenant setting not found")
		}
		result = toTenantSettingServiceDataResult(updated)
		s.audit.Record(ctx, auditlog.Event{
			TenantID: tenantID, Action: "tenant_setting.update_" + configType, ResourceType: "tenant_setting",
			ResourceID: strconv.FormatInt(tenantID, 10),
			Change: auditlog.Change{
				Before: settingSection(toTenantSettingServiceDataResult(before), configType),
				After:  settingSection(result, configType),
			},
		})
		return nil
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "update tenant setting failed")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	return result, nil
}

// settingSection is the one config section an update changed.
func settingSection(r *TenantSettingServiceDataResult, configType string) map[string]any {
	switch configType {
	case "rate_limit":
		return r.RateLimitConfig
	case "audit":
		return r.AuditConfig
	default:
		return r.MaintenanceConfig
	}
}

// getOrCreate retrieves the tenant setting record for the given tenant,
// automatically creating a default empty-config record if none exists.
func (s *tenantSettingService) getOrCreate(ctx context.Context, tenantID int64) (*TenantSetting, error) {
	setting, err := s.tenantSettingRepo.FindByTenantID(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	if setting != nil {
		return setting, nil
	}

	setting = &TenantSetting{
		TenantID:          tenantID,
		RateLimitConfig:   DefaultTenantSettingJSON("rate_limit"),
		AuditConfig:       DefaultTenantSettingJSON("audit"),
		MaintenanceConfig: DefaultTenantSettingJSON("maintenance"),
	}
	created, err := s.tenantSettingRepo.Create(ctx, setting)
	if err != nil {
		return nil, apperror.NewInternal("failed to create default tenant settings", err)
	}
	return created, nil
}
