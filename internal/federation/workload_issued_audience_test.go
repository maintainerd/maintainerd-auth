package federation

import (
	"context"
	"errors"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// stubAudienceVerifier allows exactly one (tenant, client, target) triple.
type stubAudienceVerifier struct {
	tenantID, clientID int64
	target             string
	calls              int
}

func (s *stubAudienceVerifier) VerifyClientAudience(_ context.Context, tenantID, clientID int64, target string) error {
	s.calls++
	if tenantID == s.tenantID && clientID == s.clientID && target == s.target {
		return nil
	}
	return errors.New("not linked")
}

// IAM-004: the audience a federation mints tokens for must pass the same rule as
// every credentialed grant — a registered API in the federation's tenant, linked
// to its client. Free text let a tenant admin mint tokens for another tenant's or
// a platform API.
func TestWorkloadFederation_IssuedAudienceMustBeALinkedAPI(t *testing.T) {
	t.Run("create refuses an audience that is not a linked API", func(t *testing.T) {
		sqlDB, mock, err := sqlmock.New()
		require.NoError(t, err)
		db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
		require.NoError(t, err)
		mock.ExpectQuery(`SELECT .* FROM "clients"`).WillReturnRows(
			sqlmock.NewRows([]string{"client_id", "client_uuid", "tenant_id", "status"}).AddRow(9, uuid.New(), 4, "active"))

		verifier := &stubAudienceVerifier{tenantID: 4, clientID: 9, target: "orders-api"}
		rec, audit := testRecorder(t)
		svc := &workloadIdentityFederationService{db: db, audiences: verifier, audit: rec}
		_, err = svc.Create(context.Background(), 4, WorkloadIdentityFederationCreateInput{
			ClientUUID: uuid.New(),
			IssuerURL:  "https://token.actions.githubusercontent.com",
			Audience:   "other-tenant-api",
		})
		require.Error(t, err)
		var vErr *apperror.ValidationError
		require.ErrorAs(t, err, &vErr)
		assert.Equal(t, 1, verifier.calls)
		// ARC-002: the refused create is audited by the service, for every transport.
		require.Len(t, audit.entries, 1)
		assert.Equal(t, "create", audit.entries[0].Action)
		assert.Equal(t, "failure", audit.entries[0].Outcome)
	})

	t.Run("a linked API passes", func(t *testing.T) {
		svc := &workloadIdentityFederationService{audiences: &stubAudienceVerifier{tenantID: 4, clientID: 9, target: "orders-api"}}
		assert.Nil(t, svc.verifyIssuedAudience(context.Background(), 4, 9, "orders-api"))
	})

	t.Run("no verifier fails closed", func(t *testing.T) {
		svc := &workloadIdentityFederationService{}
		assert.NotNil(t, svc.verifyIssuedAudience(context.Background(), 4, 9, "orders-api"))
	})
}
