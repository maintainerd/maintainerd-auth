package branding

import (
	"context"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The client domain resolves the theme it links to by uuid; the read is
// tenant scoped, soft-delete scoped and never loads the logo bytes.
func TestBrandingRepository_FindIDByUUID(t *testing.T) {
	const q = `SELECT "branding_id" FROM "branding" WHERE branding_uuid = \$1 AND tenant_id = \$2 AND "branding"\."deleted_at" IS NULL ORDER BY "branding"\."branding_id" LIMIT \$3$`
	id := uuid.New()

	t.Run("found", func(t *testing.T) {
		gdb, mock := newMockGormDBRegex(t)
		mock.ExpectQuery(q).WithArgs(id, int64(7), 1).
			WillReturnRows(sqlmock.NewRows([]string{"branding_id"}).AddRow(int64(42)))
		got, err := NewBrandingRepository(gdb).FindIDByUUID(context.Background(), id, 7)
		require.NoError(t, err)
		assert.Equal(t, int64(42), got)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("miss answers 0", func(t *testing.T) {
		gdb, mock := newMockGormDBRegex(t)
		mock.ExpectQuery(q).WithArgs(id, int64(7), 1).WillReturnRows(sqlmock.NewRows([]string{"branding_id"}))
		got, err := NewBrandingRepository(gdb).FindIDByUUID(context.Background(), id, 7)
		require.NoError(t, err)
		assert.Zero(t, got)
	})

	t.Run("read error", func(t *testing.T) {
		gdb, mock := newMockGormDBRegex(t)
		mock.ExpectQuery(q).WillReturnError(assert.AnError)
		got, err := NewBrandingRepository(gdb).FindIDByUUID(context.Background(), id, 7)
		require.ErrorIs(t, err, assert.AnError)
		assert.Zero(t, got)
	})
}

func TestBrandingService_BrandingIDInTenant(t *testing.T) {
	id := uuid.New()
	repo := &mockBrandingRepo{findIDByUUIDFn: func(got uuid.UUID, tenantID int64) (int64, error) {
		assert.Equal(t, id, got)
		assert.Equal(t, int64(7), tenantID)
		return 42, nil
	}}
	got, err := (&brandingService{brandingRepo: repo}).BrandingIDInTenant(context.Background(), id, 7)
	require.NoError(t, err)
	assert.Equal(t, int64(42), got)
}
