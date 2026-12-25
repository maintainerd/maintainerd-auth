package sms

import (
	"context"
	"errors"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/templatecache"
)

// fakeTemplates is a TemplateSource over a name -> message map; it counts reads.
type fakeTemplates struct {
	messages map[string]string
	err      error
	calls    int
	tenant   int64
}

func (f *fakeTemplates) ActiveTemplate(_ context.Context, tenantID int64, name string) (string, bool, error) {
	f.calls++
	f.tenant = tenantID
	if f.err != nil {
		return "", false, f.err
	}
	m, ok := f.messages[name]
	return m, ok, nil
}

// withRedis starts a miniredis-backed template cache for one test.
func withRedis(t *testing.T) (*miniredis.Miniredis, *TemplateCache) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	return mr, NewTemplateCache(rdb)
}

func TestRenderTemplate(t *testing.T) {
	data := map[string]string{"Code": "123456"}
	msg := func(m string) *Messenger {
		return NewMessenger(nil, &fakeTemplates{messages: map[string]string{"sms:login:otp": m}}, nil)
	}

	t.Run("nil messenger", func(t *testing.T) {
		_, err := RenderTemplate(context.Background(), nil, "sms:login:otp", 7, data)
		require.EqualError(t, err, "messenger is nil")
	})

	t.Run("renders the tenant's active template from the source", func(t *testing.T) {
		src := &fakeTemplates{messages: map[string]string{"sms:login:otp": "Your code is {{.Code}}"}}
		got, err := RenderTemplate(context.Background(), NewMessenger(nil, src, nil), "sms:login:otp", 7, data)
		require.NoError(t, err)
		assert.Equal(t, "Your code is 123456", got)
		assert.Equal(t, int64(7), src.tenant)
	})

	t.Run("template not found", func(t *testing.T) {
		_, err := RenderTemplate(context.Background(), msg("x"), "sms:missing", 7, data)
		require.ErrorIs(t, err, ErrTemplateNotFound)
	})

	t.Run("source error", func(t *testing.T) {
		boom := errors.New("db down")
		_, err := RenderTemplate(context.Background(), NewMessenger(nil, &fakeTemplates{err: boom}, nil), "sms:login:otp", 7, data)
		require.ErrorIs(t, err, boom)
	})

	t.Run("template that does not parse", func(t *testing.T) {
		_, err := RenderTemplate(context.Background(), msg("Your code is {{.Code"), "sms:login:otp", 7, data)
		require.Error(t, err)
	})

	t.Run("template that fails to execute", func(t *testing.T) {
		_, err := RenderTemplate(context.Background(), msg("{{.Code.Missing}}"), "sms:login:otp", 7, data)
		require.Error(t, err)
	})

	t.Run("source hit is cached per tenant and name", func(t *testing.T) {
		mr, cache := withRedis(t)
		got, err := RenderTemplate(context.Background(), NewMessenger(nil, &fakeTemplates{messages: map[string]string{"sms:login:otp": "Code {{.Code}}"}}, cache), "sms:login:otp", 7, data)
		require.NoError(t, err)
		assert.Equal(t, "Code 123456", got)

		cached, err := mr.Get("sms_tpl:7:sms:login:otp")
		require.NoError(t, err)
		assert.JSONEq(t, `{"message":"Code {{.Code}}"}`, cached)
		assert.Equal(t, templatecache.TTL, mr.TTL("sms_tpl:7:sms:login:otp"))
	})

	t.Run("cache hit skips the source", func(t *testing.T) {
		mr, cache := withRedis(t)
		require.NoError(t, mr.Set("sms_tpl:7:sms:login:otp", `{"message":"Cached {{.Code}}"}`))
		src := &fakeTemplates{}
		got, err := RenderTemplate(context.Background(), NewMessenger(nil, src, cache), "sms:login:otp", 7, data)
		require.NoError(t, err)
		assert.Equal(t, "Cached 123456", got)
		assert.Zero(t, src.calls, "no read on a cache hit")
	})

	t.Run("corrupt cache entry falls back to the source", func(t *testing.T) {
		mr, cache := withRedis(t)
		require.NoError(t, mr.Set("sms_tpl:7:sms:login:otp", "not json"))
		got, err := RenderTemplate(context.Background(), NewMessenger(nil, &fakeTemplates{messages: map[string]string{"sms:login:otp": "Fresh {{.Code}}"}}, cache), "sms:login:otp", 7, data)
		require.NoError(t, err)
		assert.Equal(t, "Fresh 123456", got)
	})
}

func TestInvalidateTemplateCache(t *testing.T) {
	t.Run("deletes only the named tenant's entry", func(t *testing.T) {
		mr, rdb := withRedis(t)
		require.NoError(t, mr.Set("sms_tpl:7:sms:login:otp", "a"))
		require.NoError(t, mr.Set("sms_tpl:8:sms:login:otp", "b"))

		rdb.Invalidate(7, "sms:login:otp")

		assert.False(t, mr.Exists("sms_tpl:7:sms:login:otp"))
		assert.True(t, mr.Exists("sms_tpl:8:sms:login:otp"), "another tenant's cache is untouched")
	})
	t.Run("no redis is a no-op", func(t *testing.T) {
		assert.NotPanics(t, func() { (*TemplateCache)(nil).Invalidate(7, "sms:login:otp") })
	})
}
