package client

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClientService_GetClientAPIs(t *testing.T) {
	cUUID := uuid.New()

	t.Run("repo error", func(t *testing.T) {
		caRepo := &mockClientAPIRepo{
			findByClientUUIDFn: func(_ uuid.UUID) ([]ClientAPI, error) { return nil, errors.New("err") },
		}
		clientRepo := &mockClientRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, tenantID int64) (*Client, error) {
				return &Client{ClientID: 1, ClientUUID: cUUID, TenantID: tenantID}, nil
			},
		}
		svc := buildFullClientService(t, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, caRepo, &mockAPIReader{}, &mockActorReader{}, nil)
		_, err := svc.GetClientAPIs(context.Background(), 1, cUUID)
		require.Error(t, err)
	})

	t.Run("success with permissions", func(t *testing.T) {
		perm := &Permission{PermissionUUID: uuid.New(), Name: "read"}
		cas := []ClientAPI{{
			ClientAPIUUID: uuid.New(),
			API:           API{APIUUID: uuid.New(), Name: "api1", Identifier: "https://api.example/orders"},
			Permissions:   []ClientPermission{{Permission: perm}},
		}}
		caRepo := &mockClientAPIRepo{
			findByClientUUIDFn: func(_ uuid.UUID) ([]ClientAPI, error) { return cas, nil },
		}
		clientRepo := &mockClientRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, tenantID int64) (*Client, error) {
				return &Client{ClientID: 1, ClientUUID: cUUID, TenantID: tenantID}, nil
			},
		}
		svc := buildFullClientService(t, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, caRepo, &mockAPIReader{}, &mockActorReader{}, nil)
		results, err := svc.GetClientAPIs(context.Background(), 1, cUUID)
		require.NoError(t, err)
		assert.Len(t, results, 1)
		assert.Len(t, results[0].Permissions, 1)
		assert.Equal(t, "https://api.example/orders", results[0].Api.Identifier) // IAM-042
	})

	t.Run("permission with nil Permission pointer", func(t *testing.T) {
		cas := []ClientAPI{{
			ClientAPIUUID: uuid.New(),
			API:           API{APIUUID: uuid.New(), Name: "api1"},
			Permissions:   []ClientPermission{{Permission: nil}},
		}}
		caRepo := &mockClientAPIRepo{
			findByClientUUIDFn: func(_ uuid.UUID) ([]ClientAPI, error) { return cas, nil },
		}
		clientRepo := &mockClientRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, tenantID int64) (*Client, error) {
				return &Client{ClientID: 1, ClientUUID: cUUID, TenantID: tenantID}, nil
			},
		}
		svc := buildFullClientService(t, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, caRepo, &mockAPIReader{}, &mockActorReader{}, nil)
		results, err := svc.GetClientAPIs(context.Background(), 1, cUUID)
		require.NoError(t, err)
		assert.Len(t, results, 1)
	})
}

func TestClientService_AddClientAPIs(t *testing.T) {
	actorUUID := uuid.New()
	cUUID := uuid.New()
	apiUUID := uuid.New()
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
		err := svc.AddClientAPIs(context.Background(), tenantID, cUUID, []uuid.UUID{apiUUID}, shared.UserActor(actorUUID))
		require.Error(t, err)
	})

	t.Run("cross-tenant client is not returned", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Client, error) {
				return nil, nil
			},
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, actorReader(tenantID), nil, nil)
		err := svc.AddClientAPIs(context.Background(), tenantID, cUUID, []uuid.UUID{apiUUID}, shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "auth client not found")
	})

	t.Run("API not found", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) {
				return &Client{ClientID: 1, IdentityProvider: &IdentityProvider{TenantID: tenantID}}, nil
			},
		}
		apiRepo := &mockAPIReader{
			findByUUIDFn: func(_ any, _ ...string) (*API, error) { return nil, nil },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			apiRepo, actorReader(tenantID), nil, nil)
		err := svc.AddClientAPIs(context.Background(), tenantID, cUUID, []uuid.UUID{apiUUID}, shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "API not found")
	})

	t.Run("API already assigned", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) {
				return &Client{ClientID: 1, IdentityProvider: &IdentityProvider{TenantID: tenantID}}, nil
			},
		}
		apiRepo := &mockAPIReader{
			findByUUIDFn: func(_ any, _ ...string) (*API, error) { return &API{APIID: 1, TenantID: 1}, nil },
		}
		caRepo := &mockClientAPIRepo{
			findByClientAndAPIFn: func(_, _ int64) (*ClientAPI, error) { return &ClientAPI{}, nil },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, caRepo, &mockClientRoleRepo{}, &mockRoleReader{},
			apiRepo, actorReader(tenantID), nil, nil)
		err := svc.AddClientAPIs(context.Background(), tenantID, cUUID, []uuid.UUID{apiUUID}, shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "already assigned")
	})

	t.Run("success", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) {
				return &Client{ClientID: 1, IdentityProvider: &IdentityProvider{TenantID: tenantID}}, nil
			},
		}
		apiRepo := &mockAPIReader{
			findByUUIDFn: func(_ any, _ ...string) (*API, error) { return &API{APIID: 1, TenantID: 1}, nil },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			apiRepo, actorReader(tenantID), nil, nil)
		err := svc.AddClientAPIs(context.Background(), tenantID, cUUID, []uuid.UUID{apiUUID}, shared.UserActor(actorUUID))
		require.NoError(t, err)
	})
}

