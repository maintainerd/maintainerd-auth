package federation

import (
	"context"
	"errors"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type stubPermResolver struct {
	perms []string
	err   error
	aud   string
}

func (s *stubPermResolver) ResolvePermissions(_ context.Context, _ int64, audience string) ([]string, error) {
	s.aud = audience
	return s.perms, s.err
}

// IAM-021: a WIF token for a service-bound client must carry the same principal
// claims a client_credentials token for that client does — `svc` and the
// audience-scoped `permissions` — or it can use no part of the IAM model.
func TestWorkloadPrincipal(t *testing.T) {
	newDB := func(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
		sqlDB, mock, err := sqlmock.New()
		require.NoError(t, err)
		db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
		require.NoError(t, err)
		return db, mock
	}
	serviceID := int64(5)

	t.Run("service-bound client gets svc and permissions", func(t *testing.T) {
		db, mock := newDB(t)
		mock.ExpectQuery(`SELECT "name" FROM "services"`).WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("orders"))
		perms := &stubPermResolver{perms: []string{"orders:read"}}
		svc := &workloadIdentityFederationService{db: db, perms: perms}

		name, granted, err := svc.workloadPrincipal(context.Background(), &Client{ClientID: 9, TenantID: 4, ServiceID: &serviceID}, "orders-api")
		require.NoError(t, err)
		assert.Equal(t, "orders", name)
		assert.Equal(t, []string{"orders:read"}, granted)
		assert.Equal(t, "orders-api", perms.aud)
	})

	t.Run("unbound client has no svc", func(t *testing.T) {
		svc := &workloadIdentityFederationService{perms: &stubPermResolver{}}
		name, _, err := svc.workloadPrincipal(context.Background(), &Client{ClientID: 9, TenantID: 4}, "orders-api")
		require.NoError(t, err)
		assert.Empty(t, name)
	})

	t.Run("resolver failure is an error, not an empty grant", func(t *testing.T) {
		svc := &workloadIdentityFederationService{perms: &stubPermResolver{err: errors.New("db down")}}
		_, _, err := svc.workloadPrincipal(context.Background(), &Client{ClientID: 9, TenantID: 4}, "orders-api")
		assert.Error(t, err)
	})
}
