package sms

import (
	"errors"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

const smsTemplateQuery = `SELECT "message" FROM "sms_templates" WHERE name = \$1 AND tenant_id = \$2 AND status = \$3 AND deleted_at IS NULL`

func newSMSMockDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{})
	require.NoError(t, err)
	return db, mock
}

// withRedis installs a miniredis-backed RedisClient for one test.
func withRedis(t *testing.T) *miniredis.Miniredis {
	t.Helper()
	mr := miniredis.RunT(t)
	orig := RedisClient
	RedisClient = redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = RedisClient.Close(); RedisClient = orig })
	return mr
}

func withoutRedis(t *testing.T) {
	t.Helper()
	orig := RedisClient
	RedisClient = nil
	t.Cleanup(func() { RedisClient = orig })
}

func TestRenderTemplate(t *testing.T) {
	data := map[string]string{"Code": "123456"}

	t.Run("nil db", func(t *testing.T) {
		_, err := RenderTemplate(nil, "sms:login:otp", 7, data)
		require.EqualError(t, err, "db is nil")
	})

	t.Run("renders the tenant's active template from the database", func(t *testing.T) {
		withoutRedis(t)
		db, mock := newSMSMockDB(t)
		mock.ExpectQuery(smsTemplateQuery).WithArgs("sms:login:otp", int64(7), "active", 1).
			WillReturnRows(sqlmock.NewRows([]string{"message"}).AddRow("Your code is {{.Code}}"))

		got, err := RenderTemplate(db, "sms:login:otp", 7, data)
		require.NoError(t, err)
		assert.Equal(t, "Your code is 123456", got)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("template not found", func(t *testing.T) {
		withoutRedis(t)
		db, mock := newSMSMockDB(t)
		mock.ExpectQuery(smsTemplateQuery).WillReturnRows(sqlmock.NewRows([]string{"message"}))

		_, err := RenderTemplate(db, "sms:missing", 7, data)
		require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	})

	t.Run("database error", func(t *testing.T) {
		withoutRedis(t)
		db, mock := newSMSMockDB(t)
		boom := errors.New("db down")
		mock.ExpectQuery(smsTemplateQuery).WillReturnError(boom)

		_, err := RenderTemplate(db, "sms:login:otp", 7, data)
		require.ErrorIs(t, err, boom)
	})

	t.Run("template that does not parse", func(t *testing.T) {
		withoutRedis(t)
		db, mock := newSMSMockDB(t)
		mock.ExpectQuery(smsTemplateQuery).
			WillReturnRows(sqlmock.NewRows([]string{"message"}).AddRow("Your code is {{.Code"))

		_, err := RenderTemplate(db, "sms:login:otp", 7, data)
		require.Error(t, err)
	})

	t.Run("template that fails to execute", func(t *testing.T) {
		withoutRedis(t)
		db, mock := newSMSMockDB(t)
		mock.ExpectQuery(smsTemplateQuery).
			WillReturnRows(sqlmock.NewRows([]string{"message"}).AddRow("{{.Code.Missing}}"))

		_, err := RenderTemplate(db, "sms:login:otp", 7, data)
		require.Error(t, err)
	})

	t.Run("database hit is cached per tenant and name", func(t *testing.T) {
		mr := withRedis(t)
		db, mock := newSMSMockDB(t)
		mock.ExpectQuery(smsTemplateQuery).
			WillReturnRows(sqlmock.NewRows([]string{"message"}).AddRow("Code {{.Code}}"))

		got, err := RenderTemplate(db, "sms:login:otp", 7, data)
		require.NoError(t, err)
		assert.Equal(t, "Code 123456", got)

		cached, err := mr.Get("sms_tpl:7:sms:login:otp")
		require.NoError(t, err)
		assert.JSONEq(t, `{"message":"Code {{.Code}}"}`, cached)
		assert.Equal(t, smsTemplateCacheTTL, mr.TTL("sms_tpl:7:sms:login:otp"))
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("cache hit skips the database", func(t *testing.T) {
		mr := withRedis(t)
		require.NoError(t, mr.Set("sms_tpl:7:sms:login:otp", `{"message":"Cached {{.Code}}"}`))
		db, mock := newSMSMockDB(t)

		got, err := RenderTemplate(db, "sms:login:otp", 7, data)
		require.NoError(t, err)
		assert.Equal(t, "Cached 123456", got)
		assert.NoError(t, mock.ExpectationsWereMet(), "no query expected on a cache hit")
	})

	t.Run("corrupt cache entry falls back to the database", func(t *testing.T) {
		mr := withRedis(t)
		require.NoError(t, mr.Set("sms_tpl:7:sms:login:otp", "not json"))
		db, mock := newSMSMockDB(t)
		mock.ExpectQuery(smsTemplateQuery).
			WillReturnRows(sqlmock.NewRows([]string{"message"}).AddRow("Fresh {{.Code}}"))

		got, err := RenderTemplate(db, "sms:login:otp", 7, data)
		require.NoError(t, err)
		assert.Equal(t, "Fresh 123456", got)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestInvalidateTemplateCache(t *testing.T) {
	t.Run("deletes only the named tenant's entry", func(t *testing.T) {
		mr := withRedis(t)
		require.NoError(t, mr.Set("sms_tpl:7:sms:login:otp", "a"))
		require.NoError(t, mr.Set("sms_tpl:8:sms:login:otp", "b"))

		InvalidateTemplateCache(7, "sms:login:otp")

		assert.False(t, mr.Exists("sms_tpl:7:sms:login:otp"))
		assert.True(t, mr.Exists("sms_tpl:8:sms:login:otp"), "another tenant's cache is untouched")
	})
	t.Run("no redis is a no-op", func(t *testing.T) {
		withoutRedis(t)
		assert.NotPanics(t, func() { InvalidateTemplateCache(7, "sms:login:otp") })
	})
}
