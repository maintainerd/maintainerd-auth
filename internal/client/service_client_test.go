package client

import (
	"context"
	"errors"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func buildClientService(t *testing.T, clientRepo *mockClientRepo, idpRepo *mockIdentityProviderReader, userRepo *mockActorReader) ClientService {
	t.Helper()
	db, _ := newMockGormDB(t)
	return newTestClientService(db, clientRepo, &mockClientURIRepo{}, idpRepo,
		&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
		&mockAPIReader{}, userRepo, nil, nil)
}

// helper: builds a full ClientService with all mock repos exposed
func buildFullClientService(
	t *testing.T,
	clientRepo *mockClientRepo,
	clientURIRepo *mockClientURIRepo,
	idpRepo *mockIdentityProviderReader,
	permRepo *mockPermissionReader,
	cpRepo *mockClientPermissionRepo,
	caRepo *mockClientAPIRepo,
	apiRepo *mockAPIReader,
	userRepo *mockActorReader,
	authEventSvc authevent.AuthEventService,
) ClientService {
	t.Helper()
	db, _ := newMockGormDB(t)
	return newTestClientService(db, clientRepo, clientURIRepo, idpRepo, permRepo, cpRepo, caRepo, &mockClientRoleRepo{}, &mockRoleReader{}, apiRepo, userRepo, authEventSvc, nil)
}

func clientWithIDP(tenantID int64) *Client {
	idp := IdentityProvider{
		IdentityProviderID: 1,
		TenantID:           tenantID,
		Tenant:             &Tenant{TenantID: tenantID, IsSystem: true},
	}
	connections := []ClientIdentityProvider{
		{IdentityProviderID: idp.IdentityProviderID, IdentityProvider: &idp, IsDefault: true, Enabled: boolPtrTest(true)},
	}
	return &Client{
		ClientID:           1,
		ClientUUID:         uuid.New(),
		Name:               "test",
		TenantID:           tenantID,
		Status:             shared.StatusActive,
		IdentityProviderID: idp.IdentityProviderID,
		IdentityProvider:   &idp,
		ConnectedProviders: &connections,
	}
}

func actorUser(tenantID int64) *shared.ActorRef {
	return &shared.ActorRef{UserID: 1, TenantIDs: []int64{tenantID}}
}

// actorReader returns a user repo whose actor holds an identity in tenantID, which
// is what requireActorTenantAccess demands on every grant mutation.
func actorReader(tenantID int64) *mockActorReader {
	return &mockActorReader{
		findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return actorUser(tenantID), nil },
	}
}

// ===========================================================================
// Get
// ===========================================================================

func TestClientService_Get(t *testing.T) {
	idpUUID := uuid.New().String()

	t.Run("idp not found - returns empty result", func(t *testing.T) {
		idpRepo := &mockIdentityProviderReader{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) { return nil, nil },
		}
		svc := buildClientService(t, &mockClientRepo{}, idpRepo, &mockActorReader{})
		res, err := svc.Get(context.Background(), ClientServiceGetFilter{IdentityProviderUUID: &idpUUID, TenantID: 1})
		require.NoError(t, err)
		assert.NotNil(t, res)
		assert.Empty(t, res.Data)
	})

	t.Run("paginate error", func(t *testing.T) {
		clientRepo := &mockClientRepo{
			findPaginatedFn: func(_ ClientRepositoryGetFilter) (*PaginationResult[Client], error) {
				return nil, errors.New("db error")
			},
		}
		svc := buildClientService(t, clientRepo, &mockIdentityProviderReader{}, &mockActorReader{})
		_, err := svc.Get(context.Background(), ClientServiceGetFilter{TenantID: 1})
		require.Error(t, err)
	})

	t.Run("success with no filter - returns empty list", func(t *testing.T) {
		svc := buildClientService(t, &mockClientRepo{}, &mockIdentityProviderReader{}, &mockActorReader{})
		res, err := svc.Get(context.Background(), ClientServiceGetFilter{TenantID: 1})
		require.NoError(t, err)
		assert.NotNil(t, res)
	})

	t.Run("success with data and IDP preloaded", func(t *testing.T) {
		c := clientWithIDP(1)
		uris := []ClientURI{{ClientURIUUID: uuid.New(), URI: "https://cb.example.com", Type: "redirect"}}
		c.ClientURIs = &uris
		clientRepo := &mockClientRepo{
			findPaginatedFn: func(_ ClientRepositoryGetFilter) (*PaginationResult[Client], error) {
				return &PaginationResult[Client]{
					Data: []Client{*c}, Total: 1, Page: 1, Limit: 10, TotalPages: 1,
				}, nil
			},
		}
		idpRepo := &mockIdentityProviderReader{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) {
				return &IdentityProvider{IdentityProviderID: 1, TenantID: 1}, nil
			},
		}
		svc := buildClientService(t, clientRepo, idpRepo, &mockActorReader{})
		res, err := svc.Get(context.Background(), ClientServiceGetFilter{TenantID: 1, IdentityProviderUUID: &idpUUID})
		require.NoError(t, err)
		assert.Len(t, res.Data, 1)
		assert.NotNil(t, res.Data[0].IdentityProvider)
		assert.NotNil(t, res.Data[0].ClientURIs)
	})
}

// ===========================================================================
// GetByUUID
// ===========================================================================

func TestClientService_GetByUUID(t *testing.T) {
	cUUID := uuid.New()

	t.Run("client not found returns error", func(t *testing.T) {
		svc := buildClientService(t, &mockClientRepo{}, &mockIdentityProviderReader{}, &mockActorReader{})
		_, err := svc.GetByUUID(context.Background(), cUUID, 1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("repo error returns error", func(t *testing.T) {
		clientRepo := &mockClientRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Client, error) {
				return nil, errors.New("db error")
			},
		}
		svc := buildClientService(t, clientRepo, &mockIdentityProviderReader{}, &mockActorReader{})
		_, err := svc.GetByUUID(context.Background(), cUUID, 1)
		require.Error(t, err)
	})

	t.Run("success", func(t *testing.T) {
		clientRepo := &mockClientRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Client, error) {
				return &Client{ClientUUID: cUUID}, nil
			},
		}
		svc := buildClientService(t, clientRepo, &mockIdentityProviderReader{}, &mockActorReader{})
		res, err := svc.GetByUUID(context.Background(), cUUID, 1)
		require.NoError(t, err)
		assert.NotNil(t, res)
	})
}