func TestClientService_RemoveClientAPI(t *testing.T) {
	actorUUID := uuid.New()
	cUUID := uuid.New()
	apiUUID := uuid.New()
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
		err := svc.RemoveClientAPI(context.Background(), tenantID, cUUID, apiUUID, actorUUID)
		require.Error(t, err)
	})

	t.Run("unauthorized tenant", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) {
				return &Client{ClientID: 1, IdentityProvider: &IdentityProvider{TenantID: 999}}, nil
			},
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, actorReader(tenantID), nil, nil)
		err := svc.RemoveClientAPI(context.Background(), tenantID, cUUID, apiUUID, actorUUID)
		require.Error(t, err)
	})

	t.Run("remove error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) {
				return &Client{ClientID: 1, IdentityProvider: &IdentityProvider{TenantID: tenantID}}, nil
			},
		}
		caRepo := &mockClientAPIRepo{
			removeByClientUUIDAndAPIUUIDFn: func(_, _ uuid.UUID) error { return errors.New("del err") },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, caRepo, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, actorReader(tenantID), nil, nil)
		err := svc.RemoveClientAPI(context.Background(), tenantID, cUUID, apiUUID, actorUUID)
		require.Error(t, err)
	})

	t.Run("success", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) {
				return &Client{ClientID: 1, IdentityProvider: &IdentityProvider{TenantID: tenantID}}, nil
			},
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, actorReader(tenantID), nil, nil)
		err := svc.RemoveClientAPI(context.Background(), tenantID, cUUID, apiUUID, actorUUID)
		require.NoError(t, err)
	})
}

func TestClientService_GetClientAPIPermissions(t *testing.T) {
	cUUID := uuid.New()
	apiUUID := uuid.New()
	tenantID := int64(1)

	t.Run("client API relationship not found", func(t *testing.T) {
		svc := buildFullClientService(t, &mockClientRepo{}, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockAPIReader{}, &mockActorReader{}, nil)
		_, err := svc.GetClientAPIPermissions(context.Background(), tenantID, cUUID, apiUUID)
		require.Error(t, err)
	})

	t.Run("client not found", func(t *testing.T) {
		caRepo := &mockClientAPIRepo{
			findByClientUUIDAndAPIUUIDFn: func(_, _ uuid.UUID) (*ClientAPI, error) {
				return &ClientAPI{ClientAPIID: 1}, nil
			},
		}
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) { return nil, nil },
		}
		svc := buildFullClientService(t, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, caRepo, &mockAPIReader{}, &mockActorReader{}, nil)
		_, err := svc.GetClientAPIPermissions(context.Background(), tenantID, cUUID, apiUUID)
		require.Error(t, err)
	})

	t.Run("cross-tenant client is not returned", func(t *testing.T) {
		caRepo := &mockClientAPIRepo{
			findByClientUUIDAndAPIUUIDFn: func(_, _ uuid.UUID) (*ClientAPI, error) {
				return &ClientAPI{ClientAPIID: 1}, nil
			},
		}
		clientRepo := &mockClientRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Client, error) {
				return nil, nil
			},
		}
		svc := buildFullClientService(t, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, caRepo, &mockAPIReader{}, &mockActorReader{}, nil)
		_, err := svc.GetClientAPIPermissions(context.Background(), tenantID, cUUID, apiUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "auth client not found")

		// MTN-020: a client/API pair that does not exist anywhere answers the
		// same. The unscoped pair lookup ran first and said "relationship not
		// found" for it, so the two messages told another tenant's pair apart.
		missing := buildFullClientService(t, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockAPIReader{}, &mockActorReader{}, nil)
		_, missingErr := missing.GetClientAPIPermissions(context.Background(), tenantID, uuid.New(), uuid.New())
		require.Error(t, missingErr)
		assert.Equal(t, missingErr.Error(), err.Error())
	})

	t.Run("success", func(t *testing.T) {
		caRepo := &mockClientAPIRepo{
			findByClientUUIDAndAPIUUIDFn: func(_, _ uuid.UUID) (*ClientAPI, error) {
				return &ClientAPI{ClientAPIID: 1}, nil
			},
		}
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) {
				return &Client{ClientID: 1, IdentityProvider: &IdentityProvider{TenantID: tenantID}}, nil
			},
		}
		cpRepo := &mockClientPermissionRepo{
			findByClientAPIIDFn: func(_ int64) ([]ClientPermission, error) {
				return []ClientPermission{{Permission: &Permission{PermissionUUID: uuid.New(), Name: "read"}}}, nil
			},
		}
		svc := buildFullClientService(t, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, cpRepo, caRepo, &mockAPIReader{}, &mockActorReader{}, nil)
		results, err := svc.GetClientAPIPermissions(context.Background(), tenantID, cUUID, apiUUID)
		require.NoError(t, err)
		assert.Len(t, results, 1)
	})
}

