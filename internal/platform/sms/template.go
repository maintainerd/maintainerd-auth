package sms

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"text/template" // nosemgrep
	"time"

	"github.com/redis/go-redis/v9"
)

const smsTemplateCacheTTL = 15 * time.Minute

// TemplateCache holds template sources in Redis for smsTemplateCacheTTL, keyed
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

type smsTemplateRow struct {
	Message string `gorm:"column:message"`
}

type cachedSMSTemplate struct {
	Message string `json:"message"`
}

func smsTemplateCacheKey(tenantID int64, name string) string {
	return fmt.Sprintf("sms_tpl:%d:%s", tenantID, name)
}

// RenderTemplate renders the tenant's active template. cache, when non-nil,
// holds the template source for a while; nil reads the database every time.
func RenderTemplate(m *Messenger, templateName string, tenantID int64, data any) (string, error) {
	if m == nil || m.templates == nil {
		return "", fmt.Errorf("messenger is nil")
	}

	row, err := fetchSMSTemplate(m, templateName, tenantID)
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

func fetchSMSTemplate(m *Messenger, name string, tenantID int64) (*smsTemplateRow, error) {
	ctx := context.Background()
	cache := m.cache
	cacheKey := smsTemplateCacheKey(tenantID, name)

	if cache != nil {
		cached, err := cache.rdb.Get(ctx, cacheKey).Bytes()
		if err == nil {
			var ct cachedSMSTemplate
			if json.Unmarshal(cached, &ct) == nil {
				return &smsTemplateRow{Message: ct.Message}, nil
			}
		}
	}

	message, found, err := m.templates.ActiveTemplate(ctx, tenantID, name)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, ErrTemplateNotFound
	}
	row := smsTemplateRow{Message: message}

	if cache != nil {
		ct := cachedSMSTemplate(row)
		if b, err := json.Marshal(ct); err == nil {
			_ = cache.rdb.Set(ctx, cacheKey, b, smsTemplateCacheTTL).Err()
		}
	}

	return &row, nil
}

// Invalidate drops the cached source of a template after it changed.
func (c *TemplateCache) Invalidate(tenantID int64, name string) {
	if c == nil {
		return
	}
	_ = c.rdb.Del(context.Background(), smsTemplateCacheKey(tenantID, name)).Err()
}
