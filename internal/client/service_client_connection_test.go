package client

import (
	"context"
	"errors"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClientService_GetConnections(t *testing.T) {
	clientUUID := uuid.New()

	t.Run("client not found", func(t *testing.T) {
		gormDB, _ := newMockGormDB(t)
		clientRepo := &mockClientRepo{findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Client, error) { return nil, nil }}
		svc := buildConnSvc(gormDB, clientRepo, &mockIdentityProviderReader{}, &mockActorReader{})
		result, err := svc.GetConnections(context.Background(), clientUUID, 1)
		require.Error(t, err)
		assert.Nil(t, result)
	})

	t.Run("repo error", func(t *testing.T) {
		gormDB, _ := newMockGormDB(t)
		clientRepo := &mockClientRepo{findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Client, error) { return nil, errors.New("db error") }}
		svc := buildConnSvc(gormDB, clientRepo, &mockIdentityProviderReader{}, &mockActorReader{})
		result, err := svc.GetConnections(context.Background(), clientUUID, 1)
		require.Error(t, err)
		assert.Nil(t, result)
	})

	t.Run("success with connections", func(t *testing.T) {
		gormDB, _ := newMockGormDB(t)
		idpModel := IdentityProvider{IdentityProviderID: 1, IdentityProviderUUID: uuid.New(), Name: "google"}
		connections := []ClientIdentityProvider{{ClientIdentityProviderUUID: uuid.New(), Enabled: boolPtrTest(true), IsDefault: true, IdentityProvider: &idpModel}}
		clientRepo := &mockClientRepo{findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Client, error) {
			return &Client{ClientID: 1, TenantID: 1, ConnectedProviders: &connections}, nil
		}}
		svc := buildConnSvc(gormDB, clientRepo, &mockIdentityProviderReader{}, &mockActorReader{})
		result, err := svc.GetConnections(context.Background(), clientUUID, 1)
		require.NoError(t, err)
		assert.Len(t, result, 1)
	})

	t.Run("success no connections", func(t *testing.T) {
		gormDB, _ := newMockGormDB(t)
		clientRepo := &mockClientRepo{findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Client, error) {
			return &Client{ClientID: 1, TenantID: 1}, nil
		}}
		svc := buildConnSvc(gormDB, clientRepo, &mockIdentityProviderReader{}, &mockActorReader{})
		result, err := svc.GetConnections(context.Background(), clientUUID, 1)
		require.NoError(t, err)
		assert.Empty(t, result)
	})
}

