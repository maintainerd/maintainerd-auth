package tenant

import (
	"context"
	"errors"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestDirectUnitOfWork_Do(t *testing.T) {
	tenantRepo := &mockTenantRepo{}
	memberRepo := &mockTenantMemberRepo{}
	uow := newDirectUnitOfWork(tenantRepo, memberRepo)

	t.Run("success exposes direct repositories", func(t *testing.T) {
		called := false

		err := uow.Do(context.Background(), func(_ context.Context, tx Transaction) error {
			called = true
			assert.Same(t, tenantRepo, tx.TenantRepository())
			assert.Same(t, memberRepo, tx.TenantMemberRepository())
			return tx.DeleteTenantCascade(context.Background(), 1)
		})

		require.NoError(t, err)
		assert.True(t, called)
	})

	t.Run("propagates callback error", func(t *testing.T) {
		expected := errors.New("callback failed")

		err := uow.Do(context.Background(), func(context.Context, Transaction) error {
			return expected
		})

		require.ErrorIs(t, err, expected)
	})
}

func TestGormUnitOfWork_DoWithoutDB(t *testing.T) {
	tenantRepo := &mockTenantRepo{}
	memberRepo := &mockTenantMemberRepo{}

	t.Run("nil receiver still invokes callback", func(t *testing.T) {
		var uow *gormUnitOfWork
		called := false

		err := uow.Do(context.Background(), func(_ context.Context, tx Transaction) error {
			called = true
			assert.Nil(t, tx.TenantRepository())
			assert.Nil(t, tx.TenantMemberRepository())
			return nil
		})

		require.NoError(t, err)
		assert.True(t, called)
	})

	t.Run("nil db uses direct transaction with repositories", func(t *testing.T) {
		uow := NewGormUnitOfWork(nil, tenantRepo, memberRepo, nil)

		err := uow.Do(context.Background(), func(_ context.Context, tx Transaction) error {
			assert.Same(t, tenantRepo, tx.TenantRepository())
			assert.Same(t, memberRepo, tx.TenantMemberRepository())
			return nil
		})

		require.NoError(t, err)
	})
}

// ADR-0005: the callback's ctx carries the unit's transaction, so a write
// reached through database.Conn, or through the unit's repositories, commits
// with it.
func TestGormUnitOfWork_DoPassesTransactionCtx(t *testing.T) {
	db, mock := newMockGormDB(t)
	uow := NewGormUnitOfWork(db, NewTenantRepository(db), NewTenantMemberRepository(db), nil)
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT \* FROM "tenants" WHERE name = \$1`).WillReturnRows(sqlmock.NewRows([]string{"tenant_id"}))
	mock.ExpectCommit()

	err := uow.Do(context.Background(), func(ctx context.Context, tx Transaction) error {
		conn := database.Conn(ctx, db)
		_, inTx := conn.Statement.ConnPool.(gorm.TxCommitter)
		assert.True(t, inTx, "ctx carries the transaction")
		_, err := tx.TenantRepository().FindByName(ctx, "acme")
		return err
	})
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}
