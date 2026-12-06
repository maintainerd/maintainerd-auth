package secpolicy

import (
	"context"
	"strings"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIPRestrictionRuleRepository_FindByTenantID(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		db, mock := newSecpolicyMockGormDB(t)
		mock.ExpectQuery(`SELECT \* FROM "ip_restriction_rules" WHERE tenant_id = \$1 AND "ip_restriction_rules"\."deleted_at" IS NULL`).
			WithArgs(int64(1)).
			WillReturnRows(sqlmock.NewRows([]string{"ip_restriction_rule_id", "ip_restriction_rule_uuid", "tenant_id", "type", "ip_address", "status"}).
				AddRow(1, uuid.New(), 1, "allow", "1.2.3.4", "active"))

		result, err := NewIPRestrictionRuleRepository(db).FindByTenantID(context.Background(), 1)
		require.NoError(t, err)
		require.Len(t, result, 1)
		assert.Equal(t, "allow", result[0].Type)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("repo error", func(t *testing.T) {
		db, mock := newSecpolicyMockGormDB(t)
		mock.ExpectQuery(`SELECT \* FROM "ip_restriction_rules" WHERE tenant_id = \$1`).
			WithArgs(int64(1)).
			WillReturnError(assert.AnError)

		result, err := NewIPRestrictionRuleRepository(db).FindByTenantID(context.Background(), 1)
		require.Error(t, err)
		assert.Nil(t, result)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestIPRestrictionRuleRepository_FindByTenantIDAndStatus(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		db, mock := newSecpolicyMockGormDB(t)
		mock.ExpectQuery(`SELECT \* FROM "ip_restriction_rules" WHERE status = \$1 AND tenant_id = \$2 AND "ip_restriction_rules"\."deleted_at" IS NULL`).
			WithArgs("active", int64(1)).
			WillReturnRows(sqlmock.NewRows([]string{"ip_restriction_rule_id", "ip_restriction_rule_uuid", "tenant_id", "type", "ip_address", "status"}).
				AddRow(1, uuid.New(), 1, "allow", "1.2.3.4", "active"))

		result, err := NewIPRestrictionRuleRepository(db).FindByTenantIDAndStatus(context.Background(), 1, "active")
		require.NoError(t, err)
		require.Len(t, result, 1)
		assert.Equal(t, "active", result[0].Status)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("repo error", func(t *testing.T) {
		db, mock := newSecpolicyMockGormDB(t)
		mock.ExpectQuery(`SELECT \* FROM "ip_restriction_rules" WHERE status = \$1 AND tenant_id = \$2`).
			WithArgs("active", int64(1)).
			WillReturnError(assert.AnError)

		_, err := NewIPRestrictionRuleRepository(db).FindByTenantIDAndStatus(context.Background(), 1, "active")
		require.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestIPRestrictionRuleRepository_FindByTenantIDAndType(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		db, mock := newSecpolicyMockGormDB(t)
		mock.ExpectQuery(`SELECT \* FROM "ip_restriction_rules" WHERE type = \$1 AND tenant_id = \$2 AND "ip_restriction_rules"\."deleted_at" IS NULL`).
			WithArgs("allow", int64(1)).
			WillReturnRows(sqlmock.NewRows([]string{"ip_restriction_rule_id", "ip_restriction_rule_uuid", "tenant_id", "type", "ip_address", "status"}).
				AddRow(1, uuid.New(), 1, "allow", "1.2.3.4", "active"))

		result, err := NewIPRestrictionRuleRepository(db).FindByTenantIDAndType(context.Background(), 1, "allow")
		require.NoError(t, err)
		require.Len(t, result, 1)
		assert.Equal(t, "allow", result[0].Type)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("repo error", func(t *testing.T) {
		db, mock := newSecpolicyMockGormDB(t)
		mock.ExpectQuery(`SELECT \* FROM "ip_restriction_rules" WHERE type = \$1 AND tenant_id = \$2`).
			WithArgs("allow", int64(1)).
			WillReturnError(assert.AnError)

		_, err := NewIPRestrictionRuleRepository(db).FindByTenantIDAndType(context.Background(), 1, "allow")
		require.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestIPRestrictionRuleRepository_FindPaginated(t *testing.T) {
	t.Run("with TenantID filter", func(t *testing.T) {
		db, mock := newSecpolicyMockGormDB(t)
		tenantID := int64(1)

		mock.ExpectQuery(`SELECT count\(\*\) FROM "ip_restriction_rules" WHERE tenant_id = \$1 AND "ip_restriction_rules"\."deleted_at" IS NULL`).
			WithArgs(tenantID).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
		mock.ExpectQuery(`SELECT \* FROM "ip_restriction_rules" WHERE tenant_id = \$1 AND "ip_restriction_rules"\."deleted_at" IS NULL ORDER BY created_at DESC LIMIT \$2`).
			WithArgs(tenantID, 10).
			WillReturnRows(sqlmock.NewRows([]string{"ip_restriction_rule_id", "ip_restriction_rule_uuid", "tenant_id", "type", "ip_address", "status"}).
				AddRow(1, uuid.New(), tenantID, "allow", "1.2.3.4", "active"))

		result, err := NewIPRestrictionRuleRepository(db).FindPaginated(context.Background(), IPRestrictionRuleRepositoryGetFilter{
			TenantID: &tenantID,
			Page:     1,
			Limit:    10,
		})
		require.NoError(t, err)
		require.Len(t, result.Data, 1)
		assert.Equal(t, tenantID, result.Data[0].TenantID)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("with all filters", func(t *testing.T) {
		db, mock := newSecpolicyMockGormDB(t)
		tenantID := int64(1)
		ruleType := "allow"
		ipAddr := "1.2.3.4"
		desc := "test rule"
		createdBy := int64(10)
		updatedBy := int64(20)

		mock.ExpectQuery(`SELECT count\(\*\) FROM "ip_restriction_rules" WHERE type = \$1 AND status IN \(\$2\) AND LOWER\(ip_address\) LIKE \$3 AND LOWER\(description\) LIKE \$4 AND created_by = \$5 AND updated_by = \$6 AND tenant_id = \$7 AND "ip_restriction_rules"\."deleted_at" IS NULL`).
			WithArgs(ruleType, "active", `%`+strings.ToLower(ipAddr)+`%`, `%`+strings.ToLower(desc)+`%`, createdBy, updatedBy, tenantID).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
		mock.ExpectQuery(`SELECT \* FROM "ip_restriction_rules" WHERE type = \$1 AND status IN \(\$2\) AND LOWER\(ip_address\) LIKE \$3 AND LOWER\(description\) LIKE \$4 AND created_by = \$5 AND updated_by = \$6 AND tenant_id = \$7 AND "ip_restriction_rules"\."deleted_at" IS NULL ORDER BY created_at DESC LIMIT \$8`).
			WithArgs(ruleType, "active", `%`+strings.ToLower(ipAddr)+`%`, `%`+strings.ToLower(desc)+`%`, createdBy, updatedBy, tenantID, 10).
			WillReturnRows(sqlmock.NewRows([]string{"ip_restriction_rule_id", "ip_restriction_rule_uuid", "tenant_id", "type", "ip_address", "status"}).
				AddRow(1, uuid.New(), tenantID, ruleType, ipAddr, "active"))

		result, err := NewIPRestrictionRuleRepository(db).FindPaginated(context.Background(), IPRestrictionRuleRepositoryGetFilter{
			TenantID:    &tenantID,
			Type:        &ruleType,
			Status:      []string{"active"},
			IPAddress:   &ipAddr,
			Description: &desc,
			CreatedBy:   &createdBy,
			UpdatedBy:   &updatedBy,
			Page:        1,
			Limit:       10,
		})
		require.NoError(t, err)
		require.Len(t, result.Data, 1)
		assert.Equal(t, ruleType, result.Data[0].Type)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestIPRestrictionRuleRepository_Mutations(t *testing.T) {
	t.Run("FindByTenantID joins the transaction in ctx", func(t *testing.T) {
		db, mock := newSecpolicyMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`FROM "ip_restriction_rules"`).WillReturnRows(sqlmock.NewRows([]string{"tenant_id"}))
		mock.ExpectCommit()

		repo := NewIPRestrictionRuleRepository(db)
		require.NoError(t, database.RunInTx(context.Background(), db, func(ctx context.Context) error {
			_, err := repo.FindByTenantID(ctx, 1)
			return err
		}))
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("NewIPRestrictionRuleRepository returns non-nil", func(t *testing.T) {
		db, _ := newSecpolicyMockGormDB(t)
		repo := NewIPRestrictionRuleRepository(db)
		assert.NotNil(t, repo)
	})
}