// ===========================================================================
// GetSecretByUUID
//
// TestClientService_GetSecretByUUID stood here and asserted three ways of
// reaching the same unconditional error. The method existed only to back an
// HTTP route that could never succeed, so it — the route, the handler and the
// service method — was removed rather than kept as a permanently-failing part
// of the ClientService contract. RotateSecret is the only secret surface.
// ===========================================================================

// ===========================================================================
// GetConfigByUUID
// ===========================================================================

func TestClientService_GetConfigByUUID(t *testing.T) {
	cUUID := uuid.New()

	t.Run("not found → error", func(t *testing.T) {
		svc := buildClientService(t, &mockClientRepo{}, &mockIdentityProviderReader{}, &mockActorReader{})
		_, err := svc.GetConfigByUUID(context.Background(), cUUID, 1)
		require.Error(t, err)
	})

	t.Run("repo error → propagated", func(t *testing.T) {
		clientRepo := &mockClientRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Client, error) {
				return nil, errors.New("db err")
			},
		}
		svc := buildClientService(t, clientRepo, &mockIdentityProviderReader{}, &mockActorReader{})
		_, err := svc.GetConfigByUUID(context.Background(), cUUID, 1)
		require.Error(t, err)
	})

	t.Run("success", func(t *testing.T) {
		clientRepo := &mockClientRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Client, error) {
				return &Client{Config: []byte(`{"key":"value"}`)}, nil
			},
		}
		svc := buildClientService(t, clientRepo, &mockIdentityProviderReader{}, &mockActorReader{})
		cfg, err := svc.GetConfigByUUID(context.Background(), cUUID, 1)
		require.NoError(t, err)
		assert.NotNil(t, cfg)
	})
}

// ===========================================================================
// Create
// ===========================================================================