func TestClientService_AddConnection(t *testing.T) {
	clientUUID := uuid.New()
	idpUUID := uuid.New()
	actorUUID := uuid.New()

	activeClient := func() *Client { return &Client{ClientID: 1, TenantID: 1, Name: "c1"} }
	// Must hold an identity in the tenant: every connection/URI mutation now
	// asserts tenant membership rather than only stamping an audit id.
	activeUser := func() *shared.ActorRef { return actorUser(1) }
	activeIDP := func() *IdentityProvider { return &IdentityProvider{IdentityProviderID: 1, TenantID: 1, Name: "google"} }

	t.Run("client not found", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Client, error) { return nil, nil }}
		svc := buildConnSvc(gormDB, clientRepo, &mockIdentityProviderReader{}, &mockActorReader{})
		_, err := svc.AddConnection(context.Background(), clientUUID, 1, idpUUID, false, true, 0, actorUUID)
		require.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("actor not found", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Client, error) { return activeClient(), nil }}
		userRepo := &mockActorReader{findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return nil, nil }}
		svc := buildConnSvc(gormDB, clientRepo, &mockIdentityProviderReader{}, userRepo)
		_, err := svc.AddConnection(context.Background(), clientUUID, 1, idpUUID, false, true, 0, actorUUID)
		require.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("tenant mismatch", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Client, error) { return &Client{ClientID: 1, TenantID: 99}, nil }}
		userRepo := &mockActorReader{findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return activeUser(), nil }}
		svc := buildConnSvc(gormDB, clientRepo, &mockIdentityProviderReader{}, userRepo)
		_, err := svc.AddConnection(context.Background(), clientUUID, 1, idpUUID, false, true, 0, actorUUID)
		require.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("identity provider not found", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Client, error) { return activeClient(), nil }}
		userRepo := &mockActorReader{findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return activeUser(), nil }}
		idpRepo := &mockIdentityProviderReader{findByUUIDFn: func(any, ...string) (*IdentityProvider, error) { return nil, nil }}
		svc := buildConnSvc(gormDB, clientRepo, idpRepo, userRepo)
		_, err := svc.AddConnection(context.Background(), clientUUID, 1, idpUUID, false, true, 0, actorUUID)
		require.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("identity provider tenant mismatch", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Client, error) { return activeClient(), nil }}
		userRepo := &mockActorReader{findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return activeUser(), nil }}
		idpRepo := &mockIdentityProviderReader{findByUUIDFn: func(any, ...string) (*IdentityProvider, error) {
			return &IdentityProvider{IdentityProviderID: 1, TenantID: 99, Name: "google"}, nil
		}}
		svc := buildConnSvc(gormDB, clientRepo, idpRepo, userRepo)
		_, err := svc.AddConnection(context.Background(), clientUUID, 1, idpUUID, false, true, 0, actorUUID)
		// Exactly the missing-provider answer: a 403 told the caller it exists (TST-013).
		require.EqualError(t, err, "identity provider not found")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("duplicate connection", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT \* FROM "client_identity_providers" WHERE.*client_id = \$1.*identity_provider_id = \$2`).
			WithArgs(int64(1), int64(1), 1).
			WillReturnRows(cipRows())
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Client, error) { return activeClient(), nil }}
		userRepo := &mockActorReader{findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return activeUser(), nil }}
		idpRepo := &mockIdentityProviderReader{findByUUIDFn: func(any, ...string) (*IdentityProvider, error) { return activeIDP(), nil }}
		svc := buildConnSvc(gormDB, clientRepo, idpRepo, userRepo)
		_, err := svc.AddConnection(context.Background(), clientUUID, 1, idpUUID, false, true, 0, actorUUID)
		require.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("success", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT \* FROM "client_identity_providers" WHERE.*client_id = \$1.*identity_provider_id = \$2`).
			WithArgs(int64(1), int64(1), 1).
			WillReturnRows(cipEmptyRows())
		mock.ExpectQuery(`INSERT INTO "client_identity_providers"`).
			WillReturnRows(cipInsertRow())
		mock.ExpectCommit()
		clientRepo := &mockClientRepo{findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Client, error) { return activeClient(), nil }}
		userRepo := &mockActorReader{findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return activeUser(), nil }}
		idpRepo := &mockIdentityProviderReader{findByUUIDFn: func(any, ...string) (*IdentityProvider, error) { return activeIDP(), nil }}
		svc := buildConnSvc(gormDB, clientRepo, idpRepo, userRepo)
		result, err := svc.AddConnection(context.Background(), clientUUID, 1, idpUUID, false, true, 0, actorUUID)
		require.NoError(t, err)
		assert.NotNil(t, result)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("success as default unsets others", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT \* FROM "client_identity_providers" WHERE.*client_id = \$1.*identity_provider_id = \$2`).
			WithArgs(int64(1), int64(1), 1).
			WillReturnRows(cipEmptyRows())
		mock.ExpectExec(`UPDATE "client_identity_providers" SET.*is_default`).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectQuery(`INSERT INTO "client_identity_providers"`).
			WillReturnRows(cipInsertRow())
		mock.ExpectCommit()
		clientRepo := &mockClientRepo{findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Client, error) { return activeClient(), nil }}
		userRepo := &mockActorReader{findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return activeUser(), nil }}
		idpRepo := &mockIdentityProviderReader{findByUUIDFn: func(any, ...string) (*IdentityProvider, error) { return activeIDP(), nil }}
		svc := buildConnSvc(gormDB, clientRepo, idpRepo, userRepo)
		result, err := svc.AddConnection(context.Background(), clientUUID, 1, idpUUID, true, true, 0, actorUUID)
		require.NoError(t, err)
		assert.NotNil(t, result)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestClientService_UpdateConnection(t *testing.T) {
	clientUUID := uuid.New()
	connUUID := uuid.New()
	actorUUID := uuid.New()

	clientID10 := func() *Client { return &Client{ClientID: 10, TenantID: 1, Name: "c1"} }
	// Must hold an identity in the tenant: every connection/URI mutation now
	// asserts tenant membership rather than only stamping an audit id.
	activeUser := func() *shared.ActorRef { return actorUser(1) }

	t.Run("client not found", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Client, error) { return nil, nil }}
		svc := buildConnSvc(gormDB, clientRepo, &mockIdentityProviderReader{}, &mockActorReader{})
		_, err := svc.UpdateConnection(context.Background(), clientUUID, 1, connUUID, boolPtrTest(false), boolPtrTest(true), intPtrTest(0), nil, actorUUID)
		require.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("connection not found", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT \* FROM "client_identity_providers" WHERE.*client_identity_provider_uuid = \$1.*tenant_id = \$2`).
			WithArgs(connUUID.String(), int64(1), 1).
			WillReturnRows(cipEmptyRows())
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Client, error) { return clientID10(), nil }}
		userRepo := &mockActorReader{findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return activeUser(), nil }}
		svc := buildConnSvc(gormDB, clientRepo, &mockIdentityProviderReader{}, userRepo)
		_, err := svc.UpdateConnection(context.Background(), clientUUID, 1, connUUID, boolPtrTest(false), boolPtrTest(true), intPtrTest(0), nil, actorUUID)
		require.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("connection belongs to another client", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT \* FROM "client_identity_providers" WHERE.*client_identity_provider_uuid = \$1.*tenant_id = \$2`).
			WithArgs(connUUID.String(), int64(1), 1).
			WillReturnRows(cipRows())
		mock.ExpectQuery(`SELECT \* FROM "identity_providers"`).WillReturnRows(idpPreloadRows())
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Client, error) { return &Client{ClientID: 1, TenantID: 1}, nil }}
		userRepo := &mockActorReader{findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return activeUser(), nil }}
		svc := buildConnSvc(gormDB, clientRepo, &mockIdentityProviderReader{}, userRepo)
		_, err := svc.UpdateConnection(context.Background(), clientUUID, 1, connUUID, boolPtrTest(false), boolPtrTest(true), intPtrTest(0), nil, actorUUID)
		require.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("success", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT \* FROM "client_identity_providers" WHERE.*client_identity_provider_uuid = \$1.*tenant_id = \$2`).
			WithArgs(connUUID.String(), int64(1), 1).
			WillReturnRows(cipRows())
		mock.ExpectQuery(`SELECT \* FROM "identity_providers"`).WillReturnRows(idpPreloadRows())
		mock.ExpectExec(`UPDATE "client_identity_providers" SET`).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()
		clientRepo := &mockClientRepo{findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Client, error) { return clientID10(), nil }}
		userRepo := &mockActorReader{findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return activeUser(), nil }}
		svc := buildConnSvc(gormDB, clientRepo, &mockIdentityProviderReader{}, userRepo)
		result, err := svc.UpdateConnection(context.Background(), clientUUID, 1, connUUID, boolPtrTest(false), boolPtrTest(true), intPtrTest(5), nil, actorUUID)
		require.NoError(t, err)
		assert.NotNil(t, result)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestClientService_RemoveConnection(t *testing.T) {
	clientUUID := uuid.New()
	connUUID := uuid.New()
	actorUUID := uuid.New()

	clientID10 := func() *Client { return &Client{ClientID: 10, TenantID: 1, Name: "c1"} }
	// Must hold an identity in the tenant: every connection/URI mutation now
	// asserts tenant membership rather than only stamping an audit id.
	activeUser := func() *shared.ActorRef { return actorUser(1) }

	t.Run("client not found", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Client, error) { return nil, nil }}
		svc := buildConnSvc(gormDB, clientRepo, &mockIdentityProviderReader{}, &mockActorReader{})
		_, err := svc.RemoveConnection(context.Background(), clientUUID, 1, connUUID, actorUUID)
		require.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("connection not found", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT \* FROM "client_identity_providers" WHERE.*client_identity_provider_uuid = \$1.*tenant_id = \$2`).
			WithArgs(connUUID.String(), int64(1), 1).
			WillReturnRows(cipEmptyRows())
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Client, error) { return clientID10(), nil }}
		userRepo := &mockActorReader{findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return activeUser(), nil }}
		svc := buildConnSvc(gormDB, clientRepo, &mockIdentityProviderReader{}, userRepo)
		_, err := svc.RemoveConnection(context.Background(), clientUUID, 1, connUUID, actorUUID)
		require.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("system connection cannot be removed", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT \* FROM "client_identity_providers" WHERE.*client_identity_provider_uuid = \$1.*tenant_id = \$2`).
			WithArgs(connUUID.String(), int64(1), 1).
			WillReturnRows(cipRows())
		mock.ExpectQuery(`SELECT \* FROM "identity_providers"`).WillReturnRows(idpPreloadSystemRows())
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Client, error) { return clientID10(), nil }}
		userRepo := &mockActorReader{findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return activeUser(), nil }}
		svc := buildConnSvc(gormDB, clientRepo, &mockIdentityProviderReader{}, userRepo)
		_, err := svc.RemoveConnection(context.Background(), clientUUID, 1, connUUID, actorUUID)
		require.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("success", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT \* FROM "client_identity_providers" WHERE.*client_identity_provider_uuid = \$1.*tenant_id = \$2`).
			WithArgs(connUUID.String(), int64(1), 1).
			WillReturnRows(cipRows())
		mock.ExpectQuery(`SELECT \* FROM "identity_providers"`).WillReturnRows(idpPreloadRows())
		// The client-stays-usable invariant counts the remaining enabled
		// connections before allowing the removal.
		mock.ExpectQuery(`SELECT \* FROM "client_identity_providers" WHERE client_id = \$1`).
			WillReturnRows(cipTwoEnabledRows())
		// FindByClientID preloads the provider relation for each connection.
		mock.ExpectQuery(`SELECT \* FROM "identity_providers"`).WillReturnRows(idpPreloadRows())
		mock.ExpectExec(`UPDATE "client_identity_providers" SET "deleted_at"=`).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()
		clientRepo := &mockClientRepo{findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Client, error) { return clientID10(), nil }}
		userRepo := &mockActorReader{findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return activeUser(), nil }}
		svc := buildConnSvc(gormDB, clientRepo, &mockIdentityProviderReader{}, userRepo)
		result, err := svc.RemoveConnection(context.Background(), clientUUID, 1, connUUID, actorUUID)
		require.NoError(t, err)
		assert.NotNil(t, result)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	// Removing the last enabled connection would leave the client with no way to
	// sign in — the hosted login page would render no options at all.
	t.Run("only enabled connection cannot be removed", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT \* FROM "client_identity_providers" WHERE.*client_identity_provider_uuid = \$1.*tenant_id = \$2`).
			WithArgs(connUUID.String(), int64(1), 1).
			WillReturnRows(cipRows())
		mock.ExpectQuery(`SELECT \* FROM "identity_providers"`).WillReturnRows(idpPreloadRows())
		mock.ExpectQuery(`SELECT \* FROM "client_identity_providers" WHERE client_id = \$1`).
			WillReturnRows(cipOnlyOneEnabledRow())
		// FindByClientID preloads the provider relation for each connection.
		mock.ExpectQuery(`SELECT \* FROM "identity_providers"`).WillReturnRows(idpPreloadRows())
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Client, error) { return clientID10(), nil }}
		userRepo := &mockActorReader{findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return activeUser(), nil }}
		svc := buildConnSvc(gormDB, clientRepo, &mockIdentityProviderReader{}, userRepo)
		_, err := svc.RemoveConnection(context.Background(), clientUUID, 1, connUUID, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "only enabled identity provider")
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// TEN-006: on a seeded system client, adding a default connection must not
// demote the built-in provider (UnsetDefaultForClient bypassed its guard).
func TestClientService_AddConnection_SystemClientKeepsBuiltInDefault(t *testing.T) {
	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT \* FROM "client_identity_providers" WHERE.*client_id = \$1.*identity_provider_id = \$2`).
		WillReturnRows(cipEmptyRows())
	mock.ExpectQuery(`SELECT \* FROM "client_identity_providers" WHERE client_id = \$1`).
		WillReturnRows(cipRows()) // connection 1: provider 100, default
	mock.ExpectQuery(`SELECT \* FROM "identity_providers"`).
		WillReturnRows(sqlmock.NewRows([]string{"identity_provider_id", "is_system"}).AddRow(100, true))
	mock.ExpectRollback()
	clientRepo := &mockClientRepo{findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Client, error) {
		return &Client{ClientID: 10, TenantID: 1, Name: "auth-identity", IsSystem: true}, nil
	}}
	userRepo := &mockActorReader{findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return actorUser(1), nil }}
	idpRepo := &mockIdentityProviderReader{findByUUIDFn: func(any, ...string) (*IdentityProvider, error) {
		return &IdentityProvider{IdentityProviderID: 200, TenantID: 1, Name: "google"}, nil
	}}
	svc := buildConnSvc(gormDB, clientRepo, idpRepo, userRepo)

	_, err := svc.AddConnection(context.Background(), uuid.New(), 1, uuid.New(), true, true, 0, uuid.New())

	require.Error(t, err)
	assert.Contains(t, err.Error(), "built-in identity provider must remain the default")
	assert.NoError(t, mock.ExpectationsWereMet())
}

// TEN-006: promoting another connection to default on a seeded system client
// must not demote the built-in provider either.
func TestClientService_UpdateConnection_SystemClientKeepsBuiltInDefault(t *testing.T) {
	now := time.Now()
	cols := []string{"client_identity_provider_id", "client_identity_provider_uuid", "tenant_id", "client_id",
		"identity_provider_id", "is_default", "enabled", "display_order", "created_at", "updated_at"}
	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT \* FROM "client_identity_providers" WHERE.*client_identity_provider_uuid = \$1`).
		WillReturnRows(sqlmock.NewRows(cols).AddRow(2, uuid.New(), 1, 10, 200, false, true, 1, now, now))
	mock.ExpectQuery(`SELECT \* FROM "identity_providers"`).
		WillReturnRows(sqlmock.NewRows([]string{"identity_provider_id", "is_system"}).AddRow(200, false))
	mock.ExpectQuery(`SELECT \* FROM "client_identity_providers" WHERE client_id = \$1`).
		WillReturnRows(sqlmock.NewRows(cols).
			AddRow(1, uuid.New(), 1, 10, 100, true, true, 0, now, now).
			AddRow(2, uuid.New(), 1, 10, 200, false, true, 1, now, now))
	mock.ExpectQuery(`SELECT \* FROM "identity_providers"`).
		WillReturnRows(sqlmock.NewRows([]string{"identity_provider_id", "is_system"}).AddRow(100, true).AddRow(200, false))
	mock.ExpectRollback()
	clientRepo := &mockClientRepo{findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Client, error) {
		return &Client{ClientID: 10, TenantID: 1, Name: "auth-identity", IsSystem: true}, nil
	}}
	userRepo := &mockActorReader{findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return actorUser(1), nil }}
	svc := buildConnSvc(gormDB, clientRepo, &mockIdentityProviderReader{}, userRepo)

	_, err := svc.UpdateConnection(context.Background(), uuid.New(), 1, uuid.New(), boolPtrTest(true), nil, nil, nil, uuid.New())

	require.Error(t, err)
	assert.Contains(t, err.Error(), "built-in identity provider must remain the default")
	assert.NoError(t, mock.ExpectationsWereMet())
}