func TestClientService_AddClientAPIPermissions(t *testing.T) {
	actorUUID := uuid.New()
	cUUID := uuid.New()
	apiUUID := uuid.New()
	permUUID := uuid.New()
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
		err := svc.AddClientAPIPermissions(context.Background(), tenantID, cUUID, apiUUID, []uuid.UUID{permUUID}, shared.UserActor(actorUUID))
		require.Error(t, err)
	})

	t.Run("unauthorized tenant", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) {
				return &Client{ClientID: 1, IdentityProvider: &IdentityProvider{TenantID: 999}}, nil
			},
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, actorReader(tenantID), nil, nil)
		err := svc.AddClientAPIPermissions(context.Background(), tenantID, cUUID, apiUUID, []uuid.UUID{permUUID}, shared.UserActor(actorUUID))
		require.Error(t, err)
	})

	t.Run("client API not found", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) {
				return &Client{ClientID: 1, IdentityProvider: &IdentityProvider{TenantID: tenantID}}, nil
			},
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, actorReader(tenantID), nil, nil)
		err := svc.AddClientAPIPermissions(context.Background(), tenantID, cUUID, apiUUID, []uuid.UUID{permUUID}, shared.UserActor(actorUUID))
		require.Error(t, err)
	})

	t.Run("permission not found", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) {
				return &Client{ClientID: 1, IdentityProvider: &IdentityProvider{TenantID: tenantID}}, nil
			},
		}
		caRepo := &mockClientAPIRepo{
			findByClientUUIDAndAPIUUIDFn: func(_, _ uuid.UUID) (*ClientAPI, error) {
				return &ClientAPI{ClientAPIID: 1}, nil
			},
		}
		permRepo := &mockPermissionReader{
			findByUUIDFn: func(_ any, _ ...string) (*Permission, error) { return nil, nil },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			permRepo, &mockClientPermissionRepo{}, caRepo, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, actorReader(tenantID), nil, nil)
		err := svc.AddClientAPIPermissions(context.Background(), tenantID, cUUID, apiUUID, []uuid.UUID{permUUID}, shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "permission not found")
	})

	t.Run("permission already assigned", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) {
				return &Client{ClientID: 1, IdentityProvider: &IdentityProvider{TenantID: tenantID}}, nil
			},
		}
		caRepo := &mockClientAPIRepo{
			findByClientUUIDAndAPIUUIDFn: func(_, _ uuid.UUID) (*ClientAPI, error) {
				return &ClientAPI{ClientAPIID: 1}, nil
			},
		}
		permRepo := &mockPermissionReader{
			findByUUIDFn: func(_ any, _ ...string) (*Permission, error) {
				return &Permission{PermissionID: 1, TenantID: 1}, nil
			},
		}
		cpRepo := &mockClientPermissionRepo{
			findByClientAPIAndPermissionFn: func(_, _ int64) (*ClientPermission, error) {
				return &ClientPermission{}, nil
			},
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			permRepo, cpRepo, caRepo, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, actorReader(tenantID), nil, nil)
		err := svc.AddClientAPIPermissions(context.Background(), tenantID, cUUID, apiUUID, []uuid.UUID{permUUID}, shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "already assigned")
	})

	t.Run("success", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) {
				return &Client{ClientID: 1, IdentityProvider: &IdentityProvider{TenantID: tenantID}}, nil
			},
		}
		caRepo := &mockClientAPIRepo{
			findByClientUUIDAndAPIUUIDFn: func(_, _ uuid.UUID) (*ClientAPI, error) {
				return &ClientAPI{ClientAPIID: 1}, nil
			},
		}
		permRepo := &mockPermissionReader{
			findByUUIDFn: func(_ any, _ ...string) (*Permission, error) {
				return &Permission{PermissionID: 1, TenantID: 1}, nil
			},
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			permRepo, &mockClientPermissionRepo{}, caRepo, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, actorReader(tenantID), nil, nil)
		err := svc.AddClientAPIPermissions(context.Background(), tenantID, cUUID, apiUUID, []uuid.UUID{permUUID}, shared.UserActor(actorUUID))
		require.NoError(t, err)
	})
}

