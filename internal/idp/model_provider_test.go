package idp

import (
	"gorm.io/gorm"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIdentityProvider_TableName(t *testing.T) {
	assert.Equal(t, "identity_providers", IdentityProvider{}.TableName())
}

func TestIdentityProvider_BeforeCreate(t *testing.T) {
	t.Run("assigns uuid when empty", func(t *testing.T) {
		idp := &IdentityProvider{}
		require.NoError(t, idp.BeforeCreate(nil))
		assert.NotEqual(t, uuid.Nil, idp.IdentityProviderUUID)
	})

	t.Run("keeps existing uuid", func(t *testing.T) {
		existing := uuid.New()
		idp := &IdentityProvider{IdentityProviderUUID: existing}
		require.NoError(t, idp.BeforeCreate(nil))
		assert.Equal(t, existing, idp.IdentityProviderUUID)
	})
}

// IDP-042: an explicit allow_registration=false must reach the INSERT. With a
// `default:true` tag GORM leaves a zero bool out and the column default (true) wins.
func TestIdentityProvider_Create_InsertsAnExplicitFalseAllowRegistration(t *testing.T) {
	db, _ := newMockGormDB(t)
	tx := db.Session(&gorm.Session{DryRun: true, SkipDefaultTransaction: true}).
		Create(&IdentityProvider{Name: "n", DisplayName: "N", AllowRegistration: false})
	require.NoError(t, tx.Error)
	stmt := tx.Statement
	columns, _, _ := strings.Cut(stmt.SQL.String(), " VALUES ")
	cols := strings.Split(strings.TrimSuffix(columns[strings.Index(columns, "(")+1:], ")"), ",")
	for i, c := range cols {
		if strings.TrimSpace(c) == `"allow_registration"` {
			assert.Equal(t, false, stmt.Vars[i], "the INSERT carries the explicit false, not the column default")
			return
		}
	}
	t.Fatalf("allow_registration is not in the INSERT: %s", columns)
}
