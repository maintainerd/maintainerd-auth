package app

import (
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/maintainerd/maintainerd-auth/internal/client"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/maintainerd/maintainerd-auth/internal/tenant"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func newGateResolverMock(t *testing.T) (*tenantGateResolver, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("gorm.Open: %v", err)
	}
	return newTenantGateResolver(client.NewClientGateRepository(db), tenant.NewTenantRepository(db)), mock
}

// The gates fail closed on a lookup error but pass an unknown identity through,
// so the adapter must keep the two apart (tenant.GetByName folds both into
// NotFound, which is why the gates no longer go through it).
func TestTenantGateResolver(t *testing.T) {
	t.Run("client resolves to its tenant and flags the console client", func(t *testing.T) {
		r, mock := newGateResolverMock(t)
		mock.ExpectQuery(`FROM "clients"`).WithArgs("acme-console", 1).
			WillReturnRows(sqlmock.NewRows([]string{"client_id", "tenant_id", "status", "is_system", "name", "dpop_required"}).
				AddRow(int64(3), int64(7), "active", true, shared.SystemClientNameAuthConsole, false))
		mock.ExpectQuery(`FROM "tenants"`).WillReturnRows(sqlmock.NewRows([]string{"tenant_id", "status"}).AddRow(int64(7), "suspended"))
		got, ok, err := r.ResolveTenantByClientID(t.Context(), "acme-console")
		if err != nil || !ok || got.ID != 7 || got.Status != "suspended" || !got.Console {
			t.Fatalf("got %+v ok=%v err=%v", got, ok, err)
		}
	})

	t.Run("a non-console client is not flagged console", func(t *testing.T) {
		r, mock := newGateResolverMock(t)
		mock.ExpectQuery(`FROM "clients"`).
			WillReturnRows(sqlmock.NewRows([]string{"client_id", "tenant_id", "status", "is_system", "name"}).
				AddRow(int64(4), int64(7), "active", true, "other-system-client"))
		mock.ExpectQuery(`FROM "tenants"`).WillReturnRows(sqlmock.NewRows([]string{"tenant_id", "status"}).AddRow(int64(7), "active"))
		got, ok, err := r.ResolveTenantByClientID(t.Context(), "x")
		if err != nil || !ok || got.Console {
			t.Fatalf("got %+v ok=%v err=%v", got, ok, err)
		}
	})

	t.Run("a client whose tenant is gone is not found", func(t *testing.T) {
		r, mock := newGateResolverMock(t)
		mock.ExpectQuery(`FROM "clients"`).
			WillReturnRows(sqlmock.NewRows([]string{"client_id", "tenant_id", "status"}).AddRow(int64(4), int64(7), "active"))
		mock.ExpectQuery(`FROM "tenants"`).WillReturnRows(sqlmock.NewRows([]string{"tenant_id"}))
		if _, ok, err := r.ResolveTenantByClientID(t.Context(), "x"); ok || err != nil {
			t.Fatalf("ok=%v err=%v", ok, err)
		}
	})

	t.Run("unknown client is not found, not an error", func(t *testing.T) {
		r, mock := newGateResolverMock(t)
		mock.ExpectQuery(`FROM "clients"`).WillReturnRows(sqlmock.NewRows([]string{"tenant_id"}))
		_, ok, err := r.ResolveTenantByClientID(t.Context(), "nobody")
		if ok || err != nil {
			t.Fatalf("ok=%v err=%v", ok, err)
		}
	})

	t.Run("client lookup error is returned so the gates fail closed", func(t *testing.T) {
		r, mock := newGateResolverMock(t)
		mock.ExpectQuery(`FROM "clients"`).WillReturnError(errors.New("db down"))
		if _, _, err := r.ResolveTenantByClientID(t.Context(), "x"); err == nil {
			t.Fatal("want error")
		}
	})

	t.Run("slug resolves a tenant", func(t *testing.T) {
		r, mock := newGateResolverMock(t)
		mock.ExpectQuery(`FROM "tenants"`).WithArgs("acme", 1).
			WillReturnRows(sqlmock.NewRows([]string{"tenant_id", "status"}).AddRow(int64(7), "active"))
		got, ok, err := r.ResolveTenantBySlug(t.Context(), "acme")
		if err != nil || !ok || got.ID != 7 || got.Status != "active" {
			t.Fatalf("got %+v ok=%v err=%v", got, ok, err)
		}
	})

	t.Run("database error is returned so the gates fail closed", func(t *testing.T) {
		r, mock := newGateResolverMock(t)
		mock.ExpectQuery(`FROM "tenants"`).WillReturnError(errors.New("db down"))
		if _, _, err := r.ResolveTenantBySlug(t.Context(), "acme"); err == nil {
			t.Fatal("want error")
		}
	})

	t.Run("bare system host slug resolves to nothing without a query", func(t *testing.T) {
		r, mock := newGateResolverMock(t)
		if _, ok, err := r.ResolveTenantBySlug(t.Context(), ""); ok || err != nil {
			t.Fatalf("ok=%v err=%v", ok, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	// MTN-003: the post-auth check on session-less credentials.
	t.Run("status by id reads a live tenant", func(t *testing.T) {
		r, mock := newGateResolverMock(t)
		mock.ExpectQuery(`FROM "tenants"`).
			WillReturnRows(sqlmock.NewRows([]string{"tenant_id", "status"}).AddRow(int64(7), "suspended"))
		status, ok, err := r.TenantStatusByID(t.Context(), 7)
		if err != nil || !ok || status != "suspended" {
			t.Fatalf("status=%q ok=%v err=%v", status, ok, err)
		}
	})

	t.Run("status by id keeps a miss apart from an error", func(t *testing.T) {
		r, mock := newGateResolverMock(t)
		mock.ExpectQuery(`FROM "tenants"`).WillReturnRows(sqlmock.NewRows([]string{"status"}))
		if _, ok, err := r.TenantStatusByID(t.Context(), 7); ok || err != nil {
			t.Fatalf("ok=%v err=%v", ok, err)
		}
		mock.ExpectQuery(`FROM "tenants"`).WillReturnError(errors.New("db down"))
		if _, _, err := r.TenantStatusByID(t.Context(), 7); err == nil {
			t.Fatal("want error")
		}
	})
}