func TestClientService_RemoveClientAPIPermission(t *testing.T) {
	actorUUID := uuid.New()
	cUUID := uuid.New()
	apiUUID := uuid.New()
	permUUID := uuid.New()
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
		err := svc.RemoveClientAPIPermission(context.Background(), tenantID, cUUID, apiUUID, permUUID, actorUUID)
		require.Error(t, err)
	})

	t.Run("unauthorized tenant", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) {
				return &Client{ClientID: 1, IdentityProvider: &IdentityProvider{TenantID: 999}}, nil
			},
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, actorReader(tenantID), nil, nil)
		err := svc.RemoveClientAPIPermission(context.Background(), tenantID, cUUID, apiUUID, permUUID, actorUUID)
		require.Error(t, err)
	})

	t.Run("client API not found", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) {
				return &Client{ClientID: 1, IdentityProvider: &IdentityProvider{TenantID: tenantID}}, nil
			},
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, actorReader(tenantID), nil, nil)
		err := svc.RemoveClientAPIPermission(context.Background(), tenantID, cUUID, apiUUID, permUUID, actorUUID)
		require.Error(t, err)
	})

	t.Run("permission not found", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) {
				return &Client{ClientID: 1, IdentityProvider: &IdentityProvider{TenantID: tenantID}}, nil
			},
		}
		caRepo := &mockClientAPIRepo{
			findByClientUUIDAndAPIUUIDFn: func(_, _ uuid.UUID) (*ClientAPI, error) {
				return &ClientAPI{ClientAPIID: 1}, nil
			},
		}
		permRepo := &mockPermissionReader{
			findByUUIDFn: func(_ any, _ ...string) (*Permission, error) { return nil, nil },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			permRepo, &mockClientPermissionRepo{}, caRepo, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, actorReader(tenantID), nil, nil)
		err := svc.RemoveClientAPIPermission(context.Background(), tenantID, cUUID, apiUUID, permUUID, actorUUID)
		require.Error(t, err)
	})

	t.Run("success", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) {
				return &Client{ClientID: 1, IdentityProvider: &IdentityProvider{TenantID: tenantID}}, nil
			},
		}
		caRepo := &mockClientAPIRepo{
			findByClientUUIDAndAPIUUIDFn: func(_, _ uuid.UUID) (*ClientAPI, error) {
				return &ClientAPI{ClientAPIID: 1}, nil
			},
		}
		permRepo := &mockPermissionReader{
			findByUUIDFn: func(_ any, _ ...string) (*Permission, error) {
				return &Permission{PermissionID: 1, TenantID: 1}, nil
			},
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			permRepo, &mockClientPermissionRepo{}, caRepo, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, actorReader(tenantID), nil, nil)
		err := svc.RemoveClientAPIPermission(context.Background(), tenantID, cUUID, apiUUID, permUUID, actorUUID)
		require.NoError(t, err)
	})
}