func TestClientService_Create(t *testing.T) {
	actorUUID := uuid.New()
	tenantID := int64(1)

	t.Run("invalid identity provider UUID", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := newTestClientService(gormDB, &mockClientRepo{}, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, actorReader(tenantID), nil, nil)
		_, err := svc.Create(context.Background(), tenantID, "test", "Test", "public", "example.com", nil, "active", "not-a-valid-uuid", nil, true, nil, nil, nil, nil, shared.UserActor(actorUUID), nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid identity provider UUID")
	})

	t.Run("identity provider not found", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		idpRepo := &mockIdentityProviderReader{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) { return nil, nil },
		}
		svc := newTestClientService(gormDB, &mockClientRepo{}, &mockClientURIRepo{}, idpRepo,
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, actorReader(tenantID), nil, nil)
		_, err := svc.Create(context.Background(), tenantID, "test", "Test", "public", "example.com", nil, "active", uuid.New().String(), nil, true, nil, nil, nil, nil, shared.UserActor(actorUUID), nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "identity provider not found")
	})

	// TST-013: another tenant's provider answers exactly like a missing one; a
	// 403 told the caller the provider exists.
	t.Run("identity provider of another tenant answers like a missing one", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		idpRepo := &mockIdentityProviderReader{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) {
				return &IdentityProvider{IdentityProviderID: 5, TenantID: tenantID + 1}, nil
			},
		}
		svc := newTestClientService(gormDB, &mockClientRepo{}, &mockClientURIRepo{}, idpRepo,
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, actorReader(tenantID), nil, nil)
		_, err := svc.Create(context.Background(), tenantID, "test", "Test", "public", "example.com", nil, "active", uuid.New().String(), nil, true, nil, nil, nil, nil, shared.UserActor(actorUUID), nil)
		var notFound *apperror.NotFoundError
		require.ErrorAs(t, err, &notFound)
		assert.EqualError(t, err, "identity provider not found")
	})

	t.Run("actor user not found", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		idpRepo := &mockIdentityProviderReader{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) {
				return &IdentityProvider{IdentityProviderID: 1, TenantID: tenantID}, nil
			},
		}
		userRepo := &mockActorReader{
			findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return nil, nil },
		}
		svc := newTestClientService(gormDB, &mockClientRepo{}, &mockClientURIRepo{}, idpRepo,
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, userRepo, nil, nil)
		_, err := svc.Create(context.Background(), tenantID, "test", "Test", "public", "example.com", nil, "active", uuid.New().String(), nil, true, nil, nil, nil, nil, shared.UserActor(actorUUID), nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "actor user not found")
	})

	t.Run("tenant access denied", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		idpRepo := &mockIdentityProviderReader{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) {
				return &IdentityProvider{IdentityProviderID: 1, TenantID: tenantID}, nil
			},
		}
		userRepo := &mockActorReader{
			findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
				return &shared.ActorRef{UserID: 1, TenantIDs: []int64{999}}, nil
			},
		}
		svc := newTestClientService(gormDB, &mockClientRepo{}, &mockClientURIRepo{}, idpRepo,
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, userRepo, nil, nil)
		_, err := svc.Create(context.Background(), tenantID, "test", "Test", "public", "example.com", nil, "active", uuid.New().String(), nil, true, nil, nil, nil, nil, shared.UserActor(actorUUID), nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "access denied")
	})

	t.Run("client name already exists", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		idpRepo := &mockIdentityProviderReader{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) {
				return &IdentityProvider{IdentityProviderID: 1, TenantID: tenantID}, nil
			},
		}
		userRepo := &mockActorReader{
			findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return actorUser(tenantID), nil },
		}
		clientRepo := &mockClientRepo{
			findByNameAndIdentityProviderFn: func(_ string, _ int64, _ int64) (*Client, error) {
				return &Client{}, nil
			},
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, idpRepo,
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, userRepo, nil, nil)
		_, err := svc.Create(context.Background(), tenantID, "test", "Test", "public", "example.com", nil, "active", uuid.New().String(), nil, true, nil, nil, nil, nil, shared.UserActor(actorUUID), nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "already exists")
	})

	t.Run("findByNameAndIdentityProvider error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		idpRepo := &mockIdentityProviderReader{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) {
				return &IdentityProvider{IdentityProviderID: 1, TenantID: tenantID}, nil
			},
		}
		userRepo := &mockActorReader{
			findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return actorUser(tenantID), nil },
		}
		clientRepo := &mockClientRepo{
			findByNameAndIdentityProviderFn: func(_ string, _ int64, _ int64) (*Client, error) {
				return nil, errors.New("db err")
			},
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, idpRepo,
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, userRepo, nil, nil)
		_, err := svc.Create(context.Background(), tenantID, "test", "Test", "public", "example.com", nil, "active", uuid.New().String(), nil, true, nil, nil, nil, nil, shared.UserActor(actorUUID), nil)
		require.Error(t, err)
	})

	t.Run("GenerateIdentifier failure on clientId", func(t *testing.T) {
		orig := generateClientIdentifier
		defer func() { generateClientIdentifier = orig }()
		generateClientIdentifier = func(int) (string, error) { return "", errors.New("rand failure") }

		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		idpRepo := &mockIdentityProviderReader{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) {
				return &IdentityProvider{IdentityProviderID: 1, TenantID: tenantID}, nil
			},
		}
		userRepo := &mockActorReader{
			findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return actorUser(tenantID), nil },
		}
		svc := newTestClientService(gormDB, &mockClientRepo{}, &mockClientURIRepo{}, idpRepo,
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, userRepo, nil, nil)
		_, err := svc.Create(context.Background(), tenantID, "test", "Test", "public", "example.com", nil, "active", uuid.New().String(), nil, true, nil, nil, nil, nil, shared.UserActor(actorUUID), nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "rand failure")
	})

	t.Run("GenerateIdentifier failure on clientSecret", func(t *testing.T) {
		orig := generateClientIdentifier
		defer func() { generateClientIdentifier = orig }()
		callCount := 0
		generateClientIdentifier = func(n int) (string, error) {
			callCount++
			if callCount == 1 {
				return "fake-client-id", nil
			}
			return "", errors.New("rand failure on secret")
		}

		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		idpRepo := &mockIdentityProviderReader{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) {
				return &IdentityProvider{IdentityProviderID: 1, TenantID: tenantID}, nil
			},
		}
		userRepo := &mockActorReader{
			findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return actorUser(tenantID), nil },
		}
		svc := newTestClientService(gormDB, &mockClientRepo{}, &mockClientURIRepo{}, idpRepo,
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, userRepo, nil, nil)
		_, err := svc.Create(context.Background(), tenantID, "test", "Test", "public", "example.com", nil, "active", uuid.New().String(), nil, true, nil, nil, nil, nil, shared.UserActor(actorUUID), nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "rand failure on secret")
	})

	t.Run("createOrUpdate error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		idpRepo := &mockIdentityProviderReader{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) {
				return &IdentityProvider{IdentityProviderID: 1, TenantID: tenantID}, nil
			},
		}
		userRepo := &mockActorReader{
			findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return actorUser(tenantID), nil },
		}
		clientRepo := &mockClientRepo{
			createOrUpdateFn: func(_ *Client) (*Client, error) { return nil, errors.New("save err") },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, idpRepo,
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, userRepo, nil, nil)
		_, err := svc.Create(context.Background(), tenantID, "test", "Test", "public", "example.com", nil, "active", uuid.New().String(), nil, true, nil, nil, nil, nil, shared.UserActor(actorUUID), nil)
		require.Error(t, err)
	})

	t.Run("fetch after save error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		idpRepo := &mockIdentityProviderReader{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) {
				return &IdentityProvider{IdentityProviderID: 1, TenantID: tenantID}, nil
			},
		}
		userRepo := &mockActorReader{
			findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return actorUser(tenantID), nil },
		}
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) { return nil, errors.New("fetch err") },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, idpRepo,
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, userRepo, nil, nil)
		_, err := svc.Create(context.Background(), tenantID, "test", "Test", "public", "example.com", nil, "active", uuid.New().String(), nil, true, nil, nil, nil, nil, shared.UserActor(actorUUID), nil)
		require.Error(t, err)
	})

	t.Run("success", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		expectClientIdentityProviderConnectionInsert(mock)
		mock.ExpectCommit()
		idpRepo := &mockIdentityProviderReader{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) {
				return &IdentityProvider{IdentityProviderID: 1, TenantID: tenantID}, nil
			},
		}
		userRepo := &mockActorReader{
			findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return actorUser(tenantID), nil },
		}
		created := clientWithIDP(tenantID)
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) { return created, nil },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, idpRepo,
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, userRepo, nil, nil)
		res, err := svc.Create(context.Background(), tenantID, "test", "Test", "public", "example.com", nil, "active", uuid.New().String(), nil, true, nil, nil, nil, nil, shared.UserActor(actorUUID), nil)
		require.NoError(t, err)
		assert.NotNil(t, res)
	})
}

// ===========================================================================
// Update
// ===========================================================================

