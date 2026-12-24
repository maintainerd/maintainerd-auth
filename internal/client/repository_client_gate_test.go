package client

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func newGateRepoMock(t *testing.T) (ClientGateRepository, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	return NewClientGateRepository(db), mock
}

// TST-012: dpop_required must be selected by its real column name; untagged,
// GORM mapped the field to "d_po_p_required" and the nonce gate never fired.
func TestClientGateRepository_FindGateByIdentifier(t *testing.T) {
	cols := []string{"client_id", "tenant_id", "status", "is_system", "name", "dpop_required"}

	t.Run("reads the owning tenant and the gate flags", func(t *testing.T) {
		for _, required := range []bool{true, false} {
			r, mock := newGateRepoMock(t)
			mock.ExpectQuery(`SELECT client_id, tenant_id, status, is_system, name, dpop_required FROM "clients" WHERE identifier = \$1 AND "clients"."deleted_at" IS NULL`).
				WithArgs("client-abc", 1).
				WillReturnRows(sqlmock.NewRows(cols).AddRow(int64(42), int64(7), "suspended", true, "auth-console", required))

			got, err := r.FindGateByIdentifier(context.Background(), "client-abc")

			require.NoError(t, err)
			require.NotNil(t, got)
			assert.Equal(t, GateClient{ClientID: 42, TenantID: 7, Status: "suspended", IsSystem: true, Name: "auth-console", DPoPRequired: required}, *got)
			require.NoError(t, mock.ExpectationsWereMet())
		}
	})

	t.Run("unknown identifier is nil, not an error", func(t *testing.T) {
		r, mock := newGateRepoMock(t)
		mock.ExpectQuery(`FROM "clients"`).WillReturnRows(sqlmock.NewRows(cols))
		got, err := r.FindGateByIdentifier(context.Background(), "missing")
		require.NoError(t, err)
		assert.Nil(t, got)
	})

	t.Run("empty identifier runs no query", func(t *testing.T) {
		r, mock := newGateRepoMock(t)
		got, err := r.FindGateByIdentifier(context.Background(), "")
		require.NoError(t, err)
		assert.Nil(t, got)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("database error is returned", func(t *testing.T) {
		r, mock := newGateRepoMock(t)
		mock.ExpectQuery(`FROM "clients"`).WillReturnError(errors.New("db down"))
		_, err := r.FindGateByIdentifier(context.Background(), "x")
		assert.Error(t, err)
	})
}

func TestGateClient_IsConsole(t *testing.T) {
	assert.True(t, GateClient{IsSystem: true, Name: shared.SystemClientNameAuthConsole}.IsConsole())
	assert.False(t, GateClient{IsSystem: true, Name: "other"}.IsConsole())
	assert.False(t, GateClient{IsSystem: false, Name: shared.SystemClientNameAuthConsole}.IsConsole())
}
