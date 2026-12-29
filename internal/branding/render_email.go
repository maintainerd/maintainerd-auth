package branding

import (
	"context"
	"fmt"

	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
)

// EmailTemplateFinder reads the active templates RenderEmail chooses from;
// EmailTemplateRepository serves it.
type EmailTemplateFinder interface {
	FindByNameAndTenantID(ctx context.Context, name string, tenantID int64) (*EmailTemplate, error)
	FindByName(ctx context.Context, name string) (*EmailTemplate, error)
}

// RenderEmail renders the tenant's own active template, or the system tenant's
// when it has none (TEN-011).
func RenderEmail(ctx context.Context, templates EmailTemplateFinder, name string, tenantID int64, data any) (*email.RenderedEmail, error) {
	t, err := templates.FindByNameAndTenantID(ctx, name, tenantID)
	if err != nil || t == nil {
		t, err = templates.FindByName(ctx, name)
	}
	if err != nil {
		return nil, fmt.Errorf("find email template %q: %w", name, err)
	}
	if t == nil {
		return nil, fmt.Errorf("find email template %q: %w", name, email.ErrTemplateNotFound)
	}
	rendered, err := email.Render(
		email.StoredTemplate{Subject: t.Subject, BodyHTML: t.BodyHTML, BodyPlain: t.BodyPlain},
		email.BrandFrom(ctx, templates, tenantID), data)
	if err != nil {
		return nil, fmt.Errorf("render email template %q: %w", name, err)
	}
	return rendered, nil
}