func TestClientService_Update(t *testing.T) {
	cUUID := uuid.New()
	actorUUID := uuid.New()
	tenantID := int64(1)

	t.Run("client not found", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) { return nil, nil },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, actorReader(tenantID), nil, nil)
		_, err := svc.Update(context.Background(), cUUID, tenantID, "n", "d", "pub", "ex.com", nil, "active", nil, testBoolPtr(true), nil, nil, nil, nil, nil, shared.UserActor(actorUUID), nil, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("actor user not found", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) { return clientWithIDP(tenantID), nil },
		}
		userRepo := &mockActorReader{
			findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return nil, nil },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, userRepo, nil, nil)
		_, err := svc.Update(context.Background(), cUUID, tenantID, "n", "d", "pub", "ex.com", nil, "active", nil, testBoolPtr(true), nil, nil, nil, nil, nil, shared.UserActor(actorUUID), nil, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "actor user not found")
	})

	t.Run("default client cannot be updated", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		c := clientWithIDP(tenantID)
		c.IsDefault = true
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) { return c, nil },
		}
		userRepo := &mockActorReader{
			findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return actorUser(tenantID), nil },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, userRepo, nil, nil)
		_, err := svc.Update(context.Background(), cUUID, tenantID, "n", "d", "pub", "ex.com", nil, "active", nil, testBoolPtr(true), nil, nil, nil, nil, nil, shared.UserActor(actorUUID), nil, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "default")
	})

	t.Run("name conflict", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		c := clientWithIDP(tenantID)
		c.Name = "old-name"
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) { return c, nil },
			findByNameAndIdentityProviderFn: func(_ string, _ int64, _ int64) (*Client, error) {
				other := clientWithIDP(tenantID)
				other.ClientUUID = uuid.New()
				return other, nil
			},
		}
		userRepo := &mockActorReader{
			findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return actorUser(tenantID), nil },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, userRepo, nil, nil)
		_, err := svc.Update(context.Background(), cUUID, tenantID, "new-name", "d", "pub", "ex.com", nil, "active", nil, testBoolPtr(true), nil, nil, nil, nil, nil, shared.UserActor(actorUUID), nil, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "already exists")
	})

	t.Run("save error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		c := clientWithIDP(tenantID)
		clientRepo := &mockClientRepo{
			findByUUIDFn:     func(_ any, _ ...string) (*Client, error) { return c, nil },
			createOrUpdateFn: func(_ *Client) (*Client, error) { return nil, errors.New("save err") },
		}
		userRepo := &mockActorReader{
			findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return actorUser(tenantID), nil },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, userRepo, nil, nil)
		_, err := svc.Update(context.Background(), cUUID, tenantID, "test", "d", "pub", "ex.com", nil, "active", nil, testBoolPtr(true), nil, nil, nil, nil, nil, shared.UserActor(actorUUID), nil, nil)
		require.Error(t, err)
	})

	t.Run("success", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		c := clientWithIDP(tenantID)
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) { return c, nil },
		}
		userRepo := &mockActorReader{
			findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return actorUser(tenantID), nil },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, userRepo, nil, nil)
		res, err := svc.Update(context.Background(), cUUID, tenantID, "test", "Test", "pub", "ex.com", nil, "active", nil, testBoolPtr(true), nil, nil, nil, nil, nil, shared.UserActor(actorUUID), nil, nil)
		require.NoError(t, err)
		assert.NotNil(t, res)
	})
}

// ===========================================================================
// SetStatusByUUID
// ===========================================================================

func TestClientService_SetStatusByUUID(t *testing.T) {
	cUUID := uuid.New()
	actorUUID := uuid.New()
	tenantID := int64(1)

	t.Run("client not found", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) { return nil, nil },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, actorReader(tenantID), nil, nil)
		_, err := svc.SetStatusByUUID(context.Background(), cUUID, tenantID, "inactive", actorUUID)
		require.Error(t, err)
	})

	t.Run("actor not found", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) { return clientWithIDP(tenantID), nil },
		}
		userRepo := &mockActorReader{
			findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return nil, nil },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, userRepo, nil, nil)
		_, err := svc.SetStatusByUUID(context.Background(), cUUID, tenantID, "inactive", actorUUID)
		require.Error(t, err)
	})

	t.Run("default client cannot be updated", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		c := clientWithIDP(tenantID)
		c.IsDefault = true
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) { return c, nil },
		}
		userRepo := &mockActorReader{
			findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return actorUser(tenantID), nil },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, userRepo, nil, nil)
		_, err := svc.SetStatusByUUID(context.Background(), cUUID, tenantID, "inactive", actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "default")
	})

	t.Run("system client cannot be updated", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		c := clientWithIDP(tenantID)
		c.IsSystem = true
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) { return c, nil },
		}
		userRepo := &mockActorReader{
			findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return actorUser(tenantID), nil },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, userRepo, nil, nil)
		_, err := svc.SetStatusByUUID(context.Background(), cUUID, tenantID, "inactive", actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "system")
	})

	t.Run("save error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDFn:     func(_ any, _ ...string) (*Client, error) { return clientWithIDP(tenantID), nil },
			createOrUpdateFn: func(_ *Client) (*Client, error) { return nil, errors.New("save err") },
		}
		userRepo := &mockActorReader{
			findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return actorUser(tenantID), nil },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, userRepo, nil, nil)
		_, err := svc.SetStatusByUUID(context.Background(), cUUID, tenantID, "inactive", actorUUID)
		require.Error(t, err)
	})

	t.Run("success", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) { return clientWithIDP(tenantID), nil },
		}
		userRepo := &mockActorReader{
			findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return actorUser(tenantID), nil },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, userRepo, nil, nil)
		res, err := svc.SetStatusByUUID(context.Background(), cUUID, tenantID, "inactive", actorUUID)
		require.NoError(t, err)
		assert.NotNil(t, res)
	})
}

// ===========================================================================
// DeleteByUUID
// ===========================================================================

