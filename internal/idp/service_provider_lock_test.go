package idp

import (
	"context"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
)

// DAT-013: Update row-locks the provider before the full read it later saves
// back, so two concurrent edits queue instead of reverting each other.
func TestIdentityProviderService_Update_LocksBeforeRead(t *testing.T) {
	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectRollback()
	var calls []string
	idpRepo := &mockIdentityProviderRepo{
		lockByUUIDFn: func(any) error { calls = append(calls, "lock"); return nil },
		findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) {
			calls = append(calls, "find")
			return nil, nil
		},
	}
	svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: &mockActorReader{}})
	_, err := svc.Update(context.Background(), updateInput(uuid.New(), "n", "d", "local", "password", datatypes.JSON(`{}`), "active", 1, uuid.New()))

	require.Error(t, err)
	assert.Equal(t, []string{"lock", "find"}, calls)
}

func TestIdentityProviderRepository_LockByUUID(t *testing.T) {
	gormDB, mock := newMockGormDB(t)
	id := uuid.New()
	mock.ExpectExec(regexp.QuoteMeta("SELECT 1 FROM identity_providers WHERE identity_provider_uuid = $1 FOR UPDATE")).
		WithArgs(id).WillReturnResult(sqlmock.NewResult(0, 1))
	require.NoError(t, NewIdentityProviderRepository(gormDB).LockByUUID(context.Background(), id))
	require.NoError(t, mock.ExpectationsWereMet())
}
