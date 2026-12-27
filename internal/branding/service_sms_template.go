package branding

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/sms"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

type SMSTemplateServiceDataResult struct {
	SMSTemplateUUID uuid.UUID
	Name            string
	Description     *string
	Message         string
	ParametersDoc   *string
	Status          string
	IsDefault       bool
	IsSystem        bool
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type SMSTemplateServiceListResult struct {
	Data       []SMSTemplateServiceDataResult
	Total      int64
	Page       int
	Limit      int
	TotalPages int
}

type SMSTemplateService interface {
	sms.TemplateSource
	GetAll(ctx context.Context, tenantID int64, name *string, status []string, isDefault, isSystem *bool, page, limit int, sortBy, sortOrder string) (*SMSTemplateServiceListResult, error)
	GetByUUID(ctx context.Context, uuid uuid.UUID, tenantID int64) (*SMSTemplateServiceDataResult, error)
	Create(ctx context.Context, tenantID int64, name string, description *string, message string, status string) (*SMSTemplateServiceDataResult, error)
	Update(ctx context.Context, uuid uuid.UUID, tenantID int64, description *string, message string, status string) (*SMSTemplateServiceDataResult, error)
	UpdateStatus(ctx context.Context, uuid uuid.UUID, tenantID int64, status string) (*SMSTemplateServiceDataResult, error)
	Delete(ctx context.Context, uuid uuid.UUID, tenantID int64) (*SMSTemplateServiceDataResult, error)
}

type smsTemplateService struct {
	smsTemplateRepo SMSTemplateRepository
	cache           *sms.TemplateCache
	audit           *auditlog.Recorder
}

// NewSMSTemplateService creates a new SMSTemplateService. cache is the
// render-side template cache a change invalidates (nil: none). The audit recorder is
// required: every template change records its own audit row (ARC-002).
func NewSMSTemplateService(smsTemplateRepo SMSTemplateRepository, cache *sms.TemplateCache, audit *auditlog.Recorder) (SMSTemplateService, error) {
	if audit == nil {
		return nil, errors.New("branding: sms_template service needs an audit recorder")
	}
	return &smsTemplateService{smsTemplateRepo: smsTemplateRepo, cache: cache, audit: audit}, nil
}

// smsTemplateSnapshot is the audited view of a template.
func smsTemplateSnapshot(t *SMSTemplate) map[string]any {
	return map[string]any{
		"name": t.Name, "description": t.Description, "message": t.Message,
		"status": t.Status, "is_default": t.IsDefault,
	}
}

func (s *smsTemplateService) record(ctx context.Context, tenantID int64, action string, t *SMSTemplate, change auditlog.Change) {
	s.audit.Record(ctx, auditlog.Event{
		TenantID: tenantID, Action: "sms_template." + action, ResourceType: "sms_template",
		ResourceID: t.SMSTemplateUUID.String(), ResourceUUID: &t.SMSTemplateUUID, Change: change,
	})
}

func (s *smsTemplateService) GetAll(ctx context.Context, tenantID int64, name *string, status []string, isDefault, isSystem *bool, page, limit int, sortBy, sortOrder string) (*SMSTemplateServiceListResult, error) {
	ctx, span := tracer.Start(ctx, "smsTemplate.list")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", tenantID))

	filter := SMSTemplateRepositoryGetFilter{
		TenantID:  &tenantID,
		Name:      name,
		Status:    status,
		IsDefault: isDefault,
		IsSystem:  isSystem,
		Page:      page,
		Limit:     limit,
		SortBy:    sortBy,
		SortOrder: sortOrder,
	}

	result, err := s.smsTemplateRepo.FindPaginated(ctx, filter)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "list sms templates failed")
		return nil, err
	}

	data := make([]SMSTemplateServiceDataResult, len(result.Data))
	for i, template := range result.Data {
		data[i] = toSMSTemplateServiceDataResult(&template)
	}

	span.SetStatus(codes.Ok, "")
	return &SMSTemplateServiceListResult{
		Data:       data,
		Total:      result.Total,
		Page:       result.Page,
		Limit:      result.Limit,
		TotalPages: result.TotalPages,
	}, nil
}

