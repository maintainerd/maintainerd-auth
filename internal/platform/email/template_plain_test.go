package email

import (
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// PLT-024: the plain-text part must carry the signed link byte for byte; the
// HTML part stays contextually escaped.
func TestRenderTemplate_PlainPartIsNotHTMLEscaped(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	require.NoError(t, mr.Set(emailTemplateCacheKey(1, "magic"),
		`{"subject":"s","body_html":"<a href=\"{{.URL}}\">go</a>","body_plain":"Open {{.URL}}"}`))

	sqlDB, _, err := sqlmock.New() // cache hit: no query expected
	require.NoError(t, err)
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)

	link := "https://id.example.com/magic-link?client_id=abc&expires=1760000000&sig=AbC-_%3D&token=xyz"
	out, err := RenderTemplate(db, NewTemplateCache(rdb), "magic", 1, map[string]string{"URL": link})
	require.NoError(t, err)
	assert.Equal(t, "Open "+link, out.BodyPlain)
	assert.Contains(t, out.BodyHTML, "client_id=abc&amp;expires=")
}

func TestNewTemplateCache_NilClientIsNoCache(t *testing.T) {
	assert.Nil(t, NewTemplateCache(nil))
	assert.NotPanics(t, func() { (*TemplateCache)(nil).Invalidate(1, "magic") })
}
