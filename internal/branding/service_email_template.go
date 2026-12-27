package branding

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

type EmailTemplateServiceDataResult struct {
	EmailTemplateUUID uuid.UUID
	Name              string
	Subject           string
	BodyHTML          string
	BodyPlain         *string
	ParametersDoc     *string
	Status            string
	IsDefault         bool
	IsSystem          bool
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

type EmailTemplateServiceListResult struct {
	Data       []EmailTemplateServiceDataResult
	Total      int64
	Page       int
	Limit      int
	TotalPages int
}

type EmailTemplateService interface {
	email.TemplateSource
	GetAll(ctx context.Context, tenantID int64, name *string, status []string, isDefault, isSystem *bool, page, limit int, sortBy, sortOrder string) (*EmailTemplateServiceListResult, error)
	GetByUUID(ctx context.Context, emailTemplateUUID uuid.UUID, tenantID int64) (*EmailTemplateServiceDataResult, error)
	Create(ctx context.Context, tenantID int64, name, subject, bodyHTML string, bodyPlain *string, status string, isDefault bool) (*EmailTemplateServiceDataResult, error)
	Update(ctx context.Context, emailTemplateUUID uuid.UUID, tenantID int64, subject, bodyHTML string, bodyPlain *string, status string) (*EmailTemplateServiceDataResult, error)
	UpdateStatus(ctx context.Context, emailTemplateUUID uuid.UUID, tenantID int64, status string) (*EmailTemplateServiceDataResult, error)
	Delete(ctx context.Context, emailTemplateUUID uuid.UUID, tenantID int64) (*EmailTemplateServiceDataResult, error)
}

type emailTemplateService struct {
	emailTemplateRepo EmailTemplateRepository
	cache             *email.TemplateCache
	audit             *auditlog.Recorder
}

// NewEmailTemplateService creates a new EmailTemplateService. cache is the
// render-side template cache a change invalidates (nil: none). The audit recorder is
// required: every template change records its own audit row (ARC-002).
func NewEmailTemplateService(emailTemplateRepo EmailTemplateRepository, cache *email.TemplateCache, audit *auditlog.Recorder) (EmailTemplateService, error) {
	if audit == nil {
		return nil, errors.New("branding: email_template service needs an audit recorder")
	}
	return &emailTemplateService{emailTemplateRepo: emailTemplateRepo, cache: cache, audit: audit}, nil
}

// emailTemplateSnapshot is the audited view of a template.
func emailTemplateSnapshot(t *EmailTemplate) map[string]any {
	return map[string]any{
		"name": t.Name, "subject": t.Subject, "body_html": t.BodyHTML, "body_plain": t.BodyPlain,
		"status": t.Status, "is_default": t.IsDefault,
	}
}

func (s *emailTemplateService) record(ctx context.Context, tenantID int64, action string, t *EmailTemplate, change auditlog.Change) {
	s.audit.Record(ctx, auditlog.Event{
		TenantID: tenantID, Action: "email_template." + action, ResourceType: "email_template",
		ResourceID: t.EmailTemplateUUID.String(), ResourceUUID: &t.EmailTemplateUUID, Change: change,
	})
}

func (s *emailTemplateService) GetAll(ctx context.Context, tenantID int64, name *string, status []string, isDefault, isSystem *bool, page, limit int, sortBy, sortOrder string) (*EmailTemplateServiceListResult, error) {
	ctx, span := tracer.Start(ctx, "emailTemplate.list")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", tenantID))

	filter := EmailTemplateRepositoryGetFilter{
		Name:      name,
		Status:    status,
		TenantID:  &tenantID,
		IsDefault: isDefault,
		IsSystem:  isSystem,
		Page:      page,
		Limit:     limit,
		SortBy:    sortBy,
		SortOrder: sortOrder,
	}

	result, err := s.emailTemplateRepo.FindPaginated(ctx, filter)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to list email templates")
		return nil, err
	}

	data := make([]EmailTemplateServiceDataResult, len(result.Data))
	for i, template := range result.Data {
		data[i] = toEmailTemplateServiceDataResult(&template)
	}

	span.SetStatus(codes.Ok, "")
	return &EmailTemplateServiceListResult{
		Data:       data,
		Total:      result.Total,
		Page:       result.Page,
		Limit:      result.Limit,
		TotalPages: result.TotalPages,
	}, nil
}

