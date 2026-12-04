package database

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// TestBaseRepository_HonoursCancelledContext: the base CRUD runs its queries on
// the caller's context (DAT-012), so a cancelled request issues no statement
// and returns context.Canceled instead of finishing its database work.
func TestBaseRepository_HonoursCancelledContext(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	repo := NewBaseRepository[softRow](db, "row_uuid", "row_id")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err = repo.FindByID(ctx, 1)
	assert.ErrorIs(t, err, context.Canceled)
	_, err = repo.UpdateByID(ctx, 1, map[string]any{"expires_at": nil})
	assert.ErrorIs(t, err, context.Canceled)
	assert.ErrorIs(t, repo.DeleteByID(ctx, 1), context.Canceled)
	require.NoError(t, mock.ExpectationsWereMet()) // no statement reached the database
}