func TestClientService_DeleteByUUID(t *testing.T) {
	cUUID := uuid.New()
	actorUUID := uuid.New()
	tenantID := int64(1)

	t.Run("client not found", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) { return nil, nil },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, actorReader(tenantID), nil, nil)
		_, err := svc.DeleteByUUID(context.Background(), cUUID, tenantID, actorUUID)
		require.Error(t, err)
	})

	t.Run("actor not found", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) { return clientWithIDP(tenantID), nil },
		}
		userRepo := &mockActorReader{
			findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return nil, nil },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, userRepo, nil, nil)
		_, err := svc.DeleteByUUID(context.Background(), cUUID, tenantID, actorUUID)
		require.Error(t, err)
	})

	t.Run("default client cannot be deleted", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		c := clientWithIDP(tenantID)
		c.IsDefault = true
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) { return c, nil },
		}
		userRepo := &mockActorReader{
			findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return actorUser(tenantID), nil },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, userRepo, nil, nil)
		_, err := svc.DeleteByUUID(context.Background(), cUUID, tenantID, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "default")
	})

	t.Run("delete error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDFn:   func(_ any, _ ...string) (*Client, error) { return clientWithIDP(tenantID), nil },
			deleteByUUIDFn: func(_ any) error { return errors.New("del err") },
		}
		userRepo := &mockActorReader{
			findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return actorUser(tenantID), nil },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, userRepo, nil, nil)
		_, err := svc.DeleteByUUID(context.Background(), cUUID, tenantID, actorUUID)
		require.Error(t, err)
	})

	t.Run("success", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		// The client's children are cleared first: clients is soft-deleted, so the
		// FK ON DELETE CASCADE never fires and these rows would otherwise outlive
		// the client and keep resolving. Soft delete where the model has a
		// DeletedAt (uris, identity-provider connections), hard delete where it
		// does not (permissions, apis, roles).
		// client_permissions has no client_id (DAT-003): it is reached through client_apis.
		mock.ExpectExec(`DELETE FROM "client_permissions" WHERE client_api_id IN \(SELECT "client_api_id" FROM "client_apis" WHERE client_id = \$1\)`).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec(`UPDATE "client_uris" SET "deleted_at"=`).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec(`UPDATE "client_identity_providers" SET "deleted_at"=`).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec(`DELETE FROM "client_apis" WHERE client_id = \$1`).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec(`DELETE FROM "client_roles" WHERE client_id = \$1`).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) { return clientWithIDP(tenantID), nil },
		}
		userRepo := &mockActorReader{
			findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return actorUser(tenantID), nil },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, userRepo, nil, nil)
		res, err := svc.DeleteByUUID(context.Background(), cUUID, tenantID, actorUUID)
		require.NoError(t, err)
		assert.NotNil(t, res)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// fakeFederationRemover records the client whose federations were removed.
type fakeFederationRemover struct {
	tenantID, clientID int64
	calls              int
	err                error
}

func (f *fakeFederationRemover) DeleteByClientID(_ context.Context, tenantID, clientID int64) error {
	f.calls++
	f.tenantID, f.clientID = tenantID, clientID
	return f.err
}

// IAM-043: clients are soft-deleted, so the federation table's ON DELETE CASCADE
// never fires. The delete removes the client's federations in its own transaction.
func TestClientService_DeleteByUUID_RemovesFederations(t *testing.T) {
	cUUID, actorUUID, tenantID := uuid.New(), uuid.New(), int64(1)
	build := func(t *testing.T, remover *fakeFederationRemover, expect func(sqlmock.Sqlmock)) ClientService {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		expect(mock)
		c := clientWithIDP(tenantID)
		c.ClientID = 77
		svc := newTestClientService(gormDB, &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) { return c, nil },
		}, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, &mockActorReader{findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return actorUser(tenantID), nil }}, nil, nil)
		svc.(*clientService).federations = remover
		return svc
	}

	t.Run("the client's federations are removed with it", func(t *testing.T) {
		remover := &fakeFederationRemover{}
		svc := build(t, remover, func(mock sqlmock.Sqlmock) {
			mock.ExpectExec(`DELETE FROM "client_permissions"`).WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectExec(`UPDATE "client_uris"`).WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectExec(`UPDATE "client_identity_providers"`).WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectExec(`DELETE FROM "client_apis"`).WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectExec(`DELETE FROM "client_roles"`).WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectCommit()
		})
		_, err := svc.DeleteByUUID(context.Background(), cUUID, tenantID, actorUUID)
		require.NoError(t, err)
		assert.Equal(t, 1, remover.calls)
		assert.Equal(t, tenantID, remover.tenantID)
		assert.Equal(t, int64(77), remover.clientID)
	})

	t.Run("a failed federation removal rolls the delete back", func(t *testing.T) {
		remover := &fakeFederationRemover{err: errors.New("db down")}
		svc := build(t, remover, func(mock sqlmock.Sqlmock) {
			mock.ExpectExec(`DELETE FROM "client_permissions"`).WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectExec(`UPDATE "client_uris"`).WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectExec(`UPDATE "client_identity_providers"`).WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectExec(`DELETE FROM "client_apis"`).WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectExec(`DELETE FROM "client_roles"`).WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectRollback()
		})
		_, err := svc.DeleteByUUID(context.Background(), cUUID, tenantID, actorUUID)
		require.Error(t, err)
	})
}

// ===========================================================================
// CreateURI / UpdateURI / DeleteURI
// ===========================================================================

// ===========================================================================
// GetClientAPIs / AddClientAPIs / RemoveClientAPI
// ===========================================================================

