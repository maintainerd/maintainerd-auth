package email

import (
	"bytes"
	"context"
	"fmt"
	"html/template"
	texttemplate "text/template"

	"github.com/redis/go-redis/v9"

	"github.com/maintainerd/maintainerd-auth/internal/platform/templatecache"
)

// TemplateCache holds email template sources per tenant and name.
type TemplateCache = templatecache.Cache[cachedTemplate]

// NewTemplateCache returns a cache over rdb, or nil (no cache) when rdb is nil.
func NewTemplateCache(rdb *redis.Client) *TemplateCache {
	return templatecache.New[cachedTemplate](rdb, "email_tpl")
}

type RenderedEmail struct {
	Subject   string
	BodyHTML  string
	BodyPlain string
}

type cachedTemplate struct {
	Subject   string  `json:"subject"`
	BodyHTML  string  `json:"body_html"`
	BodyPlain *string `json:"body_plain,omitempty"`
}

// RenderTemplate renders the tenant's active template. cache, when non-nil,
// holds the template source for a while; nil reads the database every time.
func RenderTemplate(ctx context.Context, m *Mailer, templateName string, tenantID int64, data any) (*RenderedEmail, error) {
	if m == nil || m.templates == nil {
		return nil, fmt.Errorf("mailer is nil")
	}

	row, err := fetchTemplate(ctx, m, templateName, tenantID)
	if err != nil {
		return nil, err
	}
	return Render(*row, BrandFrom(ctx, m.templates, tenantID), data)
}

// Render fills a template with data and the tenant's brand. It is the only place an email body is
// rendered, so every sender gets the same escaping (ARC-005).
func Render(row StoredTemplate, brand Brand, data any) (*RenderedEmail, error) {
	values := withBrand(brand, data)
	htmlTmpl, err := template.New("html").Option("missingkey=error").Parse(row.BodyHTML)
	if err != nil {
		return nil, err
	}
	var htmlBuf bytes.Buffer
	if err := htmlTmpl.Execute(&htmlBuf, values); err != nil {
		return nil, err
	}

	var plainStr string
	if row.BodyPlain != nil && *row.BodyPlain != "" {
		// The plain part is not HTML: html/template escaped "&" in signed links
		// to "&amp;", which text-only clients then sent back verbatim (PLT-024).
		plainTmpl, err := texttemplate.New("plain").Option("missingkey=error").Parse(*row.BodyPlain)
		if err != nil {
			return nil, err
		}
		var plainBuf bytes.Buffer
		if err := plainTmpl.Execute(&plainBuf, values); err != nil {
			return nil, err
		}
		plainStr = plainBuf.String()
	}

	return &RenderedEmail{
		Subject:   row.Subject,
		BodyHTML:  htmlBuf.String(),
		BodyPlain: plainStr,
	}, nil
}

func fetchTemplate(ctx context.Context, m *Mailer, name string, tenantID int64) (*StoredTemplate, error) {
	source, err := m.cache.Load(ctx, tenantID, name, func() (cachedTemplate, error) {
		stored, err := m.templates.ActiveTemplate(ctx, tenantID, name)
		if err != nil {
			return cachedTemplate{}, err
		}
		if stored == nil {
			return cachedTemplate{}, ErrTemplateNotFound
		}
		return cachedTemplate(*stored), nil
	})
	if err != nil {
		return nil, err
	}
	row := StoredTemplate(source)
	return &row, nil
}
