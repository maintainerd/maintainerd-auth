package branding

import (
	"context"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBrandingRepository_FindByTenantID(t *testing.T) {
	now := time.Now()

	t.Run("success", func(t *testing.T) {
		gdb, mock := newMockGormDBRegex(t)
		mock.ExpectQuery(`SELECT \* FROM "branding" WHERE .*tenant_id = \$1.*AND "branding"\."deleted_at" IS NULL`).
			WithArgs(int64(1), 1).
			WillReturnRows(sqlmock.NewRows([]string{"branding_id", "branding_uuid", "tenant_id", "company_name", "created_at", "updated_at"}).
				AddRow(1, uuid.New(), int64(1), "Acme Corp", now, now))
		repo := NewBrandingRepository(gdb)
		result, err := repo.FindByTenantID(context.Background(), 1)
		require.NoError(t, err)
		assert.NotNil(t, result)
		assert.Equal(t, "Acme Corp", result.CompanyName)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("not found returns nil", func(t *testing.T) {
		gdb, mock := newMockGormDBRegex(t)
		mock.ExpectQuery(`SELECT \* FROM "branding" WHERE .*tenant_id = \$1.*AND "branding"\."deleted_at" IS NULL`).
			WithArgs(int64(2), 1).
			WillReturnRows(sqlmock.NewRows([]string{"branding_id", "branding_uuid", "tenant_id", "company_name"}))
		repo := NewBrandingRepository(gdb)
		result, err := repo.FindByTenantID(context.Background(), 2)
		require.NoError(t, err)
		assert.Nil(t, result)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("repo error", func(t *testing.T) {
		gdb, mock := newMockGormDBRegex(t)
		mock.ExpectQuery(`SELECT \* FROM "branding" WHERE .*tenant_id = \$1`).
			WithArgs(int64(1), 1).
			WillReturnError(assert.AnError)
		repo := NewBrandingRepository(gdb)
		result, err := repo.FindByTenantID(context.Background(), 1)
		require.Error(t, err)
		assert.Nil(t, result)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestNewBrandingRepository(t *testing.T) {
	gdb, _ := newMockGormDBRegex(t)
	repo := NewBrandingRepository(gdb)
	assert.NotNil(t, repo)
}

// The repository reaches the database through Conn(ctx), so it joins the
// transaction database.RunInTx puts in ctx (ADR-0005).
func TestBrandingRepository_JoinsRunInTxTransaction(t *testing.T) {
	gdb, mock := newMockGormDBRegex(t)
	none := func() *sqlmock.Rows { return sqlmock.NewRows([]string{"branding_id"}) }
	mock.ExpectBegin()
	mock.ExpectQuery(`FROM "branding" WHERE branding_id = \$1`).WillReturnRows(none())
	mock.ExpectQuery(`FROM "branding" WHERE deleted_at IS NULL AND tenant_id = \$1`).WillReturnRows(none())
	mock.ExpectQuery(`FROM "branding" WHERE \(is_active = \$1 AND deleted_at IS NULL\) AND tenant_id = \$2`).WillReturnRows(none())
	mock.ExpectQuery(`SELECT \* FROM "branding" WHERE \(is_system = \$1 AND deleted_at IS NULL\) AND tenant_id = \$2`).WillReturnRows(none())
	mock.ExpectCommit()

	repo := NewBrandingRepository(gdb)
	err := database.RunInTx(context.Background(), gdb, func(ctx context.Context) error {
		b, err := repo.FindPublicByID(ctx, 1)
		require.NoError(t, err)
		require.Nil(t, b)
		_, err = repo.FindAllByTenantID(ctx, 1)
		require.NoError(t, err)
		// No active custom theme: FindActive falls back to the system one.
		b, err = repo.FindActive(ctx, 1)
		require.NoError(t, err)
		require.Nil(t, b)
		return nil
	})
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

// TestBrandingRepository_SystemNotFoundIsNil: the system-branding finders follow
// the repository not-found contract (nil, nil) like every other finder
// (DAT-020), instead of returning the raw gorm.ErrRecordNotFound.
func TestBrandingRepository_SystemNotFoundIsNil(t *testing.T) {
	gdb, mock := newMockGormDBRegex(t)
	mock.ExpectQuery(`SELECT \* FROM "branding" WHERE \(is_system = \$1 AND deleted_at IS NULL\) AND tenant_id = \$2`).
		WillReturnRows(sqlmock.NewRows([]string{"branding_id"}))
	mock.ExpectQuery(`SELECT \* FROM "branding" WHERE \(is_system = true AND is_active = true AND deleted_at IS NULL\)`).
		WillReturnRows(sqlmock.NewRows([]string{"branding_id"}))
	repo := NewBrandingRepository(gdb)

	b, err := repo.FindSystem(context.Background(), 1)
	require.NoError(t, err)
	assert.Nil(t, b)
	b, err = repo.FindSystemDefault(context.Background())
	require.NoError(t, err)
	assert.Nil(t, b)
	assert.NoError(t, mock.ExpectationsWereMet())
}

// The remaining finders and DeactivateAll also go through Conn(ctx): run inside
// one RunInTx they share its transaction, and each keeps its own contract.
func TestBrandingRepository_ConnFinders(t *testing.T) {
	gdb, mock := newMockGormDBRegex(t)
	repo := NewBrandingRepository(gdb)

	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT "branding"."branding_id",.* FROM "branding" WHERE branding_id = \$1 AND "branding"\."deleted_at" IS NULL`).
		WithArgs(int64(5), 1).
		WillReturnRows(sqlmock.NewRows([]string{"branding_id", "company_name"}).AddRow(5, "Acme"))
	mock.ExpectQuery(`SELECT "branding"."branding_id",.* FROM "branding" WHERE branding_id = \$1`).
		WithArgs(int64(6), 1).
		WillReturnRows(sqlmock.NewRows([]string{"branding_id"}))
	mock.ExpectQuery(`SELECT \* FROM "branding" WHERE deleted_at IS NULL AND tenant_id = \$1 AND "branding"\."deleted_at" IS NULL ORDER BY is_system DESC, created_at ASC`).
		WithArgs(int64(1)).
		WillReturnRows(sqlmock.NewRows([]string{"branding_id"}).AddRow(1).AddRow(2))
	mock.ExpectQuery(`SELECT \* FROM "branding" WHERE \(is_active = \$1 AND deleted_at IS NULL\) AND tenant_id = \$2`).
		WithArgs(true, int64(1), 1).
		WillReturnRows(sqlmock.NewRows([]string{"branding_id", "company_name"}).AddRow(2, "Active"))
	mock.ExpectExec(`UPDATE "branding" SET "is_active"=\$1,"updated_at"=\$2 WHERE tenant_id = \$3`).
		WithArgs(false, sqlmock.AnyArg(), int64(1)).
		WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()

	err := database.RunInTx(context.Background(), gdb, func(ctx context.Context) error {
		b, err := repo.FindPublicByID(ctx, 5)
		require.NoError(t, err)
		require.NotNil(t, b)
		assert.Equal(t, "Acme", b.CompanyName)

		b, err = repo.FindPublicByID(ctx, 6)
		require.NoError(t, err, "not found is nil, nil")
		assert.Nil(t, b)

		all, err := repo.FindAllByTenantID(ctx, 1)
		require.NoError(t, err)
		assert.Len(t, all, 2)

		active, err := repo.FindActive(ctx, 1)
		require.NoError(t, err)
		require.NotNil(t, active)
		assert.Equal(t, "Active", active.CompanyName)

		return repo.DeactivateAll(ctx, 1)
	})
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestBrandingRepository_FindActive(t *testing.T) {
	t.Run("no active row falls back to the tenant's system branding", func(t *testing.T) {
		gdb, mock := newMockGormDBRegex(t)
		mock.ExpectQuery(`SELECT \* FROM "branding" WHERE \(is_active = \$1 AND deleted_at IS NULL\) AND tenant_id = \$2`).
			WillReturnRows(sqlmock.NewRows([]string{"branding_id"}))
		mock.ExpectQuery(`SELECT \* FROM "branding" WHERE \(is_system = \$1 AND deleted_at IS NULL\) AND tenant_id = \$2`).
			WithArgs(true, int64(1), 1).
			WillReturnRows(sqlmock.NewRows([]string{"branding_id", "company_name"}).AddRow(9, "System"))

		b, err := NewBrandingRepository(gdb).FindActive(context.Background(), 1)
		require.NoError(t, err)
		require.NotNil(t, b)
		assert.Equal(t, "System", b.CompanyName)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("query error is returned without a fallback", func(t *testing.T) {
		gdb, mock := newMockGormDBRegex(t)
		mock.ExpectQuery(`SELECT \* FROM "branding" WHERE \(is_active = \$1`).WillReturnError(assert.AnError)

		b, err := NewBrandingRepository(gdb).FindActive(context.Background(), 1)
		require.ErrorIs(t, err, assert.AnError)
		assert.Nil(t, b)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("public read error is returned", func(t *testing.T) {
		gdb, mock := newMockGormDBRegex(t)
		mock.ExpectQuery(`FROM "branding" WHERE branding_id = \$1`).WillReturnError(assert.AnError)

		b, err := NewBrandingRepository(gdb).FindPublicByID(context.Background(), 5)
		require.ErrorIs(t, err, assert.AnError)
		assert.Nil(t, b)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}
