package secpolicy

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jsonutil"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type SecuritySettingServiceDataResult struct {
	SecuritySettingUUID uuid.UUID
	TenantID            int64
	MFAConfig           map[string]any
	PasswordConfig      map[string]any
	SessionConfig       map[string]any
	ThreatConfig        map[string]any
	LockoutConfig       map[string]any
	RegistrationConfig  map[string]any
	TokenConfig         map[string]any
	Version             int
	CreatedBy           *int64
	UpdatedBy           *int64
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

type SecuritySettingService interface {
	GetByTenantID(ctx context.Context, tenantID int64) (*SecuritySettingServiceDataResult, error)
	GetMFAConfig(ctx context.Context, tenantID int64) (map[string]any, error)
	GetPasswordConfig(ctx context.Context, tenantID int64) (map[string]any, error)
	GetSessionConfig(ctx context.Context, tenantID int64) (map[string]any, error)
	GetThreatConfig(ctx context.Context, tenantID int64) (map[string]any, error)
	GetLockoutConfig(ctx context.Context, tenantID int64) (map[string]any, error)
	GetRegistrationConfig(ctx context.Context, tenantID int64) (map[string]any, error)
	GetTokenConfig(ctx context.Context, tenantID int64) (map[string]any, error)
	UpdateMFAConfig(ctx context.Context, tenantID int64, config map[string]any, updatedBy int64, ipAddress, userAgent string) (*SecuritySettingServiceDataResult, error)
	UpdatePasswordConfig(ctx context.Context, tenantID int64, config map[string]any, updatedBy int64, ipAddress, userAgent string) (*SecuritySettingServiceDataResult, error)
	UpdateSessionConfig(ctx context.Context, tenantID int64, config map[string]any, updatedBy int64, ipAddress, userAgent string) (*SecuritySettingServiceDataResult, error)
	UpdateThreatConfig(ctx context.Context, tenantID int64, config map[string]any, updatedBy int64, ipAddress, userAgent string) (*SecuritySettingServiceDataResult, error)
	UpdateLockoutConfig(ctx context.Context, tenantID int64, config map[string]any, updatedBy int64, ipAddress, userAgent string) (*SecuritySettingServiceDataResult, error)
	UpdateRegistrationConfig(ctx context.Context, tenantID int64, config map[string]any, updatedBy int64, ipAddress, userAgent string) (*SecuritySettingServiceDataResult, error)
	UpdateTokenConfig(ctx context.Context, tenantID int64, config map[string]any, updatedBy int64, ipAddress, userAgent string) (*SecuritySettingServiceDataResult, error)
}

type securitySettingService struct {
	db                        *gorm.DB
	securitySettingRepo       SecuritySettingRepository
	securitySettingsAuditRepo SecuritySettingsAuditRepository
}

type securityConfigDefinition struct {
	key        string
	spanGet    string
	spanUpdate string
	errGet     string
	errUpdate  string
	selectJSON func(*SecuritySetting) datatypes.JSON
	assignJSON func(*SecuritySetting, datatypes.JSON)
}