func TestClientService_AddClientAPIs_EdgeCases(t *testing.T) {
	actorUUID := uuid.New()
	cUUID := uuid.New()
	apiUUID := uuid.New()
	tenantID := int64(1)

	t.Run("FindByClientAndAPI error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) {
				return &Client{ClientID: 1, IdentityProvider: &IdentityProvider{TenantID: tenantID}}, nil
			},
		}
		apiRepo := &mockAPIReader{
			findByUUIDFn: func(_ any, _ ...string) (*API, error) { return &API{APIID: 1, TenantID: 1}, nil },
		}
		caRepo := &mockClientAPIRepo{
			findByClientAndAPIFn: func(_, _ int64) (*ClientAPI, error) { return nil, errors.New("db err") },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, caRepo, &mockClientRoleRepo{}, &mockRoleReader{},
			apiRepo, actorReader(tenantID), nil, nil)
		err := svc.AddClientAPIs(context.Background(), tenantID, cUUID, []uuid.UUID{apiUUID}, shared.UserActor(actorUUID))
		require.Error(t, err)
	})

	t.Run("findByUUID API error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) {
				return &Client{ClientID: 1, IdentityProvider: &IdentityProvider{TenantID: tenantID}}, nil
			},
		}
		apiRepo := &mockAPIReader{
			findByUUIDFn: func(_ any, _ ...string) (*API, error) { return nil, errors.New("api err") },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			apiRepo, actorReader(tenantID), nil, nil)
		err := svc.AddClientAPIs(context.Background(), tenantID, cUUID, []uuid.UUID{apiUUID}, shared.UserActor(actorUUID))
		require.Error(t, err)
	})

	t.Run("findByUUID client error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) { return nil, errors.New("db err") },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, actorReader(tenantID), nil, nil)
		err := svc.AddClientAPIs(context.Background(), tenantID, cUUID, []uuid.UUID{apiUUID}, shared.UserActor(actorUUID))
		require.Error(t, err)
	})

	t.Run("Create unique constraint error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) {
				return &Client{ClientID: 1, IdentityProvider: &IdentityProvider{TenantID: tenantID}}, nil
			},
		}
		apiRepo := &mockAPIReader{
			findByUUIDFn: func(_ any, _ ...string) (*API, error) { return &API{APIID: 1, TenantID: 1}, nil },
		}
		caRepo := &mockClientAPIRepo{
			createFn: func(_ *ClientAPI) (*ClientAPI, error) {
				return nil, errors.New("uq_client_apis_client_api violation")
			},
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, caRepo, &mockClientRoleRepo{}, &mockRoleReader{},
			apiRepo, actorReader(tenantID), nil, nil)
		err := svc.AddClientAPIs(context.Background(), tenantID, cUUID, []uuid.UUID{apiUUID}, shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "already assigned")
	})

	t.Run("Create generic error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) {
				return &Client{ClientID: 1, IdentityProvider: &IdentityProvider{TenantID: tenantID}}, nil
			},
		}
		apiRepo := &mockAPIReader{
			findByUUIDFn: func(_ any, _ ...string) (*API, error) { return &API{APIID: 1, TenantID: 1}, nil },
		}
		caRepo := &mockClientAPIRepo{
			createFn: func(_ *ClientAPI) (*ClientAPI, error) {
				return nil, errors.New("generic db error")
			},
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, caRepo, &mockClientRoleRepo{}, &mockRoleReader{},
			apiRepo, actorReader(tenantID), nil, nil)
		err := svc.AddClientAPIs(context.Background(), tenantID, cUUID, []uuid.UUID{apiUUID}, shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "generic db error")
	})
}

func TestClientService_RemoveClientAPI_EdgeCases(t *testing.T) {
	actorUUID := uuid.New()
	cUUID := uuid.New()
	apiUUID := uuid.New()
	tenantID := int64(1)

	t.Run("findByUUID error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) { return nil, errors.New("db err") },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, actorReader(tenantID), nil, nil)
		err := svc.RemoveClientAPI(context.Background(), tenantID, cUUID, apiUUID, actorUUID)
		require.Error(t, err)
	})
}

func TestClientService_GetClientAPIPermissions_EdgeCases(t *testing.T) {
	cUUID := uuid.New()
	apiUUID := uuid.New()
	tenantID := int64(1)

	t.Run("findByClientUUIDAndAPIUUID error", func(t *testing.T) {
		caRepo := &mockClientAPIRepo{
			findByClientUUIDAndAPIUUIDFn: func(_, _ uuid.UUID) (*ClientAPI, error) {
				return nil, errors.New("db err")
			},
		}
		svc := buildFullClientService(t, &mockClientRepo{}, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, caRepo, &mockAPIReader{}, &mockActorReader{}, nil)
		_, err := svc.GetClientAPIPermissions(context.Background(), tenantID, cUUID, apiUUID)
		require.Error(t, err)
	})

	t.Run("client findByUUID error", func(t *testing.T) {
		caRepo := &mockClientAPIRepo{
			findByClientUUIDAndAPIUUIDFn: func(_, _ uuid.UUID) (*ClientAPI, error) {
				return &ClientAPI{ClientAPIID: 1}, nil
			},
		}
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) { return nil, errors.New("db err") },
		}
		svc := buildFullClientService(t, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, caRepo, &mockAPIReader{}, &mockActorReader{}, nil)
		_, err := svc.GetClientAPIPermissions(context.Background(), tenantID, cUUID, apiUUID)
		require.Error(t, err)
	})

	t.Run("FindByClientAPIID error", func(t *testing.T) {
		caRepo := &mockClientAPIRepo{
			findByClientUUIDAndAPIUUIDFn: func(_, _ uuid.UUID) (*ClientAPI, error) {
				return &ClientAPI{ClientAPIID: 1}, nil
			},
		}
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) {
				return &Client{ClientID: 1, IdentityProvider: &IdentityProvider{TenantID: tenantID}}, nil
			},
		}
		cpRepo := &mockClientPermissionRepo{
			findByClientAPIIDFn: func(_ int64) ([]ClientPermission, error) { return nil, errors.New("db err") },
		}
		svc := buildFullClientService(t, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, cpRepo, caRepo, &mockAPIReader{}, &mockActorReader{}, nil)
		_, err := svc.GetClientAPIPermissions(context.Background(), tenantID, cUUID, apiUUID)
		require.Error(t, err)
	})
}

