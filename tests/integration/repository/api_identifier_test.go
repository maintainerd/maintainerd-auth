//go:build integration

package repository_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/maintainerd/maintainerd-auth/internal/iam"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
)

// TestAPIIdentifier_UniqueAcrossTenants (MTN-002): every tenant shares one
// issuer and key set, so an API identifier (the token `aud`) held by two
// tenants would let one mint tokens the other's resource server accepts. The
// service refuses the duplicate with a 409, and Postgres refuses it even when
// the service is bypassed.
func TestAPIIdentifier_UniqueAcrossTenants(t *testing.T) {
	a, b := seedTenant(t), seedTenant(t)
	var aIdentifier string
	require.NoError(t, env.DB.Raw(`SELECT identifier FROM apis WHERE api_id = ?`, a.api).Scan(&aIdentifier).Error)
	var bServiceUUID string
	require.NoError(t, env.DB.Raw(`SELECT service_uuid FROM services WHERE service_id = ?`, b.service).Scan(&bServiceUUID).Error)

	svc, err := iam.NewAPIService(iam.APIServiceDeps{DB: env.DB, APIRepo: iam.NewAPIRepository(env.DB), ServiceRepo: iam.NewServiceRepository(env.DB), Audit: dbAuditRecorder(t)})
	require.NoError(t, err)
	_, err = svc.Create(context.Background(), b.tenant, "squat", "squat", "", "active", false, bServiceUUID, aIdentifier)
	var conflict *apperror.ConflictError
	require.ErrorAs(t, err, &conflict, "tenant B must not register tenant A's API identifier")

	err = env.DB.Exec(`INSERT INTO apis (api_uuid, tenant_id, service_id, name, display_name, identifier)
		VALUES (gen_random_uuid(), ?, ?, 'squat-sql', 'squat-sql', ?)`, b.tenant, b.service, aIdentifier).Error
	var pgErr *pgconn.PgError
	assert.True(t, errors.Is(err, gorm.ErrDuplicatedKey) || (errors.As(err, &pgErr) && pgErr.Code == "23505"),
		"want unique_violation from uq_apis_identifier, got %v", err)

	// A soft-deleted API frees its identifier (the index is partial).
	require.NoError(t, env.DB.Exec(`UPDATE apis SET deleted_at = now() WHERE api_id = ?`, a.api).Error)
	_, err = svc.Create(context.Background(), b.tenant, "reuse", "reuse", "", "active", false, bServiceUUID, aIdentifier)
	require.NoError(t, err)
}