func (s *emailTemplateService) GetByUUID(ctx context.Context, emailTemplateUUID uuid.UUID, tenantID int64) (*EmailTemplateServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "emailTemplate.get")
	defer span.End()
	span.SetAttributes(
		attribute.String("email_template.uuid", emailTemplateUUID.String()),
		attribute.Int64("tenant.id", tenantID),
	)

	template, err := s.emailTemplateRepo.FindByUUIDAndTenantID(ctx, emailTemplateUUID, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to fetch email template")
		return nil, err
	}

	if template == nil {
		span.SetStatus(codes.Error, "email template not found")
		return nil, apperror.NewNotFound("email template")
	}

	span.SetStatus(codes.Ok, "")
	result := toEmailTemplateServiceDataResult(template)
	return &result, nil
}

func (s *emailTemplateService) Create(ctx context.Context, tenantID int64, name, subject, bodyHTML string, bodyPlain *string, status string, isDefault bool) (*EmailTemplateServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "emailTemplate.create")
	defer span.End()
	span.SetAttributes(
		attribute.Int64("tenant.id", tenantID),
		attribute.String("email_template.name", name),
	)

	template := &EmailTemplate{
		TenantID:  tenantID,
		Name:      name,
		Subject:   subject,
		BodyHTML:  bodyHTML,
		BodyPlain: bodyPlain,
		Status:    status,
		IsDefault: isDefault,
		IsSystem:  false,
	}

	var createdTemplate *EmailTemplate
	err := s.audit.InTx(ctx, func(ctx context.Context) error {
		var err error
		if createdTemplate, err = s.emailTemplateRepo.Create(ctx, template); err != nil {
			return err
		}
		s.record(ctx, tenantID, "create", createdTemplate, auditlog.Change{After: emailTemplateSnapshot(createdTemplate)})
		return nil
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to create email template")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	result := toEmailTemplateServiceDataResult(createdTemplate)
	return &result, nil
}

func (s *emailTemplateService) Update(ctx context.Context, emailTemplateUUID uuid.UUID, tenantID int64, subject, bodyHTML string, bodyPlain *string, status string) (*EmailTemplateServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "emailTemplate.update")
	defer span.End()
	span.SetAttributes(
		attribute.String("email_template.uuid", emailTemplateUUID.String()),
		attribute.Int64("tenant.id", tenantID),
	)

	template, err := s.emailTemplateRepo.FindByUUIDAndTenantID(ctx, emailTemplateUUID, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to fetch email template")
		return nil, err
	}

	if template == nil {
		span.SetStatus(codes.Error, "email template not found")
		return nil, apperror.NewNotFound("email template")
	}

	// Prevent updating system templates
	if template.IsSystem {
		span.SetStatus(codes.Error, "cannot update system email template")
		return nil, apperror.NewValidation("cannot update system email template")
	}

	plain := ""
	if bodyPlain != nil {
		plain = *bodyPlain
	}
	if err := checkTemplateParameters(template.Name, template.ParametersDoc,
		templatePart{field: "body_html", text: bodyHTML, html: true},
		templatePart{field: "body_plain", text: plain}); err != nil {
		span.SetStatus(codes.Error, "template parameters")
		return nil, err
	}

	before := emailTemplateSnapshot(template)
	template.Subject = subject
	template.BodyHTML = bodyHTML
	template.BodyPlain = bodyPlain
	template.Status = status

	var updatedTemplate *EmailTemplate
	err = s.audit.InTx(ctx, func(ctx context.Context) error {
		var err error
		if updatedTemplate, err = s.emailTemplateRepo.UpdateByUUID(ctx, emailTemplateUUID, template); err != nil {
			return err
		}
		s.record(ctx, tenantID, "update", updatedTemplate, auditlog.Change{Before: before, After: emailTemplateSnapshot(updatedTemplate)})
		return nil
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to update email template")
		return nil, err
	}

	s.cache.Invalidate(tenantID, template.Name)

	span.SetStatus(codes.Ok, "")
	result := toEmailTemplateServiceDataResult(updatedTemplate)
	return &result, nil
}

func (s *emailTemplateService) UpdateStatus(ctx context.Context, emailTemplateUUID uuid.UUID, tenantID int64, status string) (*EmailTemplateServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "emailTemplate.updateStatus")
	defer span.End()
	span.SetAttributes(
		attribute.String("email_template.uuid", emailTemplateUUID.String()),
		attribute.Int64("tenant.id", tenantID),
	)

	template, err := s.emailTemplateRepo.FindByUUIDAndTenantID(ctx, emailTemplateUUID, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to fetch email template")
		return nil, err
	}

	if template == nil {
		span.SetStatus(codes.Error, "email template not found")
		return nil, apperror.NewNotFound("email template")
	}

	// Prevent updating system templates
	if template.IsSystem {
		span.SetStatus(codes.Error, "cannot update status of system email template")
		return nil, apperror.NewValidation("cannot update status of system email template")
	}

	before := emailTemplateSnapshot(template)
	template.Status = status

	var updatedTemplate *EmailTemplate
	err = s.audit.InTx(ctx, func(ctx context.Context) error {
		var err error
		if updatedTemplate, err = s.emailTemplateRepo.UpdateByUUID(ctx, emailTemplateUUID, template); err != nil {
			return err
		}
		s.record(ctx, tenantID, "set_status", updatedTemplate, auditlog.Change{Before: map[string]any{"status": before["status"]}, After: map[string]any{"status": updatedTemplate.Status}})
		return nil
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to update email template status")
		return nil, err
	}

	s.cache.Invalidate(tenantID, template.Name)

	span.SetStatus(codes.Ok, "")
	result := toEmailTemplateServiceDataResult(updatedTemplate)
	return &result, nil
}

func (s *emailTemplateService) Delete(ctx context.Context, emailTemplateUUID uuid.UUID, tenantID int64) (*EmailTemplateServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "emailTemplate.delete")
	defer span.End()
	span.SetAttributes(
		attribute.String("email_template.uuid", emailTemplateUUID.String()),
		attribute.Int64("tenant.id", tenantID),
	)

	template, err := s.emailTemplateRepo.FindByUUIDAndTenantID(ctx, emailTemplateUUID, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to fetch email template")
		return nil, err
	}

	if template == nil {
		span.SetStatus(codes.Error, "email template not found")
		return nil, apperror.NewNotFound("email template")
	}

	// Prevent deleting system templates
	if template.IsSystem {
		span.SetStatus(codes.Error, "cannot delete system email template")
		return nil, apperror.NewValidation("cannot delete system email template")
	}

	err = s.audit.InTx(ctx, func(ctx context.Context) error {
		if err := s.emailTemplateRepo.DeleteByUUID(ctx, emailTemplateUUID); err != nil {
			return err
		}
		s.record(ctx, tenantID, "delete", template, auditlog.Change{Before: emailTemplateSnapshot(template)})
		return nil
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to delete email template")
		return nil, err
	}
	// A deleted override must stop rendering now, not after the cache TTL (DAT-009).
	s.cache.Invalidate(tenantID, template.Name)

	span.SetStatus(codes.Ok, "")
	result := toEmailTemplateServiceDataResult(template)
	return &result, nil
}

// Helper function to convert model to service data result
func toEmailTemplateServiceDataResult(template *EmailTemplate) EmailTemplateServiceDataResult {
	return EmailTemplateServiceDataResult{
		EmailTemplateUUID: template.EmailTemplateUUID,
		Name:              template.Name,
		Subject:           template.Subject,
		BodyHTML:          template.BodyHTML,
		BodyPlain:         template.BodyPlain,
		ParametersDoc:     template.ParametersDoc,
		Status:            template.Status,
		IsDefault:         template.IsDefault,
		IsSystem:          template.IsSystem,
		CreatedAt:         template.CreatedAt,
		UpdatedAt:         template.UpdatedAt,
	}
}

// ActiveTemplate implements email.TemplateSource: the tenant's active
// template of that name, or nil, nil when there is none.
func (s *emailTemplateService) ActiveTemplate(ctx context.Context, tenantID int64, name string) (*email.StoredTemplate, error) {
	t, err := s.emailTemplateRepo.FindByNameAndTenantID(ctx, name, tenantID)
	if err != nil || t == nil {
		return nil, err
	}
	return &email.StoredTemplate{Subject: t.Subject, BodyHTML: t.BodyHTML, BodyPlain: t.BodyPlain}, nil
}