func TestClientService_AddClientAPIPermissions_EdgeCases(t *testing.T) {
	actorUUID := uuid.New()
	cUUID := uuid.New()
	apiUUID := uuid.New()
	permUUID := uuid.New()
	tenantID := int64(1)

	t.Run("findByUUID client error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) { return nil, errors.New("db err") },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, actorReader(tenantID), nil, nil)
		err := svc.AddClientAPIPermissions(context.Background(), tenantID, cUUID, apiUUID, []uuid.UUID{permUUID}, shared.UserActor(actorUUID))
		require.Error(t, err)
	})

	t.Run("findByClientUUIDAndAPIUUID error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) {
				return &Client{ClientID: 1, IdentityProvider: &IdentityProvider{TenantID: tenantID}}, nil
			},
		}
		caRepo := &mockClientAPIRepo{
			findByClientUUIDAndAPIUUIDFn: func(_, _ uuid.UUID) (*ClientAPI, error) {
				return nil, errors.New("db err")
			},
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, caRepo, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, actorReader(tenantID), nil, nil)
		err := svc.AddClientAPIPermissions(context.Background(), tenantID, cUUID, apiUUID, []uuid.UUID{permUUID}, shared.UserActor(actorUUID))
		require.Error(t, err)
	})

	t.Run("findByUUID permission error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) {
				return &Client{ClientID: 1, IdentityProvider: &IdentityProvider{TenantID: tenantID}}, nil
			},
		}
		caRepo := &mockClientAPIRepo{
			findByClientUUIDAndAPIUUIDFn: func(_, _ uuid.UUID) (*ClientAPI, error) {
				return &ClientAPI{ClientAPIID: 1}, nil
			},
		}
		permRepo := &mockPermissionReader{
			findByUUIDFn: func(_ any, _ ...string) (*Permission, error) { return nil, errors.New("perm err") },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			permRepo, &mockClientPermissionRepo{}, caRepo, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, actorReader(tenantID), nil, nil)
		err := svc.AddClientAPIPermissions(context.Background(), tenantID, cUUID, apiUUID, []uuid.UUID{permUUID}, shared.UserActor(actorUUID))
		require.Error(t, err)
	})

	t.Run("FindByClientAPIAndPermission error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) {
				return &Client{ClientID: 1, IdentityProvider: &IdentityProvider{TenantID: tenantID}}, nil
			},
		}
		caRepo := &mockClientAPIRepo{
			findByClientUUIDAndAPIUUIDFn: func(_, _ uuid.UUID) (*ClientAPI, error) {
				return &ClientAPI{ClientAPIID: 1}, nil
			},
		}
		permRepo := &mockPermissionReader{
			findByUUIDFn: func(_ any, _ ...string) (*Permission, error) {
				return &Permission{PermissionID: 1, TenantID: 1}, nil
			},
		}
		cpRepo := &mockClientPermissionRepo{
			findByClientAPIAndPermissionFn: func(_, _ int64) (*ClientPermission, error) {
				return nil, errors.New("db err")
			},
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			permRepo, cpRepo, caRepo, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, actorReader(tenantID), nil, nil)
		err := svc.AddClientAPIPermissions(context.Background(), tenantID, cUUID, apiUUID, []uuid.UUID{permUUID}, shared.UserActor(actorUUID))
		require.Error(t, err)
	})

	t.Run("Create unique constraint error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) {
				return &Client{ClientID: 1, IdentityProvider: &IdentityProvider{TenantID: tenantID}}, nil
			},
		}
		caRepo := &mockClientAPIRepo{
			findByClientUUIDAndAPIUUIDFn: func(_, _ uuid.UUID) (*ClientAPI, error) {
				return &ClientAPI{ClientAPIID: 1}, nil
			},
		}
		permRepo := &mockPermissionReader{
			findByUUIDFn: func(_ any, _ ...string) (*Permission, error) {
				return &Permission{PermissionID: 1, TenantID: 1}, nil
			},
		}
		cpRepo := &mockClientPermissionRepo{
			findByClientAPIAndPermissionFn: func(_, _ int64) (*ClientPermission, error) {
				return nil, nil
			},
			createFn: func(_ *ClientPermission) (*ClientPermission, error) {
				return nil, errors.New("uq_client_permissions_client_permission violation")
			},
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			permRepo, cpRepo, caRepo, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, actorReader(tenantID), nil, nil)
		err := svc.AddClientAPIPermissions(context.Background(), tenantID, cUUID, apiUUID, []uuid.UUID{permUUID}, shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "already assigned")
	})

	t.Run("Create generic error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) {
				return &Client{ClientID: 1, IdentityProvider: &IdentityProvider{TenantID: tenantID}}, nil
			},
		}
		caRepo := &mockClientAPIRepo{
			findByClientUUIDAndAPIUUIDFn: func(_, _ uuid.UUID) (*ClientAPI, error) {
				return &ClientAPI{ClientAPIID: 1}, nil
			},
		}
		permRepo := &mockPermissionReader{
			findByUUIDFn: func(_ any, _ ...string) (*Permission, error) {
				return &Permission{PermissionID: 1, TenantID: 1}, nil
			},
		}
		cpRepo := &mockClientPermissionRepo{
			findByClientAPIAndPermissionFn: func(_, _ int64) (*ClientPermission, error) {
				return nil, nil
			},
			createFn: func(_ *ClientPermission) (*ClientPermission, error) {
				return nil, errors.New("generic db error")
			},
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			permRepo, cpRepo, caRepo, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, actorReader(tenantID), nil, nil)
		err := svc.AddClientAPIPermissions(context.Background(), tenantID, cUUID, apiUUID, []uuid.UUID{permUUID}, shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "generic db error")
	})
}

