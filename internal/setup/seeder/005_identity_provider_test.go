package seeder

import (
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	model "github.com/maintainerd/maintainerd-auth/internal/idp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// IDP-042 removed the GORM default:true tag on allow_registration, so the seeded
// built-in provider must set it itself or every new tenant would refuse sign-ups.
func TestSeedIdentityProviders_AllowsRegistration(t *testing.T) {
	db, mock := newSeederMockDB(t)
	var created *model.IdentityProvider
	require.NoError(t, db.Callback().Create().Before("gorm:create").Register("capture_idp", func(tx *gorm.DB) {
		if p, ok := tx.Statement.Dest.(*model.IdentityProvider); ok {
			created = p
		}
	}))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM "identity_providers"`)).WillReturnRows(sqlmock.NewRows([]string{"identity_provider_id"}))
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO "identity_providers"`)).WillReturnRows(sqlmock.NewRows([]string{"identity_provider_id"}).AddRow(1))
	mock.ExpectCommit()

	_, err := SeedIdentityProviders(db, 7)

	require.NoError(t, err)
	require.NotNil(t, created)
	assert.True(t, created.AllowRegistration)
}
