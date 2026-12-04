package tenant

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// DAT-011: the public /setup/status asked "is there a tenant?" by loading every
// tenant row. AnyExists answers it with one EXISTS.
func TestTenantRepository_AnyExists(t *testing.T) {
	db, mock := newMockGormDB(t)
	mock.ExpectQuery(`SELECT EXISTS \(SELECT 1 FROM tenants WHERE deleted_at IS NULL\)`).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))

	exists, err := NewTenantRepository(db).AnyExists(context.Background())
	require.NoError(t, err)
	assert.True(t, exists)
	assert.NoError(t, mock.ExpectationsWereMet())
}
