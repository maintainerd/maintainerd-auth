package email

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	texttemplate "text/template"
	"time"

	"github.com/redis/go-redis/v9"
)

const emailTemplateCacheTTL = 15 * time.Minute

// TemplateCache holds template sources in Redis for emailTemplateCacheTTL, keyed
// per tenant and name. A nil *TemplateCache is valid: every render reads the
// database and Invalidate does nothing.
type TemplateCache struct {
	rdb *redis.Client
}

// NewTemplateCache returns a cache over rdb, or nil (no cache) when rdb is nil.
func NewTemplateCache(rdb *redis.Client) *TemplateCache {
	if rdb == nil {
		return nil
	}
	return &TemplateCache{rdb: rdb}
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

func emailTemplateCacheKey(tenantID int64, name string) string {
	return fmt.Sprintf("email_tpl:%d:%s", tenantID, name)
}

// RenderTemplate renders the tenant's active template. cache, when non-nil,
// holds the template source for a while; nil reads the database every time.
func RenderTemplate(m *Mailer, templateName string, tenantID int64, data any) (*RenderedEmail, error) {
	if m == nil || m.templates == nil {
		return nil, fmt.Errorf("mailer is nil")
	}

	row, err := fetchTemplate(m, templateName, tenantID)
	if err != nil {
		return nil, err
	}

	htmlTmpl, err := template.New("html").Parse(row.BodyHTML)
	if err != nil {
		return nil, err
	}
	var htmlBuf bytes.Buffer
	if err := htmlTmpl.Execute(&htmlBuf, data); err != nil {
		return nil, err
	}

	var plainStr string
	if row.BodyPlain != nil && *row.BodyPlain != "" {
		// The plain part is not HTML: html/template escaped "&" in signed links
		// to "&amp;", which text-only clients then sent back verbatim (PLT-024).
		plainTmpl, err := texttemplate.New("plain").Parse(*row.BodyPlain)
		if err != nil {
			return nil, err
		}
		var plainBuf bytes.Buffer
		if err := plainTmpl.Execute(&plainBuf, data); err != nil {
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

func fetchTemplate(m *Mailer, name string, tenantID int64) (*StoredTemplate, error) {
	ctx := context.Background()
	cache := m.cache
	cacheKey := emailTemplateCacheKey(tenantID, name)

	if cache != nil {
		cached, err := cache.rdb.Get(ctx, cacheKey).Bytes()
		if err == nil {
			var ct cachedTemplate
			if json.Unmarshal(cached, &ct) == nil {
				return &StoredTemplate{
					Subject:   ct.Subject,
					BodyHTML:  ct.BodyHTML,
					BodyPlain: ct.BodyPlain,
				}, nil
			}
		}
	}

	stored, err := m.templates.ActiveTemplate(ctx, tenantID, name)
	if err != nil {
		return nil, err
	}
	if stored == nil {
		return nil, ErrTemplateNotFound
	}
	row := *stored

	if cache != nil {
		ct := cachedTemplate(row)
		if b, err := json.Marshal(ct); err == nil {
			_ = cache.rdb.Set(ctx, cacheKey, b, emailTemplateCacheTTL).Err()
		}
	}

	return &row, nil
}

// Invalidate drops the cached source of a template after it changed.
func (c *TemplateCache) Invalidate(tenantID int64, name string) {
	if c == nil {
		return
	}
	_ = c.rdb.Del(context.Background(), emailTemplateCacheKey(tenantID, name)).Err()
}