var securityConfigDefinitions = map[string]securityConfigDefinition{
	settingKeyMFA: {
		key: settingKeyMFA, spanGet: "securitySetting.getMFA", spanUpdate: "securitySetting.updateMFA",
		errGet: "get mfa config failed", errUpdate: "update mfa config failed",
		selectJSON: func(s *SecuritySetting) datatypes.JSON { return s.MFAConfig },
		assignJSON: func(s *SecuritySetting, v datatypes.JSON) { s.MFAConfig = v },
	},
	settingKeyPassword: {
		key: settingKeyPassword, spanGet: "securitySetting.getPassword", spanUpdate: "securitySetting.updatePassword",
		errGet: "get password config failed", errUpdate: "update password config failed",
		selectJSON: func(s *SecuritySetting) datatypes.JSON { return s.PasswordConfig },
		assignJSON: func(s *SecuritySetting, v datatypes.JSON) { s.PasswordConfig = v },
	},
	settingKeySession: {
		key: settingKeySession, spanGet: "securitySetting.getSession", spanUpdate: "securitySetting.updateSession",
		errGet: "get session config failed", errUpdate: "update session config failed",
		selectJSON: func(s *SecuritySetting) datatypes.JSON { return s.SessionConfig },
		assignJSON: func(s *SecuritySetting, v datatypes.JSON) { s.SessionConfig = v },
	},
	settingKeyThreat: {
		key: settingKeyThreat, spanGet: "securitySetting.getThreat", spanUpdate: "securitySetting.updateThreat",
		errGet: "get threat config failed", errUpdate: "update threat config failed",
		selectJSON: func(s *SecuritySetting) datatypes.JSON { return s.ThreatConfig },
		assignJSON: func(s *SecuritySetting, v datatypes.JSON) { s.ThreatConfig = v },
	},
	settingKeyLockout: {
		key: settingKeyLockout, spanGet: "securitySetting.getLockout", spanUpdate: "securitySetting.updateLockout",
		errGet: "get lockout config failed", errUpdate: "update lockout config failed",
		selectJSON: func(s *SecuritySetting) datatypes.JSON { return s.LockoutConfig },
		assignJSON: func(s *SecuritySetting, v datatypes.JSON) { s.LockoutConfig = v },
	},
	settingKeyRegistration: {
		key: settingKeyRegistration, spanGet: "securitySetting.getRegistration", spanUpdate: "securitySetting.updateRegistration",
		errGet: "get registration config failed", errUpdate: "update registration config failed",
		selectJSON: func(s *SecuritySetting) datatypes.JSON { return s.RegistrationConfig },
		assignJSON: func(s *SecuritySetting, v datatypes.JSON) { s.RegistrationConfig = v },
	},
	settingKeyToken: {
		key: settingKeyToken, spanGet: "securitySetting.getToken", spanUpdate: "securitySetting.updateToken",
		errGet: "get token config failed", errUpdate: "update token config failed",
		selectJSON: func(s *SecuritySetting) datatypes.JSON { return s.TokenConfig },
		assignJSON: func(s *SecuritySetting, v datatypes.JSON) { s.TokenConfig = v },
	},
}

func NewSecuritySettingService(
	db *gorm.DB,
	securitySettingRepo SecuritySettingRepository,
	securitySettingsAuditRepo SecuritySettingsAuditRepository,
) SecuritySettingService {
	return &securitySettingService{
		db:                        db,
		securitySettingRepo:       securitySettingRepo,
		securitySettingsAuditRepo: securitySettingsAuditRepo,
	}
}

func toSecuritySettingServiceDataResult(ss *SecuritySetting) *SecuritySettingServiceDataResult {
	ApplySecuritySettingDefaults(ss)
	return &SecuritySettingServiceDataResult{
		SecuritySettingUUID: ss.SecuritySettingUUID,
		TenantID:            ss.TenantID,
		MFAConfig:           jsonutil.JSONToMap(ss.MFAConfig),
		PasswordConfig:      jsonutil.JSONToMap(ss.PasswordConfig),
		SessionConfig:       jsonutil.JSONToMap(ss.SessionConfig),
		ThreatConfig:        jsonutil.JSONToMap(ss.ThreatConfig),
		LockoutConfig:       jsonutil.JSONToMap(ss.LockoutConfig),
		RegistrationConfig:  jsonutil.JSONToMap(ss.RegistrationConfig),
		TokenConfig:         jsonutil.JSONToMap(ss.TokenConfig),
		Version:             ss.Version,
		CreatedBy:           ss.CreatedBy,
		UpdatedBy:           ss.UpdatedBy,
		CreatedAt:           ss.CreatedAt,
		UpdatedAt:           ss.UpdatedAt,
	}
}

func (s *securitySettingService) GetByTenantID(ctx context.Context, tenantID int64) (*SecuritySettingServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "securitySetting.get")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", tenantID))

	setting, err := s.securitySettingRepo.FindByTenantID(ctx, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "get security setting failed")
		return nil, err
	}
	if setting == nil {
		span.SetStatus(codes.Error, "get security setting failed")
		return nil, apperror.NewNotFoundWithReason("security settings not found")
	}
	span.SetStatus(codes.Ok, "")
	return toSecuritySettingServiceDataResult(setting), nil
}

func (s *securitySettingService) GetMFAConfig(ctx context.Context, tenantID int64) (map[string]any, error) {
	return s.getConfig(ctx, tenantID, settingKeyMFA)
}

