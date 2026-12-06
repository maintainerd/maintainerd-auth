package federation

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// The repository reaches the database through Conn(ctx), so inside
// database.RunInTx it joins the one transaction (ADR-0005).
func TestWorkloadIdentityFederationRepository_JoinsRunInTxTransaction(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)

	mock.ExpectBegin()
	mock.ExpectQuery(`FROM "workload_identity_federations"`).WillReturnRows(sqlmock.NewRows([]string{"workload_identity_federation_id"}))
	mock.ExpectCommit()

	err = database.RunInTx(context.Background(), db, func(ctx context.Context) error {
		_, err := NewWorkloadIdentityFederationRepository(db).FindActiveByIssuer(ctx, "https://issuer.test")
		return err
	})
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}