// A grant mutation must be attributable AND the actor must belong to the tenant:
// before this, the middleware-supplied tenant was the only trust boundary, and the
// gRPC surface could pass no actor at all.
func TestClientService_GrantMutations_RequireActorTenantAccess(t *testing.T) {
	cUUID := uuid.New()
	apiUUID := uuid.New()
	permUUID := uuid.New()
	actorUUID := uuid.New()
	tenantID := int64(1)

	buildSvc := func(t *testing.T, userRepo ActorReader) ClientService {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		return newTestClientService(gormDB, &mockClientRepo{}, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, userRepo, nil, nil)
	}

	// An unresolvable actor is what an empty actor UUID looks like by the time it
	// reaches the service.
	unknownActor := &mockActorReader{
		findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return nil, nil },
	}
	// An actor whose only identity is in another, non-system tenant.
	foreignActor := &mockActorReader{
		findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
			return &shared.ActorRef{UserID: 7, TenantIDs: []int64{99}}, nil
		},
	}

	for name, userRepo := range map[string]ActorReader{
		"unknown actor": unknownActor,
		"foreign actor": foreignActor,
	} {
		t.Run(name+" cannot add APIs", func(t *testing.T) {
			err := buildSvc(t, userRepo).AddClientAPIs(context.Background(), tenantID, cUUID, []uuid.UUID{apiUUID}, shared.UserActor(actorUUID))
			require.Error(t, err)
		})
		t.Run(name+" cannot remove an API", func(t *testing.T) {
			err := buildSvc(t, userRepo).RemoveClientAPI(context.Background(), tenantID, cUUID, apiUUID, actorUUID)
			require.Error(t, err)
		})
		t.Run(name+" cannot add API permissions", func(t *testing.T) {
			err := buildSvc(t, userRepo).AddClientAPIPermissions(context.Background(), tenantID, cUUID, apiUUID, []uuid.UUID{permUUID}, shared.UserActor(actorUUID))
			require.Error(t, err)
		})
		t.Run(name+" cannot remove an API permission", func(t *testing.T) {
			err := buildSvc(t, userRepo).RemoveClientAPIPermission(context.Background(), tenantID, cUUID, apiUUID, permUUID, actorUUID)
			require.Error(t, err)
		})
	}
}

// ===========================================================================
// GetClientAPIPermissions / AddClientAPIPermissions / RemoveClientAPIPermission
// ===========================================================================

// ===========================================================================
// ToClientServiceDataResult – nil
// ===========================================================================

func TestToClientServiceDataResult_Nil(t *testing.T) {
	assert.Nil(t, ToClientServiceDataResult(nil))
}

// ===========================================================================
// Additional edge case tests for 100% coverage
// ===========================================================================

func TestClientService_Update_ValidateTenantAccess(t *testing.T) {
	cUUID := uuid.New()
	actorUUID := uuid.New()
	tenantID := int64(1)

	t.Run("tenant access denied", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		c := clientWithIDP(tenantID)
		c.IdentityProvider.Tenant = &Tenant{TenantID: tenantID, IsSystem: false}
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) { return c, nil },
		}
		userRepo := &mockActorReader{
			findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
				return &shared.ActorRef{UserID: 1, TenantIDs: []int64{999}}, nil
			},
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, userRepo, nil, nil)
		_, err := svc.Update(context.Background(), cUUID, tenantID, "n", "d", "pub", "ex.com", nil, "active", nil, testBoolPtr(true), nil, nil, nil, nil, nil, shared.UserActor(actorUUID), nil, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "access denied")
	})

	t.Run("name changed and findByName returns error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		c := clientWithIDP(tenantID)
		c.Name = "old-name"
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) { return c, nil },
			findByNameAndIdentityProviderFn: func(_ string, _ int64, _ int64) (*Client, error) {
				return nil, errors.New("db err")
			},
		}
		userRepo := &mockActorReader{
			findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return actorUser(tenantID), nil },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, userRepo, nil, nil)
		_, err := svc.Update(context.Background(), cUUID, tenantID, "new-name", "d", "pub", "ex.com", nil, "active", nil, testBoolPtr(true), nil, nil, nil, nil, nil, shared.UserActor(actorUUID), nil, nil)
		require.Error(t, err)
	})
}

func TestClientService_SetStatusByUUID_ValidateTenantAccess(t *testing.T) {
	cUUID := uuid.New()
	actorUUID := uuid.New()
	tenantID := int64(1)

	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectRollback()
	c := clientWithIDP(tenantID)
	c.IdentityProvider.Tenant = &Tenant{TenantID: tenantID, IsSystem: false}
	clientRepo := &mockClientRepo{
		findByUUIDFn: func(_ any, _ ...string) (*Client, error) { return c, nil },
	}
	userRepo := &mockActorReader{
		findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
			return &shared.ActorRef{UserID: 1, TenantIDs: []int64{999}}, nil
		},
	}
	svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
		&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
		&mockAPIReader{}, userRepo, nil, nil)
	_, err := svc.SetStatusByUUID(context.Background(), cUUID, tenantID, "inactive", actorUUID)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "access denied")
}

func TestClientService_DeleteByUUID_ValidateTenantAccess(t *testing.T) {
	cUUID := uuid.New()
	actorUUID := uuid.New()
	tenantID := int64(1)

	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectRollback()
	c := clientWithIDP(tenantID)
	c.IdentityProvider.Tenant = &Tenant{TenantID: tenantID, IsSystem: false}
	clientRepo := &mockClientRepo{
		findByUUIDFn: func(_ any, _ ...string) (*Client, error) { return c, nil },
	}
	userRepo := &mockActorReader{
		findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
			return &shared.ActorRef{UserID: 1, TenantIDs: []int64{999}}, nil
		},
	}
	svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
		&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
		&mockAPIReader{}, userRepo, nil, nil)
	_, err := svc.DeleteByUUID(context.Background(), cUUID, tenantID, actorUUID)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "access denied")
}

// ===========================================================================
// RotateSecret
// ===========================================================================

// ---------------------------------------------------------------------------
// Identity provider connections
// ---------------------------------------------------------------------------

func testBoolPtr(b bool) *bool { return &b }

// boolPtrTest builds the *bool the client models now use, where nil means
// "fall back to the DB default".
func boolPtrTest(v bool) *bool { return &v }

// intPtrTest builds the *int the connection DTO now uses, where nil means
// "leave the stored value alone".
func intPtrTest(v int) *int { return &v }

