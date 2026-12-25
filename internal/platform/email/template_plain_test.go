package email

import (
	"context"
	"errors"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeTemplates is a TemplateSource over a name -> template map; it counts reads.
type fakeTemplates struct {
	byName map[string]*StoredTemplate
	err    error
	calls  int
	tenant int64
}

func (f *fakeTemplates) ActiveTemplate(_ context.Context, tenantID int64, name string) (*StoredTemplate, error) {
	f.calls++
	f.tenant = tenantID
	return f.byName[name], f.err
}

func newRedisCache(t *testing.T) (*miniredis.Miniredis, *TemplateCache) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	return mr, NewTemplateCache(rdb)
}

// PLT-024: the plain-text part must carry the signed link byte for byte; the
// HTML part stays contextually escaped.
func TestRenderTemplate_PlainPartIsNotHTMLEscaped(t *testing.T) {
	mr, cache := newRedisCache(t)
	require.NoError(t, mr.Set("email_tpl:1:magic",
		`{"subject":"s","body_html":"<a href=\"{{.URL}}\">go</a>","body_plain":"Open {{.URL}}"}`))

	src := &fakeTemplates{} // cache hit: no read expected
	link := "https://id.example.com/magic-link?client_id=abc&expires=1760000000&sig=AbC-_%3D&token=xyz"
	out, err := RenderTemplate(context.Background(), NewMailer(nil, src, cache), "magic", 1, map[string]string{"URL": link})
	require.NoError(t, err)
	assert.Equal(t, "Open "+link, out.BodyPlain)
	assert.Contains(t, out.BodyHTML, "client_id=abc&amp;expires=")
	assert.Zero(t, src.calls)
}

func TestRenderTemplate(t *testing.T) {
	plain := "Hi {{.Name}}"
	tpl := &StoredTemplate{Subject: "S", BodyHTML: "<p>{{.Name}}</p>", BodyPlain: &plain}
	data := map[string]string{"Name": "Ana"}

	t.Run("nil mailer", func(t *testing.T) {
		_, err := RenderTemplate(context.Background(), nil, "t", 7, data)
		require.EqualError(t, err, "mailer is nil")
	})
	t.Run("renders from the source", func(t *testing.T) {
		src := &fakeTemplates{byName: map[string]*StoredTemplate{"t": tpl}}
		out, err := RenderTemplate(context.Background(), NewMailer(nil, src, nil), "t", 7, data)
		require.NoError(t, err)
		assert.Equal(t, "S", out.Subject)
		assert.Equal(t, "<p>Ana</p>", out.BodyHTML)
		assert.Equal(t, "Hi Ana", out.BodyPlain)
		assert.Equal(t, int64(7), src.tenant)
	})
	t.Run("no plain part", func(t *testing.T) {
		src := &fakeTemplates{byName: map[string]*StoredTemplate{"t": {Subject: "S", BodyHTML: "x"}}}
		out, err := RenderTemplate(context.Background(), NewMailer(nil, src, nil), "t", 7, data)
		require.NoError(t, err)
		assert.Empty(t, out.BodyPlain)
	})
	t.Run("missing template", func(t *testing.T) {
		_, err := RenderTemplate(context.Background(), NewMailer(nil, &fakeTemplates{}, nil), "t", 7, data)
		require.ErrorIs(t, err, ErrTemplateNotFound)
	})
	t.Run("source error", func(t *testing.T) {
		boom := errors.New("down")
		_, err := RenderTemplate(context.Background(), NewMailer(nil, &fakeTemplates{err: boom}, nil), "t", 7, data)
		require.ErrorIs(t, err, boom)
	})
	t.Run("bad templates", func(t *testing.T) {
		bad := "{{.Name"
		for name, st := range map[string]*StoredTemplate{
			"html parse":    {BodyHTML: "{{.Name"},
			"html execute":  {BodyHTML: "{{.Name.X.Y}}"},
			"plain parse":   {BodyHTML: "x", BodyPlain: &bad},
			"plain execute": {BodyHTML: "x", BodyPlain: ptr("{{.Name.X.Y}}")},
		} {
			_, err := RenderTemplate(context.Background(), NewMailer(nil, &fakeTemplates{byName: map[string]*StoredTemplate{"t": st}}, nil), "t", 7, data)
			require.Error(t, err, name)
		}
	})
	t.Run("source hit is cached, corrupt cache falls back", func(t *testing.T) {
		mr, cache := newRedisCache(t)
		src := &fakeTemplates{byName: map[string]*StoredTemplate{"t": tpl}}
		m := NewMailer(nil, src, cache)
		_, err := RenderTemplate(context.Background(), m, "t", 7, data)
		require.NoError(t, err)
		assert.True(t, mr.Exists("email_tpl:7:t"))
		_, err = RenderTemplate(context.Background(), m, "t", 7, data)
		require.NoError(t, err)
		assert.Equal(t, 1, src.calls, "second render is a cache hit")

		require.NoError(t, mr.Set("email_tpl:7:t", "not json"))
		_, err = RenderTemplate(context.Background(), m, "t", 7, data)
		require.NoError(t, err)
		assert.Equal(t, 2, src.calls)

		cache.Invalidate(7, "t")
		assert.False(t, mr.Exists("email_tpl:7:t"))
	})
}

func ptr(s string) *string { return &s }

func TestNewTemplateCache_NilClientIsNoCache(t *testing.T) {
	assert.Nil(t, NewTemplateCache(nil))
	assert.NotPanics(t, func() { (*TemplateCache)(nil).Invalidate(1, "magic") })
}