func (s *smsTemplateService) GetByUUID(ctx context.Context, smsTemplateUUID uuid.UUID, tenantID int64) (*SMSTemplateServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "smsTemplate.getByUUID")
	defer span.End()
	span.SetAttributes(attribute.String("smsTemplate.uuid", smsTemplateUUID.String()), attribute.Int64("tenant.id", tenantID))

	template, err := s.smsTemplateRepo.FindByUUIDAndTenantID(ctx, smsTemplateUUID.String(), tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "get sms template failed")
		return nil, err
	}

	if template == nil {
		span.SetStatus(codes.Error, "sms template not found")
		return nil, apperror.NewNotFound("SMS template")
	}

	span.SetStatus(codes.Ok, "")
	result := toSMSTemplateServiceDataResult(template)
	return &result, nil
}

func (s *smsTemplateService) Create(ctx context.Context, tenantID int64, name string, description *string, message string, status string) (*SMSTemplateServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "smsTemplate.create")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", tenantID))

	template := &SMSTemplate{
		TenantID:    tenantID,
		Name:        name,
		Description: description,
		Message:     message,
		Status:      status,
		IsDefault:   false,
		IsSystem:    false,
	}

	var createdTemplate *SMSTemplate
	err := s.audit.InTx(ctx, func(ctx context.Context) error {
		var err error
		if createdTemplate, err = s.smsTemplateRepo.Create(ctx, template); err != nil {
			return err
		}
		s.record(ctx, tenantID, "create", createdTemplate, auditlog.Change{After: smsTemplateSnapshot(createdTemplate)})
		return nil
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "create sms template failed")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	result := toSMSTemplateServiceDataResult(createdTemplate)
	return &result, nil
}

func (s *smsTemplateService) Update(ctx context.Context, smsTemplateUUID uuid.UUID, tenantID int64, description *string, message string, status string) (*SMSTemplateServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "smsTemplate.update")
	defer span.End()
	span.SetAttributes(attribute.String("smsTemplate.uuid", smsTemplateUUID.String()), attribute.Int64("tenant.id", tenantID))

	template, err := s.smsTemplateRepo.FindByUUIDAndTenantID(ctx, smsTemplateUUID.String(), tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "update sms template failed")
		return nil, err
	}

	if template == nil {
		span.SetStatus(codes.Error, "sms template not found")
		return nil, apperror.NewNotFound("SMS template")
	}

	if template.IsSystem {
		span.SetStatus(codes.Error, "cannot update system SMS template")
		return nil, apperror.NewValidation("cannot update system SMS template")
	}

	if err := checkTemplateParameters(template.Name, template.ParametersDoc, templatePart{field: "message", text: message}); err != nil {
		span.SetStatus(codes.Error, "template parameters")
		return nil, err
	}

	before := smsTemplateSnapshot(template)
	template.Description = description
	template.Message = message
	template.Status = status

	var updatedTemplate *SMSTemplate
	err = s.audit.InTx(ctx, func(ctx context.Context) error {
		var err error
		if updatedTemplate, err = s.smsTemplateRepo.UpdateByUUID(ctx, smsTemplateUUID, template); err != nil {
			return err
		}
		s.record(ctx, tenantID, "update", updatedTemplate, auditlog.Change{Before: before, After: smsTemplateSnapshot(updatedTemplate)})
		return nil
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "update sms template failed")
		return nil, err
	}

	s.cache.Invalidate(tenantID, template.Name)

	span.SetStatus(codes.Ok, "")
	result := toSMSTemplateServiceDataResult(updatedTemplate)
	return &result, nil
}