// A client role grants the client permissions, so these two mutations are the most
// sensitive in the domain — and they had no service-level coverage at all.
func TestClientService_ClientRoleGrants(t *testing.T) {
	cUUID := uuid.New()
	roleUUID := uuid.New()
	actorUUID := uuid.New()
	tenantID := int64(1)

	buildRoleGrantSvc := func(
		clientRepo *mockClientRepo,
		roleRepo *mockRoleReader,
		clientRoleRepo *mockClientRoleRepo,
		userRepo ActorReader,
		authority *mockGrantAuthorityRepo,
	) ClientService {
		gormDB, _ := newMockGormDB(t)
		return withGrantAuthority(newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, clientRoleRepo, roleRepo,
			&mockAPIReader{}, userRepo, nil, nil), authority)
	}
	// The default authority stub reports an empty role, so these cases exercise
	// the tenant/actor checks without also tripping the escalation guard; the
	// escalation cases below supply their own.
	buildSvc := func(clientRepo *mockClientRepo, roleRepo *mockRoleReader, clientRoleRepo *mockClientRoleRepo) ClientService {
		return buildRoleGrantSvc(clientRepo, roleRepo, clientRoleRepo, actorReader(tenantID), &mockGrantAuthorityRepo{})
	}
	inTenantClient := &mockClientRepo{
		findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Client, error) {
			return &Client{ClientID: 10, TenantID: tenantID}, nil
		},
	}
	inTenantRole := &mockRoleReader{
		findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
			return &Role{RoleID: 20, TenantID: tenantID}, nil
		},
	}

	t.Run("assign stamps the actor as created_by", func(t *testing.T) {
		var gotCreatedBy *int64
		var gotClientID, gotRoleID int64
		clientRoleRepo := &mockClientRoleRepo{
			assignRoleFn: func(clientID, roleID int64, createdBy *int64) (*ClientRole, error) {
				gotClientID, gotRoleID, gotCreatedBy = clientID, roleID, createdBy
				return &ClientRole{ClientRoleUUID: uuid.New()}, nil
			},
		}
		svc := buildSvc(inTenantClient, inTenantRole, clientRoleRepo)

		result, err := svc.AssignClientRole(context.Background(), cUUID, roleUUID, tenantID, actorUUID)
		require.NoError(t, err)
		require.NotNil(t, result)
		assert.Equal(t, int64(10), gotClientID)
		assert.Equal(t, int64(20), gotRoleID)
		// The handler used to pass nil here, so every grant was recorded authorless.
		require.NotNil(t, gotCreatedBy)
		assert.Equal(t, int64(1), *gotCreatedBy)
	})

	t.Run("remove resolves the client and role", func(t *testing.T) {
		removed := false
		clientRoleRepo := &mockClientRoleRepo{
			removeRoleFn: func(clientID, roleID int64) error {
				removed = clientID == 10 && roleID == 20
				return nil
			},
		}
		svc := buildSvc(inTenantClient, inTenantRole, clientRoleRepo)

		require.NoError(t, svc.RemoveClientRole(context.Background(), cUUID, roleUUID, tenantID, actorUUID))
		assert.True(t, removed)
	})

	// A distinct "belongs to another tenant" answer confirms the UUID exists, which
	// makes these endpoints an existence oracle across tenants.
	t.Run("a cross-tenant client is not found, not forbidden", func(t *testing.T) {
		crossTenant := &mockClientRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Client, error) { return nil, nil },
		}
		svc := buildSvc(crossTenant, inTenantRole, &mockClientRoleRepo{})

		_, err := svc.AssignClientRole(context.Background(), cUUID, roleUUID, tenantID, actorUUID)
		require.Error(t, err)
		var notFound *apperror.NotFoundError
		assert.ErrorAs(t, err, &notFound)
		assert.Contains(t, err.Error(), "not found")

		err = svc.RemoveClientRole(context.Background(), cUUID, roleUUID, tenantID, actorUUID)
		require.Error(t, err)
		assert.ErrorAs(t, err, &notFound)
	})

	t.Run("a cross-tenant role is not found, and is never granted", func(t *testing.T) {
		foreignRole := &mockRoleReader{
			findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
				return &Role{RoleID: 20, TenantID: 99}, nil
			},
		}
		assigned, removedCalled := false, false
		clientRoleRepo := &mockClientRoleRepo{
			assignRoleFn: func(int64, int64, *int64) (*ClientRole, error) {
				assigned = true
				return &ClientRole{}, nil
			},
			removeRoleFn: func(int64, int64) error { removedCalled = true; return nil },
		}
		svc := buildSvc(inTenantClient, foreignRole, clientRoleRepo)

		_, err := svc.AssignClientRole(context.Background(), cUUID, roleUUID, tenantID, actorUUID)
		require.Error(t, err)
		var notFound *apperror.NotFoundError
		assert.ErrorAs(t, err, &notFound)
		assert.False(t, assigned, "a role from another tenant must never be granted")

		// RemoveClientRole had no tenant check at all before this.
		err = svc.RemoveClientRole(context.Background(), cUUID, roleUUID, tenantID, actorUUID)
		require.Error(t, err)
		assert.False(t, removedCalled)
	})

	// TST-013: listing a foreign client's roles answered 403 "client does not
	// belong to your tenant", confirming the id exists elsewhere.
	t.Run("listing a cross-tenant client's roles answers like a missing client", func(t *testing.T) {
		list := func(c *Client) error {
			repo := &mockClientRepo{findByUUIDFn: func(any, ...string) (*Client, error) { return c, nil }}
			_, err := buildSvc(repo, inTenantRole, &mockClientRoleRepo{}).ListClientRoles(context.Background(), cUUID, tenantID)
			return err
		}
		foreign, missing := list(&Client{ClientID: 10, TenantID: 99}), list(nil)
		require.Error(t, foreign)
		assert.Equal(t, missing, foreign)
	})

	t.Run("an actor outside the tenant cannot grant a role", func(t *testing.T) {
		gormDB, _ := newMockGormDB(t)
		foreignActor := &mockActorReader{
			findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
				return &shared.ActorRef{UserID: 7, TenantIDs: []int64{99}}, nil
			},
		}
		svc := newTestClientService(gormDB, inTenantClient, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, inTenantRole,
			&mockAPIReader{}, foreignActor, nil, nil)

		_, err := svc.AssignClientRole(context.Background(), cUUID, roleUUID, tenantID, actorUUID)
		require.Error(t, err)
		err = svc.RemoveClientRole(context.Background(), cUUID, roleUUID, tenantID, actorUUID)
		require.Error(t, err)
	})

	// A client's roles resolve into the `permissions` claim of every
	// client_credentials token it mints, so granting a role to a client is a
	// privilege grant to whoever holds that client's credentials. Without
	// containment, client:role:create alone was enough to mint a token carrying
	// tenant:delete.
	t.Run("an actor cannot grant a role carrying a permission they do not hold", func(t *testing.T) {
		assigned := false
		clientRoleRepo := &mockClientRoleRepo{
			assignRoleFn: func(int64, int64, *int64) (*ClientRole, error) {
				assigned = true
				return &ClientRole{}, nil
			},
		}
		svc := buildRoleGrantSvc(inTenantClient, inTenantRole, clientRoleRepo, actorReader(tenantID),
			&mockGrantAuthorityRepo{
				rolePermissionNamesFn: func(int64) ([]string, error) {
					return []string{"client:read", "tenant:delete"}, nil
				},
				actorPermissionNamesFn: func(int64, int64) ([]string, error) {
					return []string{"client:read", "client:role:create"}, nil
				},
			})

		_, err := svc.AssignClientRole(context.Background(), cUUID, roleUUID, tenantID, actorUUID)
		require.Error(t, err)
		var forbidden *apperror.ForbiddenError
		assert.ErrorAs(t, err, &forbidden)
		assert.Contains(t, err.Error(), "tenant:delete")
		assert.False(t, assigned, "the role must never be attached")
	})

	t.Run("an actor may grant a role whose permissions they already hold", func(t *testing.T) {
		assigned := false
		clientRoleRepo := &mockClientRoleRepo{
			assignRoleFn: func(int64, int64, *int64) (*ClientRole, error) {
				assigned = true
				return &ClientRole{}, nil
			},
		}
		svc := buildRoleGrantSvc(inTenantClient, inTenantRole, clientRoleRepo, actorReader(tenantID),
			&mockGrantAuthorityRepo{
				rolePermissionNamesFn: func(int64) ([]string, error) {
					return []string{"client:read", "tenant:delete"}, nil
				},
				actorPermissionNamesFn: func(int64, int64) ([]string, error) {
					return []string{"client:read", "tenant:delete"}, nil
				},
			})

		_, err := svc.AssignClientRole(context.Background(), cUUID, roleUUID, tenantID, actorUUID)
		require.NoError(t, err)
		assert.True(t, assigned)
	})

	// public:* and account:*:self confer nothing beyond the holder's own account,
	// so gating them would block ordinary setup for no security gain.
	t.Run("non-elevated permissions need no authority lookup", func(t *testing.T) {
		lookedUp := false
		clientRoleRepo := &mockClientRoleRepo{
			assignRoleFn: func(int64, int64, *int64) (*ClientRole, error) { return &ClientRole{}, nil },
		}
		svc := buildRoleGrantSvc(inTenantClient, inTenantRole, clientRoleRepo, actorReader(tenantID),
			&mockGrantAuthorityRepo{
				rolePermissionNamesFn: func(int64) ([]string, error) {
					return []string{"public:login", "account:profile:read:self"}, nil
				},
				actorPermissionNamesFn: func(int64, int64) ([]string, error) {
					lookedUp = true
					return nil, nil
				},
			})

		_, err := svc.AssignClientRole(context.Background(), cUUID, roleUUID, tenantID, actorUUID)
		require.NoError(t, err)
		assert.False(t, lookedUp)
	})

	// Fail CLOSED on both halves of the lookup: an unreadable role must not be
	// treated as an empty one, and an unreadable actor must not be treated as
	// holding everything.
	t.Run("an unreadable authority lookup denies the grant", func(t *testing.T) {
		for name, authority := range map[string]*mockGrantAuthorityRepo{
			"role permissions unreadable": &mockGrantAuthorityRepo{
				rolePermissionNamesFn: func(int64) ([]string, error) { return nil, errors.New("db err") },
			},
			"actor permissions unreadable": &mockGrantAuthorityRepo{
				rolePermissionNamesFn:  func(int64) ([]string, error) { return []string{"tenant:delete"}, nil },
				actorPermissionNamesFn: func(int64, int64) ([]string, error) { return nil, errors.New("db err") },
			},
		} {
			t.Run(name, func(t *testing.T) {
				assigned := false
				clientRoleRepo := &mockClientRoleRepo{
					assignRoleFn: func(int64, int64, *int64) (*ClientRole, error) {
						assigned = true
						return &ClientRole{}, nil
					},
				}
				svc := buildRoleGrantSvc(inTenantClient, inTenantRole, clientRoleRepo, actorReader(tenantID), authority)

				_, err := svc.AssignClientRole(context.Background(), cUUID, roleUUID, tenantID, actorUUID)
				require.Error(t, err)
				assert.False(t, assigned)
			})
		}
	})
}

func TestClientService_CountByStatus_AsksTheRepository(t *testing.T) {
	repo := &mockClientRepo{countByStatusFn: func(tenantID int64, status string) (int64, error) {
		assert.Equal(t, int64(9), tenantID)
		assert.Equal(t, "active", status)
		return 4, nil
	}}
	n, err := (&clientService{clientRepo: repo}).CountByStatus(context.Background(), 9, "active")
	require.NoError(t, err)
	assert.Equal(t, int64(4), n)
}
