package branding

import (
	"context"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEmailTemplateRepository_FindByUUIDAndTenantID(t *testing.T) {
	now := time.Now()
	id := uuid.New()

	t.Run("success", func(t *testing.T) {
		gdb, mock := newMockGormDBRegex(t)
		mock.ExpectQuery(`SELECT \* FROM "email_templates" WHERE .*email_template_uuid = \$1.*tenant_id = \$2.*AND "email_templates"\."deleted_at" IS NULL`).
			WithArgs(id, int64(1), 1).
			WillReturnRows(sqlmock.NewRows([]string{"email_template_id", "email_template_uuid", "tenant_id", "name", "subject", "body_html", "status", "is_default", "created_at", "updated_at"}).
				AddRow(1, id, int64(1), "Welcome", "Hello", "<p>Hi</p>", "active", true, now, now))
		repo := NewEmailTemplateRepository(gdb)
		result, err := repo.FindByUUIDAndTenantID(context.Background(), id, 1)
		require.NoError(t, err)
		assert.NotNil(t, result)
		assert.Equal(t, id, result.EmailTemplateUUID)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("not found", func(t *testing.T) {
		gdb, mock := newMockGormDBRegex(t)
		mock.ExpectQuery(`SELECT \* FROM "email_templates" WHERE .*email_template_uuid = \$1.*tenant_id = \$2.*AND "email_templates"\."deleted_at" IS NULL`).
			WithArgs(id, int64(1), 1).
			WillReturnRows(sqlmock.NewRows([]string{"email_template_id", "email_template_uuid", "tenant_id", "name"}))
		repo := NewEmailTemplateRepository(gdb)
		result, err := repo.FindByUUIDAndTenantID(context.Background(), id, 1)
		require.NoError(t, err)
		assert.Nil(t, result)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("repo error", func(t *testing.T) {
		gdb, mock := newMockGormDBRegex(t)
		mock.ExpectQuery(`SELECT \* FROM "email_templates" WHERE .*email_template_uuid = \$1.*tenant_id = \$2`).
			WithArgs(id, int64(1), 1).
			WillReturnError(assert.AnError)
		repo := NewEmailTemplateRepository(gdb)
		result, err := repo.FindByUUIDAndTenantID(context.Background(), id, 1)
		require.Error(t, err)
		assert.Nil(t, result)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("with preloads", func(t *testing.T) {
		gdb, mock := newMockGormDBRegex(t)
		mock.ExpectQuery(`SELECT \* FROM "email_templates" WHERE .*email_template_uuid = \$1.*tenant_id = \$2.*AND "email_templates"\."deleted_at" IS NULL`).
			WithArgs(id, int64(1), 1).
			WillReturnRows(sqlmock.NewRows([]string{"email_template_id", "email_template_uuid", "tenant_id", "name", "status", "created_at", "updated_at"}).
				AddRow(1, id, 1, "Test", "active", now, now))
		repo := NewEmailTemplateRepository(gdb)
		_, _ = repo.FindByUUIDAndTenantID(context.Background(), id, 1, "any_relation")
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestEmailTemplateRepository_FindByName(t *testing.T) {
	now := time.Now()
	id := uuid.New()

	t.Run("success", func(t *testing.T) {
		gdb, mock := newMockGormDBRegex(t)
		// TEN-011: only the system tenant's row is the platform default.
		mock.ExpectQuery(`SELECT \* FROM "email_templates" WHERE .*name = \$1.*status = \$2 AND tenant_id = \(SELECT tenant_id FROM tenants WHERE is_system = true.*AND "email_templates"\."deleted_at" IS NULL`).
			WithArgs("Welcome", shared.StatusActive, 1).
			WillReturnRows(sqlmock.NewRows([]string{"email_template_id", "email_template_uuid", "tenant_id", "name", "subject", "body_html", "status", "is_default", "created_at", "updated_at"}).
				AddRow(1, id, int64(1), "Welcome", "Hello", "<p>Hi</p>", "active", true, now, now))
		repo := NewEmailTemplateRepository(gdb)
		result, err := repo.FindByName(context.Background(), "Welcome")
		require.NoError(t, err)
		assert.NotNil(t, result)
		assert.Equal(t, "Welcome", result.Name)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("not found", func(t *testing.T) {
		gdb, mock := newMockGormDBRegex(t)
		mock.ExpectQuery(`SELECT \* FROM "email_templates" WHERE .*name = \$1.*status = \$2.*AND "email_templates"\."deleted_at" IS NULL`).
			WithArgs("Missing", shared.StatusActive, 1).
			WillReturnRows(sqlmock.NewRows([]string{"email_template_id", "email_template_uuid", "tenant_id", "name"}))
		repo := NewEmailTemplateRepository(gdb)
		result, err := repo.FindByName(context.Background(), "Missing")
		require.NoError(t, err)
		assert.Nil(t, result)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("repo error", func(t *testing.T) {
		gdb, mock := newMockGormDBRegex(t)
		mock.ExpectQuery(`SELECT \* FROM "email_templates" WHERE .*name = \$1.*status = \$2`).
			WithArgs("Welcome", shared.StatusActive, 1).
			WillReturnError(assert.AnError)
		repo := NewEmailTemplateRepository(gdb)
		result, err := repo.FindByName(context.Background(), "Welcome")
		require.Error(t, err)
		assert.Nil(t, result)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestNewEmailTemplateRepository(t *testing.T) {
	gdb, _ := newMockGormDBRegex(t)
	repo := NewEmailTemplateRepository(gdb)
	assert.NotNil(t, repo)
}

func TestEmailTemplateRepository_FindPaginated(t *testing.T) {
	now := time.Now()

	t.Run("success with filters", func(t *testing.T) {
		gdb, mock := newMockGormDBRegex(t)
		mock.ExpectQuery(`SELECT count\(\*\) FROM "email_templates"`).
			WithArgs("%test%", "active", true, false, int64(1)).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
		mock.ExpectQuery(`SELECT \* FROM "email_templates"`).
			WithArgs("%test%", "active", true, false, int64(1), 10).
			WillReturnRows(sqlmock.NewRows([]string{"email_template_id", "email_template_uuid", "name", "status", "created_at", "updated_at"}).
				AddRow(1, uuid.New(), "Test", "active", now, now))

		name := "test"
		active := true
		sys := false
		repo := NewEmailTemplateRepository(gdb)
		result, err := repo.FindPaginated(context.Background(), EmailTemplateRepositoryGetFilter{
			Name:      &name,
			Status:    []string{"active"},
			TenantID:  ptrI64(1),
			IsDefault: &active,
			IsSystem:  &sys,
			Page:      1,
			Limit:     10,
			SortBy:    "created_at",
			SortOrder: "DESC",
		})

		require.NoError(t, err)
		assert.NotNil(t, result)
		assert.Equal(t, int64(1), result.Total)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("repo error", func(t *testing.T) {
		gdb, mock := newMockGormDBRegex(t)
		mock.ExpectQuery(`SELECT count\(\*\) FROM "email_templates"`).
			WillReturnError(assert.AnError)

		repo := NewEmailTemplateRepository(gdb)
		_, err := repo.FindPaginated(context.Background(), EmailTemplateRepositoryGetFilter{TenantID: ptrI64(1), Page: 1, Limit: 10})

		require.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func ptrI64(v int64) *int64 { return &v }

func TestEmailTemplateRepository_FindByNameAndTenantID(t *testing.T) {
	t.Run("success inside RunInTx joins the transaction", func(t *testing.T) {
		gdb, mock := newMockGormDBRegex(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT \* FROM "email_templates" WHERE \(name = \$1 AND status = \$2\) AND tenant_id = \$3 AND "email_templates"\."deleted_at" IS NULL`).
			WithArgs("Welcome", shared.StatusActive, int64(4), 1).
			WillReturnRows(sqlmock.NewRows([]string{"email_template_id", "tenant_id", "name"}).AddRow(1, int64(4), "Welcome"))
		mock.ExpectCommit()

		err := database.RunInTx(context.Background(), gdb, func(ctx context.Context) error {
			result, err := NewEmailTemplateRepository(gdb).FindByNameAndTenantID(ctx, "Welcome", 4)
			require.NoError(t, err)
			require.NotNil(t, result)
			assert.Equal(t, int64(4), result.TenantID)
			return nil
		})
		require.NoError(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("not found", func(t *testing.T) {
		gdb, mock := newMockGormDBRegex(t)
		mock.ExpectQuery(`FROM "email_templates" WHERE \(name = \$1 AND status = \$2\) AND tenant_id = \$3`).
			WillReturnRows(sqlmock.NewRows([]string{"email_template_id"}))

		result, err := NewEmailTemplateRepository(gdb).FindByNameAndTenantID(context.Background(), "Missing", 4)
		require.NoError(t, err)
		assert.Nil(t, result)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("repo error", func(t *testing.T) {
		gdb, mock := newMockGormDBRegex(t)
		mock.ExpectQuery(`FROM "email_templates"`).WillReturnError(assert.AnError)

		result, err := NewEmailTemplateRepository(gdb).FindByNameAndTenantID(context.Background(), "Welcome", 4)
		require.ErrorIs(t, err, assert.AnError)
		assert.Nil(t, result)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}