func (s *securitySettingService) GetPasswordConfig(ctx context.Context, tenantID int64) (map[string]any, error) {
	return s.getConfig(ctx, tenantID, settingKeyPassword)
}

func (s *securitySettingService) GetSessionConfig(ctx context.Context, tenantID int64) (map[string]any, error) {
	return s.getConfig(ctx, tenantID, settingKeySession)
}

func (s *securitySettingService) GetThreatConfig(ctx context.Context, tenantID int64) (map[string]any, error) {
	return s.getConfig(ctx, tenantID, settingKeyThreat)
}

func (s *securitySettingService) GetLockoutConfig(ctx context.Context, tenantID int64) (map[string]any, error) {
	return s.getConfig(ctx, tenantID, settingKeyLockout)
}

func (s *securitySettingService) GetRegistrationConfig(ctx context.Context, tenantID int64) (map[string]any, error) {
	return s.getConfig(ctx, tenantID, settingKeyRegistration)
}

func (s *securitySettingService) GetTokenConfig(ctx context.Context, tenantID int64) (map[string]any, error) {
	return s.getConfig(ctx, tenantID, settingKeyToken)
}

func (s *securitySettingService) getConfig(ctx context.Context, tenantID int64, configType string) (map[string]any, error) {
	def, ok := securityConfigDefinitions[configType]
	if !ok {
		return nil, apperror.NewValidation("invalid config type")
	}

	ctx, span := tracer.Start(ctx, def.spanGet)
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", tenantID))

	setting, err := s.getOrCreateSecuritySetting(ctx, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, def.errGet)
		return nil, err
	}
	span.SetStatus(codes.Ok, "")
	config, err := NormalizeSecuritySettingConfig(configType, jsonutil.JSONToMap(def.selectJSON(setting)), nil)
	if err != nil {
		return nil, err
	}
	return config, nil
}

func (s *securitySettingService) UpdateMFAConfig(ctx context.Context, tenantID int64, config map[string]any, updatedBy int64, ipAddress, userAgent string) (*SecuritySettingServiceDataResult, error) {
	return s.updateConfigByDefinition(ctx, tenantID, settingKeyMFA, config, updatedBy, ipAddress, userAgent)
}

func (s *securitySettingService) UpdatePasswordConfig(ctx context.Context, tenantID int64, config map[string]any, updatedBy int64, ipAddress, userAgent string) (*SecuritySettingServiceDataResult, error) {
	return s.updateConfigByDefinition(ctx, tenantID, settingKeyPassword, config, updatedBy, ipAddress, userAgent)
}

func (s *securitySettingService) UpdateSessionConfig(ctx context.Context, tenantID int64, config map[string]any, updatedBy int64, ipAddress, userAgent string) (*SecuritySettingServiceDataResult, error) {
	return s.updateConfigByDefinition(ctx, tenantID, settingKeySession, config, updatedBy, ipAddress, userAgent)
}

func (s *securitySettingService) UpdateThreatConfig(ctx context.Context, tenantID int64, config map[string]any, updatedBy int64, ipAddress, userAgent string) (*SecuritySettingServiceDataResult, error) {
	return s.updateConfigByDefinition(ctx, tenantID, settingKeyThreat, config, updatedBy, ipAddress, userAgent)
}

func (s *securitySettingService) UpdateLockoutConfig(ctx context.Context, tenantID int64, config map[string]any, updatedBy int64, ipAddress, userAgent string) (*SecuritySettingServiceDataResult, error) {
	return s.updateConfigByDefinition(ctx, tenantID, settingKeyLockout, config, updatedBy, ipAddress, userAgent)
}

func (s *securitySettingService) UpdateRegistrationConfig(ctx context.Context, tenantID int64, config map[string]any, updatedBy int64, ipAddress, userAgent string) (*SecuritySettingServiceDataResult, error) {
	return s.updateConfigByDefinition(ctx, tenantID, settingKeyRegistration, config, updatedBy, ipAddress, userAgent)
}

func (s *securitySettingService) UpdateTokenConfig(ctx context.Context, tenantID int64, config map[string]any, updatedBy int64, ipAddress, userAgent string) (*SecuritySettingServiceDataResult, error) {
	return s.updateConfigByDefinition(ctx, tenantID, settingKeyToken, config, updatedBy, ipAddress, userAgent)
}