func (s *smsTemplateService) UpdateStatus(ctx context.Context, smsTemplateUUID uuid.UUID, tenantID int64, status string) (*SMSTemplateServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "smsTemplate.updateStatus")
	defer span.End()
	span.SetAttributes(attribute.String("smsTemplate.uuid", smsTemplateUUID.String()), attribute.Int64("tenant.id", tenantID))

	template, err := s.smsTemplateRepo.FindByUUIDAndTenantID(ctx, smsTemplateUUID.String(), tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "update sms template status failed")
		return nil, err
	}

	if template == nil {
		span.SetStatus(codes.Error, "sms template not found")
		return nil, apperror.NewNotFound("SMS template")
	}

	// Prevent updating system templates
	if template.IsSystem {
		span.SetStatus(codes.Error, "cannot update status of system SMS template")
		return nil, apperror.NewValidation("cannot update status of system SMS template")
	}

	before := smsTemplateSnapshot(template)
	template.Status = status

	var updatedTemplate *SMSTemplate
	err = s.audit.InTx(ctx, func(ctx context.Context) error {
		var err error
		if updatedTemplate, err = s.smsTemplateRepo.UpdateByUUID(ctx, smsTemplateUUID, template); err != nil {
			return err
		}
		s.record(ctx, tenantID, "set_status", updatedTemplate, auditlog.Change{Before: map[string]any{"status": before["status"]}, After: map[string]any{"status": updatedTemplate.Status}})
		return nil
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "update sms template status failed")
		return nil, err
	}

	s.cache.Invalidate(tenantID, template.Name)

	span.SetStatus(codes.Ok, "")
	result := toSMSTemplateServiceDataResult(updatedTemplate)
	return &result, nil
}

func (s *smsTemplateService) Delete(ctx context.Context, smsTemplateUUID uuid.UUID, tenantID int64) (*SMSTemplateServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "smsTemplate.delete")
	defer span.End()
	span.SetAttributes(attribute.String("smsTemplate.uuid", smsTemplateUUID.String()), attribute.Int64("tenant.id", tenantID))

	template, err := s.smsTemplateRepo.FindByUUIDAndTenantID(ctx, smsTemplateUUID.String(), tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "delete sms template failed")
		return nil, err
	}

	if template == nil {
		span.SetStatus(codes.Error, "sms template not found")
		return nil, apperror.NewNotFound("SMS template")
	}

	// Prevent deleting system templates
	if template.IsSystem {
		span.SetStatus(codes.Error, "cannot delete system SMS template")
		return nil, apperror.NewValidation("cannot delete system SMS template")
	}

	err = s.audit.InTx(ctx, func(ctx context.Context) error {
		if err := s.smsTemplateRepo.DeleteByUUID(ctx, smsTemplateUUID); err != nil {
			return err
		}
		s.record(ctx, tenantID, "delete", template, auditlog.Change{Before: smsTemplateSnapshot(template)})
		return nil
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "delete sms template failed")
		return nil, err
	}
	// A deleted override must stop rendering now, not after the cache TTL (DAT-009).
	s.cache.Invalidate(tenantID, template.Name)

	span.SetStatus(codes.Ok, "")
	result := toSMSTemplateServiceDataResult(template)
	return &result, nil
}

// Helper function to convert model to service data result
func toSMSTemplateServiceDataResult(template *SMSTemplate) SMSTemplateServiceDataResult {
	return SMSTemplateServiceDataResult{
		SMSTemplateUUID: template.SMSTemplateUUID,
		Name:            template.Name,
		Description:     template.Description,
		Message:         template.Message,
		ParametersDoc:   template.ParametersDoc,
		Status:          template.Status,
		IsDefault:       template.IsDefault,
		IsSystem:        template.IsSystem,
		CreatedAt:       template.CreatedAt,
		UpdatedAt:       template.UpdatedAt,
	}
}

// ActiveTemplate implements sms.TemplateSource: the message of the tenant's
// active template of that name.
func (s *smsTemplateService) ActiveTemplate(ctx context.Context, tenantID int64, name string) (string, bool, error) {
	t, err := s.smsTemplateRepo.FindByNameAndTenantID(ctx, name, tenantID)
	if err != nil || t == nil {
		return "", false, err
	}
	return t.Message, true, nil
}