func TestClientService_RemoveClientAPIPermission_EdgeCases(t *testing.T) {
	actorUUID := uuid.New()
	cUUID := uuid.New()
	apiUUID := uuid.New()
	permUUID := uuid.New()
	tenantID := int64(1)

	t.Run("findByUUID client error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) { return nil, errors.New("db err") },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, actorReader(tenantID), nil, nil)
		err := svc.RemoveClientAPIPermission(context.Background(), tenantID, cUUID, apiUUID, permUUID, actorUUID)
		require.Error(t, err)
	})

	t.Run("findByClientUUIDAndAPIUUID error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) {
				return &Client{ClientID: 1, IdentityProvider: &IdentityProvider{TenantID: tenantID}}, nil
			},
		}
		caRepo := &mockClientAPIRepo{
			findByClientUUIDAndAPIUUIDFn: func(_, _ uuid.UUID) (*ClientAPI, error) {
				return nil, errors.New("db err")
			},
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, caRepo, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, actorReader(tenantID), nil, nil)
		err := svc.RemoveClientAPIPermission(context.Background(), tenantID, cUUID, apiUUID, permUUID, actorUUID)
		require.Error(t, err)
	})

	t.Run("findByUUID permission error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) {
				return &Client{ClientID: 1, IdentityProvider: &IdentityProvider{TenantID: tenantID}}, nil
			},
		}
		caRepo := &mockClientAPIRepo{
			findByClientUUIDAndAPIUUIDFn: func(_, _ uuid.UUID) (*ClientAPI, error) {
				return &ClientAPI{ClientAPIID: 1}, nil
			},
		}
		permRepo := &mockPermissionReader{
			findByUUIDFn: func(_ any, _ ...string) (*Permission, error) { return nil, errors.New("db err") },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			permRepo, &mockClientPermissionRepo{}, caRepo, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, actorReader(tenantID), nil, nil)
		err := svc.RemoveClientAPIPermission(context.Background(), tenantID, cUUID, apiUUID, permUUID, actorUUID)
		require.Error(t, err)
	})

	t.Run("RemoveByClientAPIAndPermission error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) {
				return &Client{ClientID: 1, IdentityProvider: &IdentityProvider{TenantID: tenantID}}, nil
			},
		}
		caRepo := &mockClientAPIRepo{
			findByClientUUIDAndAPIUUIDFn: func(_, _ uuid.UUID) (*ClientAPI, error) {
				return &ClientAPI{ClientAPIID: 1}, nil
			},
		}
		permRepo := &mockPermissionReader{
			findByUUIDFn: func(_ any, _ ...string) (*Permission, error) {
				return &Permission{PermissionID: 1, TenantID: 1}, nil
			},
		}
		cpRepo := &mockClientPermissionRepo{
			removeByClientAPIAndPermissionFn: func(_, _ int64) error { return errors.New("del err") },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			permRepo, cpRepo, caRepo, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, actorReader(tenantID), nil, nil)
		err := svc.RemoveClientAPIPermission(context.Background(), tenantID, cUUID, apiUUID, permUUID, actorUUID)
		require.Error(t, err)
	})
}

