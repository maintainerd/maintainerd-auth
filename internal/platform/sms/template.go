package sms

import (
	"bytes"
	"context"
	"fmt"
	"text/template" // nosemgrep

	"github.com/redis/go-redis/v9"

	"github.com/maintainerd/maintainerd-auth/internal/platform/templatecache"
)

// TemplateCache holds SMS template sources per tenant and name.
type TemplateCache = templatecache.Cache[cachedTemplate]

type cachedTemplate struct {
	Message string `json:"message"`
}

// NewTemplateCache returns a cache over rdb, or nil (no cache) when rdb is nil.
func NewTemplateCache(rdb *redis.Client) *TemplateCache {
	return templatecache.New[cachedTemplate](rdb, "sms_tpl")
}

// RenderTemplate renders the tenant's active template. cache, when non-nil,
// holds the template source for a while; nil reads the database every time.
func RenderTemplate(ctx context.Context, m *Messenger, templateName string, tenantID int64, data any) (string, error) {
	if m == nil || m.templates == nil {
		return "", fmt.Errorf("messenger is nil")
	}

	row, err := fetchTemplate(ctx, m, templateName, tenantID)
	if err != nil {
		return "", err
	}

	tmpl, err := template.New("sms").Parse(row.Message)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func fetchTemplate(ctx context.Context, m *Messenger, name string, tenantID int64) (cachedTemplate, error) {
	return m.cache.Load(ctx, tenantID, name, func() (cachedTemplate, error) {
		message, found, err := m.templates.ActiveTemplate(ctx, tenantID, name)
		if err != nil {
			return cachedTemplate{}, err
		}
		if !found {
			return cachedTemplate{}, ErrTemplateNotFound
		}
		return cachedTemplate{Message: message}, nil
	})
}
