package tenant

import (
	"context"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"

	"gorm.io/gorm"
)

// Transaction exposes tenant repositories scoped to a single transaction.
type Transaction interface {
	TenantRepository() TenantRepository
	TenantMemberRepository() TenantMemberRepository
	DeleteTenantCascade(ctx context.Context, tenantID int64) error
	// Tx returns the underlying GORM transaction, or nil for direct (non-tx) units.
	Tx() *gorm.DB
}

// UnitOfWork wraps transaction management so services do not depend on GORM.
// fn's ctx carries the transaction (database.RunInTx), so a write reached
// through database.Conn, such as an outbox event, commits with it.
type UnitOfWork interface {
	Do(ctx context.Context, fn func(ctx context.Context, tx Transaction) error) error
}

type directUnitOfWork struct {
	tenantRepo       TenantRepository
	tenantMemberRepo TenantMemberRepository
}

func newDirectUnitOfWork(tenantRepo TenantRepository, tenantMemberRepo TenantMemberRepository) UnitOfWork {
	return &directUnitOfWork{
		tenantRepo:       tenantRepo,
		tenantMemberRepo: tenantMemberRepo,
	}
}

func (u *directUnitOfWork) Do(ctx context.Context, fn func(ctx context.Context, tx Transaction) error) error {
	return fn(ctx, &directTransaction{
		tenantRepo:       u.tenantRepo,
		tenantMemberRepo: u.tenantMemberRepo,
	})
}

type directTransaction struct {
	tenantRepo       TenantRepository
	tenantMemberRepo TenantMemberRepository
}

func (t *directTransaction) TenantRepository() TenantRepository {
	return t.tenantRepo
}

func (t *directTransaction) TenantMemberRepository() TenantMemberRepository {
	return t.tenantMemberRepo
}

func (t *directTransaction) DeleteTenantCascade(context.Context, int64) error {
	return nil
}

func (t *directTransaction) Tx() *gorm.DB { return nil }

type gormUnitOfWork struct {
	db               *gorm.DB
	tenantRepo       TenantRepository
	tenantMemberRepo TenantMemberRepository
	cascadeModels    []any
}

func NewGormUnitOfWork(db *gorm.DB, tenantRepo TenantRepository, tenantMemberRepo TenantMemberRepository, cascadeModels []any) UnitOfWork {
	return &gormUnitOfWork{
		db:               db,
		tenantRepo:       tenantRepo,
		tenantMemberRepo: tenantMemberRepo,
		cascadeModels:    cascadeModels,
	}
}

func (u *gormUnitOfWork) Do(ctx context.Context, fn func(ctx context.Context, tx Transaction) error) error {
	if u == nil || u.db == nil {
		if u == nil {
			return fn(ctx, &directTransaction{})
		}
		return fn(ctx, &directTransaction{
			tenantRepo:       u.tenantRepo,
			tenantMemberRepo: u.tenantMemberRepo,
		})
	}
	return database.RunInTx(ctx, u.db, func(txCtx context.Context) error {
		return fn(txCtx, &gormTransaction{
			tx:               database.Conn(txCtx, u.db),
			tenantRepo:       u.tenantRepo,
			tenantMemberRepo: u.tenantMemberRepo,
			cascadeModels:    u.cascadeModels,
		})
	})
}

type gormTransaction struct {
	tx               *gorm.DB
	tenantRepo       TenantRepository
	tenantMemberRepo TenantMemberRepository
	cascadeModels    []any
}

func (t *gormTransaction) TenantRepository() TenantRepository {
	return t.tenantRepo.WithTx(t.tx)
}

func (t *gormTransaction) TenantMemberRepository() TenantMemberRepository {
	return t.tenantMemberRepo.WithTx(t.tx)
}

func (t *gormTransaction) DeleteTenantCascade(ctx context.Context, tenantID int64) error {
	return t.tenantRepo.DeleteCascade(ctx, t.tx, tenantID, t.cascadeModels)
}

func (t *gormTransaction) Tx() *gorm.DB { return t.tx }