func (s *securitySettingService) updateConfigByDefinition(ctx context.Context, tenantID int64, configType string, config map[string]any, updatedBy int64, ipAddress, userAgent string) (*SecuritySettingServiceDataResult, error) {
	def, ok := securityConfigDefinitions[configType]
	if !ok {
		return nil, apperror.NewValidation("invalid config type")
	}

	ctx, span := tracer.Start(ctx, def.spanUpdate)
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", tenantID))

	result, err := s.updateConfig(ctx, tenantID, def, config, updatedBy, ipAddress, userAgent)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, def.errUpdate)
		return nil, err
	}
	span.SetStatus(codes.Ok, "")
	return result, nil
}

func (s *securitySettingService) getOrCreateSecuritySetting(ctx context.Context, tenantID int64) (*SecuritySetting, error) {
	setting, err := s.securitySettingRepo.FindByTenantID(ctx, tenantID)
	if err != nil {
		return nil, err
	}

	if setting == nil {
		defaultSetting := NewDefaultSecuritySetting(tenantID)
		setting = &defaultSetting
		created, err := s.securitySettingRepo.Create(ctx, setting)
		if err != nil {
			return nil, err
		}
		return created, nil
	}
	ApplySecuritySettingDefaults(setting)

	return setting, nil
}

func (s *securitySettingService) updateConfig(ctx context.Context, tenantID int64, def securityConfigDefinition, config map[string]any, updatedBy int64, ipAddress, userAgent string) (*SecuritySettingServiceDataResult, error) {
	var updatedSetting *SecuritySetting

	err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		// Lock the row before reading it. Each section save rewrites all seven
		// config columns, so two concurrent saves of different sections
		// reverted one another (e.g. MFA switched back off) (DAT-013).
		if err := s.securitySettingRepo.LockByTenantID(txCtx, tenantID); err != nil {
			return err
		}

		// Get or create security setting
		setting, err := s.securitySettingRepo.FindByTenantID(txCtx, tenantID)
		if err != nil {
			return err
		}

		var oldConfigJSON datatypes.JSON
		var isNew bool

		if setting == nil {
			isNew = true
			defaultSetting := NewDefaultSecuritySetting(tenantID)
			setting = &defaultSetting
			setting.CreatedBy = &updatedBy
		} else {
			ApplySecuritySettingDefaults(setting)
		}

		oldConfigJSON = def.selectJSON(setting)
		normalized, err := NormalizeSecuritySettingConfig(def.key, jsonutil.JSONToMap(oldConfigJSON), config)
		if err != nil {
			return err
		}

		configBytes, err := json.Marshal(normalized)
		if err != nil {
			return err
		}
		newConfigJSON := datatypes.JSON(configBytes)

		def.assignJSON(setting, newConfigJSON)

		setting.UpdatedBy = &updatedBy

		// Save setting
		var saved *SecuritySetting
		if isNew {
			saved, err = s.securitySettingRepo.Create(txCtx, setting)
		} else {
			saved, err = s.securitySettingRepo.CreateOrUpdate(txCtx, setting)
		}
		if err != nil {
			return err
		}

		// Increment version
		if err := s.securitySettingRepo.IncrementVersion(txCtx, saved.SecuritySettingID); err != nil {
			return err
		}

		// Create audit record
		audit := &SecuritySettingsAudit{
			TenantID:          tenantID,
			SecuritySettingID: saved.SecuritySettingID,
			ChangeType:        "update_" + def.key + "_config",
			OldConfig:         oldConfigJSON,
			NewConfig:         newConfigJSON,
			IPAddress:         ptr.PtrOrNil(ipAddress),
			UserAgent:         ptr.PtrOrNil(userAgent),
			CreatedBy:         &updatedBy,
		}
		if _, err := s.securitySettingsAuditRepo.Create(txCtx, audit); err != nil {
			return err
		}

		updatedSetting = saved
		return nil
	})

	if err != nil {
		return nil, err
	}

	// Refresh to get updated version
	refreshed, err := s.securitySettingRepo.FindByUUID(ctx, updatedSetting.SecuritySettingUUID)
	if err != nil {
		return nil, err
	}

	return toSecuritySettingServiceDataResult(refreshed), nil
}
