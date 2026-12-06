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
	// The writes below reach other domains' rows; a direct (non-tx) unit skips them.
	RevokeTenantSessions(ctx context.Context, tenantID int64) error
	DeactivateTenantUsers(ctx context.Context, tenantID int64) error
	DeactivateRemovedMember(ctx context.Context, tenantID, userID int64) error
	RetargetSystemClientHosts(ctx context.Context, tenantID int64, oldName, newName string) error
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

func (t *directTransaction) RevokeTenantSessions(context.Context, int64) error { return nil }

func (t *directTransaction) DeactivateTenantUsers(context.Context, int64) error { return nil }

func (t *directTransaction) DeactivateRemovedMember(context.Context, int64, int64) error { return nil }

func (t *directTransaction) RetargetSystemClientHosts(context.Context, int64, string, string) error {
	return nil
}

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
			db:               u.db,
			tenantRepo:       u.tenantRepo,
			tenantMemberRepo: u.tenantMemberRepo,
			cascadeModels:    u.cascadeModels,
		})
	})
}

// gormTransaction's repositories join the transaction through the ctx each
// call gets (ADR-0005), so it hands them out unchanged.
type gormTransaction struct {
	db               *gorm.DB
	tenantRepo       TenantRepository
	tenantMemberRepo TenantMemberRepository
	cascadeModels    []any
}

func (t *gormTransaction) TenantRepository() TenantRepository {
	return t.tenantRepo
}

func (t *gormTransaction) TenantMemberRepository() TenantMemberRepository {
	return t.tenantMemberRepo
}

func (t *gormTransaction) DeleteTenantCascade(ctx context.Context, tenantID int64) error {
	return t.tenantRepo.DeleteCascade(ctx, tenantID, t.cascadeModels)
}

func (t *gormTransaction) RevokeTenantSessions(ctx context.Context, tenantID int64) error {
	return revokeTenantSessions(database.Conn(ctx, t.db), tenantID)
}

func (t *gormTransaction) DeactivateTenantUsers(ctx context.Context, tenantID int64) error {
	return deactivateTenantUsers(database.Conn(ctx, t.db), tenantID)
}

func (t *gormTransaction) DeactivateRemovedMember(ctx context.Context, tenantID, userID int64) error {
	return deactivateRemovedMember(database.Conn(ctx, t.db), tenantID, userID)
}

func (t *gormTransaction) RetargetSystemClientHosts(ctx context.Context, tenantID int64, oldName, newName string) error {
	return retargetSystemClientHosts(database.Conn(ctx, t.db), tenantID, oldName, newName)
}
