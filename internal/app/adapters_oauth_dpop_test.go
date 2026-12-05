package app

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TST-012: the resolver must read the dpop_required column. Untagged, GORM
// mapped the field to "d_po_p_required", so a dpop_required client resolved as
// not required and the token endpoint's nonce gate never challenged it.
func TestOAuthDPoPRequirementResolver_ReadsDPoPRequired(t *testing.T) {
	for _, required := range []bool{true, false} {
		db, mock, closeDB := newIdentityAdapterDB(t)
		mock.ExpectQuery(`SELECT dpop_required, tenant_id, client_id FROM "clients"`).
			WithArgs("client-abc", "active", 1).
			WillReturnRows(sqlmock.NewRows([]string{"dpop_required", "tenant_id", "client_id"}).AddRow(required, int64(7), int64(42)))

		got, ok := newOAuthDPoPRequirementResolver(db).ResolveDPoPRequirement(context.Background(), "client-abc")

		require.True(t, ok)
		assert.Equal(t, required, got.Required)
		assert.Equal(t, int64(7), got.TenantID)
		assert.Equal(t, int64(42), got.InternalClientID)
		require.NoError(t, mock.ExpectationsWereMet())
		closeDB()
	}

	t.Run("unknown or empty client is not resolved", func(t *testing.T) {
		db, mock, closeDB := newIdentityAdapterDB(t)
		defer closeDB()
		mock.ExpectQuery(`SELECT dpop_required`).WillReturnRows(sqlmock.NewRows([]string{"dpop_required", "tenant_id", "client_id"}))
		r := newOAuthDPoPRequirementResolver(db)
		_, ok := r.ResolveDPoPRequirement(context.Background(), "missing")
		assert.False(t, ok)
		_, ok = r.ResolveDPoPRequirement(context.Background(), "")
		assert.False(t, ok)
	})
}
