package config

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// PLT-057: failed statements reach the server's logger as JSON, without values.
func TestGormLogger(t *testing.T) {
	var out bytes.Buffer
	l := newGormLogger(slog.New(slog.NewJSONHandler(&out, nil)))
	stmt := func() (string, int64) { return "SELECT 1", 0 }

	l.Trace(context.Background(), time.Now(), stmt, gorm.ErrRecordNotFound)
	l.Trace(context.Background(), time.Now(), stmt, nil)
	l.LogMode(gormlogger.Warn).Trace(context.Background(), time.Now(), stmt, fmt.Errorf("x: %w", gorm.ErrDuplicatedKey))
	l.Trace(context.Background(), time.Now(), stmt, context.Canceled)
	assert.Empty(t, out.String(), "a miss, a duplicate, a caller that hung up and a fast statement are not logged")

	l.Trace(context.Background(), time.Now(), stmt, errors.New("boom"))
	assert.Contains(t, out.String(), `"level":"ERROR"`)
	assert.Contains(t, out.String(), "boom")

	filter, ok := l.(gorm.ParamsFilter)
	require.True(t, ok)
	sql, params := filter.ParamsFilter(context.Background(), "SELECT * FROM users WHERE email = $1", "a@b.test")
	assert.Equal(t, "SELECT * FROM users WHERE email = $1", sql)
	assert.Empty(t, params, "bound values never reach the log")
}