// A client's direct API permissions land in the same `permissions` claim as its
// roles do, so the second grant path needs the same containment as the first.
func TestClientService_AddClientAPIPermissions_EscalationGuard(t *testing.T) {
	cUUID := uuid.New()
	apiUUID := uuid.New()
	permUUID := uuid.New()
	actorUUID := uuid.New()
	tenantID := int64(1)

	buildSvc := func(t *testing.T, commits bool, authority *mockGrantAuthorityRepo) (ClientService, *bool) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		if commits {
			mock.ExpectCommit()
		} else {
			mock.ExpectRollback()
		}
		created := false
		clientRepo := &mockClientRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Client, error) {
				return &Client{ClientID: 1, TenantID: tenantID}, nil
			},
		}
		caRepo := &mockClientAPIRepo{
			findByClientUUIDAndAPIUUIDFn: func(_, _ uuid.UUID) (*ClientAPI, error) {
				return &ClientAPI{ClientAPIID: 1}, nil
			},
		}
		permRepo := &mockPermissionReader{
			findByUUIDFn: func(_ any, _ ...string) (*Permission, error) {
				return &Permission{PermissionID: 1, TenantID: tenantID, Name: "tenant:delete"}, nil
			},
		}
		cpRepo := &mockClientPermissionRepo{
			createFn: func(cp *ClientPermission) (*ClientPermission, error) {
				created = true
				return cp, nil
			},
		}
		svc := withGrantAuthority(newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			permRepo, cpRepo, caRepo, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, actorReader(tenantID), nil, nil), authority)
		return svc, &created
	}

	t.Run("an actor cannot attach a permission they do not hold", func(t *testing.T) {
		svc, created := buildSvc(t, false, &mockGrantAuthorityRepo{
			actorPermissionNamesFn: func(int64, int64) ([]string, error) {
				return []string{"client:api:permission:create"}, nil
			},
		})
		err := svc.AddClientAPIPermissions(context.Background(), tenantID, cUUID, apiUUID, []uuid.UUID{permUUID}, shared.UserActor(actorUUID))
		require.Error(t, err)
		var forbidden *apperror.ForbiddenError
		assert.ErrorAs(t, err, &forbidden)
		assert.Contains(t, err.Error(), "tenant:delete")
		assert.False(t, *created, "nothing may be written when the batch is refused")
	})

	t.Run("an actor may attach a permission they already hold", func(t *testing.T) {
		svc, created := buildSvc(t, true, &mockGrantAuthorityRepo{
			actorPermissionsFn: func(int64, int64) ([]shared.PermissionRef, error) {
				return []shared.PermissionRef{{ID: 1, Name: "tenant:delete"}}, nil
			},
		})
		require.NoError(t, svc.AddClientAPIPermissions(
			context.Background(), tenantID, cUUID, apiUUID, []uuid.UUID{permUUID}, shared.UserActor(actorUUID)))
		assert.True(t, *created)
	})

	// IAM-003: names are unique only per API, so holding another API's
	// same-named permission does not satisfy this one.
	t.Run("a same-named permission of another API does not count", func(t *testing.T) {
		svc, created := buildSvc(t, false, &mockGrantAuthorityRepo{
			actorPermissionsFn: func(int64, int64) ([]shared.PermissionRef, error) {
				return []shared.PermissionRef{{ID: 99, Name: "tenant:delete"}}, nil
			},
		})
		err := svc.AddClientAPIPermissions(context.Background(), tenantID, cUUID, apiUUID, []uuid.UUID{permUUID}, shared.UserActor(actorUUID))
		var forbidden *apperror.ForbiddenError
		assert.ErrorAs(t, err, &forbidden)
		assert.False(t, *created)
	})

	t.Run("an unreadable actor permission set denies the grant", func(t *testing.T) {
		svc, created := buildSvc(t, false, &mockGrantAuthorityRepo{
			actorPermissionNamesFn: func(int64, int64) ([]string, error) { return nil, errors.New("db err") },
		})
		require.Error(t, svc.AddClientAPIPermissions(
			context.Background(), tenantID, cUUID, apiUUID, []uuid.UUID{permUUID}, shared.UserActor(actorUUID)))
		assert.False(t, *created)
	})
}
