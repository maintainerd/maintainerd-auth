package federation

import (
	"context"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
)

// TestExchangeWorkloadToken_AmbiguousAcrossTenants (TST-004 case 6, through the
// real exchange): two tenants trust the same issuer and audience with
// overlapping subject patterns. A valid workload token matching both is
// refused as ambiguous; no client is read and nothing is minted.
func TestExchangeWorkloadToken_AmbiguousAcrossTenants(t *testing.T) {
	issuer, sign := workloadIssuer(t)
	ctx := withTenantRefResolver(t, map[int64]uuid.UUID{1: uuid.New(), 2: uuid.New()})
	const aud = "https://auth.example.com"
	fed := func(id, tenant, client int64, pattern string) WorkloadIdentityFederation {
		return WorkloadIdentityFederation{
			WorkloadIdentityFederationID: id, WorkloadIdentityFederationUUID: uuid.New(),
			TenantID: tenant, ClientID: client, IssuerURL: issuer, Audience: aud,
			SubjectClaim: "sub", SubjectPattern: pattern,
		}
	}
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	minted := 0
	minter := &mockAccessTokenMinter{mintFn: func(context.Context, jwt.AccessTokenRequest) (string, error) { minted++; return "minted", nil }}
	repo := fakeWIFRepo{feds: []WorkloadIdentityFederation{
		fed(1, 1, 11, "repo:my-org/*"),
		fed(2, 2, 22, "repo:my-org/my-repo:*"),
	}}
	svc := newTestWIFService(t, WorkloadIdentityFederationDeps{DB: db, Repo: repo, Audiences: allowAudience{}, Minter: minter})

	token := sign(jwtlib.MapClaims{
		"iss": issuer, "aud": aud, "sub": "repo:my-org/my-repo:ref:refs/heads/main",
		"iat": time.Now().Unix(), "exp": time.Now().Add(5 * time.Minute).Unix(),
	})
	res, oerr := svc.ExchangeWorkloadToken(ctx, WorkloadExchangeInput{SubjectToken: token})
	require.NotNil(t, oerr)
	assert.Nil(t, res)
	assert.Equal(t, "invalid_grant", oerr.Code)
	assert.Contains(t, oerr.Description, "ambiguous")
	assert.Zero(t, minted)
	assert.NoError(t, mock.ExpectationsWereMet(), "no client may be read for an ambiguous match")
}
