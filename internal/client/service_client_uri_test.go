package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClientService_CreateURI(t *testing.T) {
	cUUID := uuid.New()
	actorUUID := uuid.New()
	tenantID := int64(1)

	t.Run("client not found", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := newTestClientService(gormDB, &mockClientRepo{}, &mockClientURIRepo{}, &mockIdentityProviderRepo{},
			&mockPermissionRepo{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleRepo{},
			&mockAPIRepo{}, actorUserRepo(tenantID), &mockTenantRepo{}, nil, nil)
		_, err := svc.CreateURI(context.Background(), cUUID, tenantID, "https://cb.test", shared.ClientURITypeRedirect, actorUUID)
		require.Error(t, err)
	})

	t.Run("actor not found", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Client, error) {
				return &Client{ClientID: 1, TenantID: tenantID}, nil
			},
		}
		userRepo := &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) { return nil, nil },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderRepo{},
			&mockPermissionRepo{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleRepo{},
			&mockAPIRepo{}, userRepo, &mockTenantRepo{}, nil, nil)
		_, err := svc.CreateURI(context.Background(), cUUID, tenantID, "https://cb.test", shared.ClientURITypeRedirect, actorUUID)
		require.Error(t, err)
	})

	t.Run("tenant mismatch → access denied", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Client, error) {
				return &Client{ClientID: 1, TenantID: 999}, nil
			},
		}
		userRepo := &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) { return actorUser(tenantID), nil },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderRepo{},
			&mockPermissionRepo{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleRepo{},
			&mockAPIRepo{}, userRepo, &mockTenantRepo{}, nil, nil)
		_, err := svc.CreateURI(context.Background(), cUUID, tenantID, "https://cb.test", shared.ClientURITypeRedirect, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("success", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		clientRepo := &mockClientRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Client, error) {
				return &Client{ClientID: 1, TenantID: tenantID}, nil
			},
		}
		userRepo := &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) { return actorUser(tenantID), nil },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderRepo{},
			&mockPermissionRepo{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleRepo{},
			&mockAPIRepo{}, userRepo, &mockTenantRepo{}, nil, nil)
		res, err := svc.CreateURI(context.Background(), cUUID, tenantID, "https://cb.test", shared.ClientURITypeRedirect, actorUUID)
		require.NoError(t, err)
		assert.NotNil(t, res)
	})
}

func TestClientService_UpdateURI(t *testing.T) {
	cUUID := uuid.New()
	uriUUID := uuid.New()
	actorUUID := uuid.New()
	tenantID := int64(1)

	t.Run("client not found", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := newTestClientService(gormDB, &mockClientRepo{}, &mockClientURIRepo{}, &mockIdentityProviderRepo{},
			&mockPermissionRepo{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleRepo{},
			&mockAPIRepo{}, actorUserRepo(tenantID), &mockTenantRepo{}, nil, nil)
		_, err := svc.UpdateURI(context.Background(), cUUID, tenantID, uriUUID, "https://new.test", shared.ClientURITypeRedirect, actorUUID)
		require.Error(t, err)
	})

	t.Run("actor not found", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Client, error) {
				return &Client{ClientID: 1, TenantID: tenantID}, nil
			},
		}
		userRepo := &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) { return nil, nil },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderRepo{},
			&mockPermissionRepo{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleRepo{},
			&mockAPIRepo{}, userRepo, &mockTenantRepo{}, nil, nil)
		_, err := svc.UpdateURI(context.Background(), cUUID, tenantID, uriUUID, "https://new.test", shared.ClientURITypeRedirect, actorUUID)
		require.Error(t, err)
	})

	t.Run("URI not found", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Client, error) {
				return &Client{ClientID: 1, TenantID: tenantID}, nil
			},
		}
		userRepo := &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) { return actorUser(tenantID), nil },
		}
		uriRepo := &mockClientURIRepo{
			findByUUIDAndTenantIDFn: func(_ string, _ int64) (*ClientURI, error) { return nil, nil },
		}
		svc := newTestClientService(gormDB, clientRepo, uriRepo, &mockIdentityProviderRepo{},
			&mockPermissionRepo{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleRepo{},
			&mockAPIRepo{}, userRepo, &mockTenantRepo{}, nil, nil)
		_, err := svc.UpdateURI(context.Background(), cUUID, tenantID, uriUUID, "https://new.test", shared.ClientURITypeRedirect, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "URI not found")
	})

	t.Run("URI belongs to different client", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Client, error) {
				return &Client{ClientID: 1, TenantID: tenantID}, nil
			},
		}
		userRepo := &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) { return actorUser(tenantID), nil },
		}
		uriRepo := &mockClientURIRepo{
			findByUUIDAndTenantIDFn: func(_ string, _ int64) (*ClientURI, error) {
				return &ClientURI{ClientID: 999}, nil // different client
			},
		}
		svc := newTestClientService(gormDB, clientRepo, uriRepo, &mockIdentityProviderRepo{},
			&mockPermissionRepo{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleRepo{},
			&mockAPIRepo{}, userRepo, &mockTenantRepo{}, nil, nil)
		_, err := svc.UpdateURI(context.Background(), cUUID, tenantID, uriUUID, "https://new.test", shared.ClientURITypeRedirect, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "does not belong")
	})

	t.Run("success", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		clientRepo := &mockClientRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Client, error) {
				return &Client{ClientID: 1, TenantID: tenantID}, nil
			},
		}
		userRepo := &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) { return actorUser(tenantID), nil },
		}
		uriRepo := &mockClientURIRepo{
			findByUUIDAndTenantIDFn: func(_ string, _ int64) (*ClientURI, error) {
				return &ClientURI{ClientID: 1}, nil
			},
		}
		svc := newTestClientService(gormDB, clientRepo, uriRepo, &mockIdentityProviderRepo{},
			&mockPermissionRepo{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleRepo{},
			&mockAPIRepo{}, userRepo, &mockTenantRepo{}, nil, nil)
		res, err := svc.UpdateURI(context.Background(), cUUID, tenantID, uriUUID, "https://new.test", shared.ClientURITypeRedirect, actorUUID)
		require.NoError(t, err)
		assert.NotNil(t, res)
	})
}

func TestClientService_DeleteURI(t *testing.T) {
	cUUID := uuid.New()
	uriUUID := uuid.New()
	actorUUID := uuid.New()
	tenantID := int64(1)

	t.Run("client not found", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := newTestClientService(gormDB, &mockClientRepo{}, &mockClientURIRepo{}, &mockIdentityProviderRepo{},
			&mockPermissionRepo{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleRepo{},
			&mockAPIRepo{}, actorUserRepo(tenantID), &mockTenantRepo{}, nil, nil)
		_, err := svc.DeleteURI(context.Background(), cUUID, tenantID, uriUUID, actorUUID)
		require.Error(t, err)
	})

	t.Run("actor not found", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Client, error) {
				return &Client{ClientID: 1, TenantID: tenantID}, nil
			},
		}
		userRepo := &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) { return nil, nil },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderRepo{},
			&mockPermissionRepo{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleRepo{},
			&mockAPIRepo{}, userRepo, &mockTenantRepo{}, nil, nil)
		_, err := svc.DeleteURI(context.Background(), cUUID, tenantID, uriUUID, actorUUID)
		require.Error(t, err)
	})

	t.Run("URI not found", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Client, error) {
				return &Client{ClientID: 1, TenantID: tenantID}, nil
			},
		}
		userRepo := &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) { return actorUser(tenantID), nil },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderRepo{},
			&mockPermissionRepo{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleRepo{},
			&mockAPIRepo{}, userRepo, &mockTenantRepo{}, nil, nil)
		_, err := svc.DeleteURI(context.Background(), cUUID, tenantID, uriUUID, actorUUID)
		require.Error(t, err)
	})

	t.Run("URI belongs to different client", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Client, error) {
				return &Client{ClientID: 1, TenantID: tenantID}, nil
			},
		}
		userRepo := &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) { return actorUser(tenantID), nil },
		}
		uriRepo := &mockClientURIRepo{
			findByUUIDAndTenantIDFn: func(_ string, _ int64) (*ClientURI, error) {
				return &ClientURI{ClientID: 999}, nil
			},
		}
		svc := newTestClientService(gormDB, clientRepo, uriRepo, &mockIdentityProviderRepo{},
			&mockPermissionRepo{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleRepo{},
			&mockAPIRepo{}, userRepo, &mockTenantRepo{}, nil, nil)
		_, err := svc.DeleteURI(context.Background(), cUUID, tenantID, uriUUID, actorUUID)
		require.Error(t, err)
	})

	t.Run("success", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		clientRepo := &mockClientRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Client, error) {
				return &Client{ClientID: 1, TenantID: tenantID}, nil
			},
		}
		userRepo := &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) { return actorUser(tenantID), nil },
		}
		uriRepo := &mockClientURIRepo{
			findByUUIDAndTenantIDFn: func(_ string, _ int64) (*ClientURI, error) {
				return &ClientURI{ClientID: 1}, nil
			},
		}
		svc := newTestClientService(gormDB, clientRepo, uriRepo, &mockIdentityProviderRepo{},
			&mockPermissionRepo{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleRepo{},
			&mockAPIRepo{}, userRepo, &mockTenantRepo{}, nil, nil)
		res, err := svc.DeleteURI(context.Background(), cUUID, tenantID, uriUUID, actorUUID)
		require.NoError(t, err)
		assert.NotNil(t, res)
	})
}

func TestClientService_CreateURI_EdgeCases(t *testing.T) {
	cUUID := uuid.New()
	actorUUID := uuid.New()
	tenantID := int64(1)

	t.Run("URI create error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Client, error) {
				return &Client{ClientID: 1, TenantID: tenantID}, nil
			},
		}
		userRepo := &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) { return actorUser(tenantID), nil },
		}
		uriRepo := &mockClientURIRepo{
			createOrUpdateFn: func(_ *ClientURI) (*ClientURI, error) {
				return nil, errors.New("create err")
			},
		}
		svc := newTestClientService(gormDB, clientRepo, uriRepo, &mockIdentityProviderRepo{},
			&mockPermissionRepo{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleRepo{},
			&mockAPIRepo{}, userRepo, &mockTenantRepo{}, nil, nil)
		_, err := svc.CreateURI(context.Background(), cUUID, tenantID, "https://cb.test", shared.ClientURITypeRedirect, actorUUID)
		require.Error(t, err)
	})

	t.Run("post-save fetch error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		fetchCount := 0
		clientRepo := &mockClientRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Client, error) {
				fetchCount++
				if fetchCount == 1 {
					return &Client{ClientID: 1, TenantID: tenantID}, nil
				}
				return nil, errors.New("fetch err")
			},
		}
		userRepo := &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) { return actorUser(tenantID), nil },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderRepo{},
			&mockPermissionRepo{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleRepo{},
			&mockAPIRepo{}, userRepo, &mockTenantRepo{}, nil, nil)
		_, err := svc.CreateURI(context.Background(), cUUID, tenantID, "https://cb.test", shared.ClientURITypeRedirect, actorUUID)
		require.Error(t, err)
	})

	t.Run("tenant mismatch", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Client, error) {
				return &Client{ClientID: 1, TenantID: 999}, nil
			},
		}
		userRepo := &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) { return actorUser(tenantID), nil },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderRepo{},
			&mockPermissionRepo{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleRepo{},
			&mockAPIRepo{}, userRepo, &mockTenantRepo{}, nil, nil)
		_, err := svc.CreateURI(context.Background(), cUUID, tenantID, "https://cb.test", shared.ClientURITypeRedirect, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})
}

func TestClientService_UpdateURI_EdgeCases(t *testing.T) {
	cUUID := uuid.New()
	uriUUID := uuid.New()
	actorUUID := uuid.New()
	tenantID := int64(1)

	t.Run("tenant mismatch", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Client, error) {
				return &Client{ClientID: 1, TenantID: 999}, nil
			},
		}
		userRepo := &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) { return actorUser(tenantID), nil },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderRepo{},
			&mockPermissionRepo{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleRepo{},
			&mockAPIRepo{}, userRepo, &mockTenantRepo{}, nil, nil)
		_, err := svc.UpdateURI(context.Background(), cUUID, tenantID, uriUUID, "https://new.test", shared.ClientURITypeRedirect, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("URI save error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Client, error) {
				return &Client{ClientID: 1, TenantID: tenantID}, nil
			},
		}
		userRepo := &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) { return actorUser(tenantID), nil },
		}
		uriRepo := &mockClientURIRepo{
			findByUUIDAndTenantIDFn: func(_ string, _ int64) (*ClientURI, error) {
				return &ClientURI{ClientID: 1}, nil
			},
			createOrUpdateFn: func(_ *ClientURI) (*ClientURI, error) {
				return nil, errors.New("save err")
			},
		}
		svc := newTestClientService(gormDB, clientRepo, uriRepo, &mockIdentityProviderRepo{},
			&mockPermissionRepo{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleRepo{},
			&mockAPIRepo{}, userRepo, &mockTenantRepo{}, nil, nil)
		_, err := svc.UpdateURI(context.Background(), cUUID, tenantID, uriUUID, "https://new.test", shared.ClientURITypeRedirect, actorUUID)
		require.Error(t, err)
	})

	t.Run("post-save fetch error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		fetchCount := 0
		clientRepo := &mockClientRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Client, error) {
				fetchCount++
				if fetchCount == 1 {
					return &Client{ClientID: 1, TenantID: tenantID}, nil
				}
				return nil, errors.New("fetch err")
			},
		}
		userRepo := &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) { return actorUser(tenantID), nil },
		}
		uriRepo := &mockClientURIRepo{
			findByUUIDAndTenantIDFn: func(_ string, _ int64) (*ClientURI, error) {
				return &ClientURI{ClientID: 1}, nil
			},
		}
		svc := newTestClientService(gormDB, clientRepo, uriRepo, &mockIdentityProviderRepo{},
			&mockPermissionRepo{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleRepo{},
			&mockAPIRepo{}, userRepo, &mockTenantRepo{}, nil, nil)
		_, err := svc.UpdateURI(context.Background(), cUUID, tenantID, uriUUID, "https://new.test", shared.ClientURITypeRedirect, actorUUID)
		require.Error(t, err)
	})
}

func TestClientService_DeleteURI_EdgeCases(t *testing.T) {
	cUUID := uuid.New()
	uriUUID := uuid.New()
	actorUUID := uuid.New()
	tenantID := int64(1)

	t.Run("tenant mismatch", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Client, error) {
				return &Client{ClientID: 1, TenantID: 999}, nil
			},
		}
		userRepo := &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) { return actorUser(tenantID), nil },
		}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderRepo{},
			&mockPermissionRepo{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleRepo{},
			&mockAPIRepo{}, userRepo, &mockTenantRepo{}, nil, nil)
		_, err := svc.DeleteURI(context.Background(), cUUID, tenantID, uriUUID, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("delete error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Client, error) {
				return &Client{ClientID: 1, TenantID: tenantID}, nil
			},
		}
		userRepo := &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) { return actorUser(tenantID), nil },
		}
		uriRepo := &mockClientURIRepo{
			findByUUIDAndTenantIDFn: func(_ string, _ int64) (*ClientURI, error) {
				return &ClientURI{ClientID: 1}, nil
			},
			deleteByUUIDAndTenantIDFn: func(_ string, _ int64) error { return errors.New("del err") },
		}
		svc := newTestClientService(gormDB, clientRepo, uriRepo, &mockIdentityProviderRepo{},
			&mockPermissionRepo{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleRepo{},
			&mockAPIRepo{}, userRepo, &mockTenantRepo{}, nil, nil)
		_, err := svc.DeleteURI(context.Background(), cUUID, tenantID, uriUUID, actorUUID)
		require.Error(t, err)
	})
}

// replaceURIsHarness wires ReplaceURIs over in-memory URI rows and records the
// writes it makes.
type replaceURIsHarness struct {
	rows    []ClientURI
	deleted []string
	created []ClientURI
}

func (h *replaceURIsHarness) service(t *testing.T, c *Client, commit bool) ClientService {
	t.Helper()
	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	if commit {
		mock.ExpectCommit()
	} else {
		mock.ExpectRollback()
	}
	tenantID := int64(1)
	clientRepo := &mockClientRepo{findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Client, error) { return c, nil }}
	userRepo := &mockUserRepo{findByUUIDFn: func(any, ...string) (*User, error) { return actorUser(tenantID), nil }}
	uriRepo := &mockClientURIRepo{
		findByClientIDAndTypeFn: func(_ int64, uriType string, _ int64) ([]ClientURI, error) {
			var out []ClientURI
			for _, r := range h.rows {
				if r.Type == uriType {
					out = append(out, r)
				}
			}
			return out, nil
		},
		deleteByUUIDAndTenantIDFn: func(id string, _ int64) error { h.deleted = append(h.deleted, id); return nil },
		createOrUpdateFn:          func(u *ClientURI) (*ClientURI, error) { h.created = append(h.created, *u); return u, nil },
	}
	return newTestClientService(gormDB, clientRepo, uriRepo, &mockIdentityProviderRepo{},
		&mockPermissionRepo{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleRepo{},
		&mockAPIRepo{}, userRepo, &mockTenantRepo{}, nil, nil)
}

func TestClientService_ReplaceURIs(t *testing.T) {
	ctx := context.Background()
	spa := func() *Client { return &Client{ClientID: 7, TenantID: 1, Name: "spa", ClientType: "spa"} }
	keepUUID, dropUUID, legacyUUID, logoutUUID := uuid.New(), uuid.New(), uuid.New(), uuid.New()

	t.Run("keeps listed rows, creates new ones, deletes the rest; unlisted types untouched", func(t *testing.T) {
		h := &replaceURIsHarness{rows: []ClientURI{
			{ClientURIUUID: keepUUID, URI: "https://app.example/cb", Type: shared.ClientURITypeRedirect},
			{ClientURIUUID: dropUUID, URI: "https://old.example/cb", Type: shared.ClientURITypeRedirect},
			{ClientURIUUID: legacyUUID, URI: "https://app.example", Type: shared.ClientURITypeOrigin},
			{ClientURIUUID: logoutUUID, URI: "https://app.example/bye", Type: shared.ClientURITypeLogout},
		}}
		_, err := h.service(t, spa(), true).ReplaceURIs(ctx, uuid.New(), 1, map[string][]string{
			shared.ClientURITypeRedirect:   {"https://app.example/cb", "https://app.example/cb2", "https://app.example/cb2"},
			shared.ClientURITypeCORSOrigin: {"https://app.example"},
		}, uuid.New())
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{dropUUID.String(), legacyUUID.String()}, h.deleted, "legacy origin_uri goes with a cors_origin_uri replace; logout_uri is untouched")
		require.Len(t, h.created, 2, "a duplicate in the request is written once")
		assert.Equal(t, "https://app.example/cb2", h.created[0].URI)
		assert.Equal(t, shared.ClientURITypeCORSOrigin, h.created[1].Type)
	})

	t.Run("an empty list clears the type", func(t *testing.T) {
		h := &replaceURIsHarness{rows: []ClientURI{{ClientURIUUID: logoutUUID, URI: "https://app.example/bye", Type: shared.ClientURITypeLogout}}}
		_, err := h.service(t, spa(), true).ReplaceURIs(ctx, uuid.New(), 1, map[string][]string{shared.ClientURITypeLogout: {}}, uuid.New())
		require.NoError(t, err)
		assert.Equal(t, []string{logoutUUID.String()}, h.deleted)
	})

	t.Run("one invalid URI rolls back the whole write", func(t *testing.T) {
		h := &replaceURIsHarness{rows: []ClientURI{{ClientURIUUID: dropUUID, URI: "https://old.example/cb", Type: shared.ClientURITypeRedirect}}}
		_, err := h.service(t, spa(), false).ReplaceURIs(ctx, uuid.New(), 1, map[string][]string{
			shared.ClientURITypeRedirect: {"https://app.example/cb", "javascript:alert(1)"},
		}, uuid.New())
		require.Error(t, err)
		assert.Empty(t, h.deleted)
		assert.Empty(t, h.created)
	})

	t.Run("refuses an unknown type", func(t *testing.T) {
		h := &replaceURIsHarness{}
		_, err := h.service(t, spa(), false).ReplaceURIs(ctx, uuid.New(), 1, map[string][]string{shared.ClientURITypeLogin: {"https://x"}}, uuid.New())
		require.Error(t, err)
	})

	t.Run("refuses a system client", func(t *testing.T) {
		c := spa()
		c.IsSystem = true
		h := &replaceURIsHarness{}
		_, err := h.service(t, c, false).ReplaceURIs(ctx, uuid.New(), 1, map[string][]string{shared.ClientURITypeRedirect: {}}, uuid.New())
		require.ErrorContains(t, err, errSystemClientURIs)
	})

	t.Run("client in another tenant is not found", func(t *testing.T) {
		c := spa()
		c.TenantID = 2
		h := &replaceURIsHarness{}
		_, err := h.service(t, c, false).ReplaceURIs(ctx, uuid.New(), 1, map[string][]string{}, uuid.New())
		require.ErrorContains(t, err, "not found")
	})
}

func TestClientHandler_ReplaceURIs(t *testing.T) {
	req := func(body string, clientUUID string) *http.Request {
		return withChiParam(httptest.NewRequest(http.MethodPut, "/", bytes.NewBufferString(body)), "client_uuid", clientUUID)
	}

	t.Run("no tenant returns 401", func(t *testing.T) {
		w := httptest.NewRecorder()
		NewClientHandler(&mockClientService{}).ReplaceURIs(w, withUser(req(`{}`, testResourceUUID.String())))
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})
	t.Run("no user returns 401", func(t *testing.T) {
		w := httptest.NewRecorder()
		NewClientHandler(&mockClientService{}).ReplaceURIs(w, withTenant(req(`{}`, testResourceUUID.String())))
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})
	t.Run("invalid client uuid returns 400", func(t *testing.T) {
		w := httptest.NewRecorder()
		NewClientHandler(&mockClientService{}).ReplaceURIs(w, withTenantAndUser(req(`{}`, "bad")))
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})
	t.Run("bad body returns 400", func(t *testing.T) {
		w := httptest.NewRecorder()
		NewClientHandler(&mockClientService{}).ReplaceURIs(w, withTenantAndUser(req(`{bad`, testResourceUUID.String())))
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})
	t.Run("service validation error returns 400", func(t *testing.T) {
		svc := &mockClientService{replaceURIsFn: func(uuid.UUID, int64, map[string][]string, uuid.UUID) (*ClientServiceDataResult, error) {
			return nil, apperror.NewValidation("redirect URI must be https")
		}}
		w := httptest.NewRecorder()
		NewClientHandler(svc).ReplaceURIs(w, withTenantAndUser(req(`{"redirect_uri":["http://app.example/cb"]}`, testResourceUUID.String())))
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})
	for name, body := range map[string]string{
		"empty uri":     `{"redirect_uri":[""]}`,
		"too short uri": `{"logout_uri":["x"]}`,
		"too long uri":  `{"cors_origin_uri":["https://` + strings.Repeat("a", 2048) + `"]}`,
		"too many uris": `{"redirect_uri":[` + strings.TrimSuffix(strings.Repeat(`"https://a.example",`, 101), ",") + `]}`,
	} {
		t.Run("request validation: "+name+" returns 400 before the service", func(t *testing.T) {
			called := false
			svc := &mockClientService{replaceURIsFn: func(uuid.UUID, int64, map[string][]string, uuid.UUID) (*ClientServiceDataResult, error) {
				called = true
				return &ClientServiceDataResult{}, nil
			}}
			w := httptest.NewRecorder()
			NewClientHandler(svc).ReplaceURIs(w, withTenantAndUser(req(body, testResourceUUID.String())))
			assert.Equal(t, http.StatusBadRequest, w.Code)
			assert.False(t, called)
		})
	}
	t.Run("service error returns 500", func(t *testing.T) {
		svc := &mockClientService{replaceURIsFn: func(uuid.UUID, int64, map[string][]string, uuid.UUID) (*ClientServiceDataResult, error) {
			return nil, errors.New("db error")
		}}
		w := httptest.NewRecorder()
		NewClientHandler(svc).ReplaceURIs(w, withTenantAndUser(req(`{}`, testResourceUUID.String())))
		assert.Equal(t, http.StatusInternalServerError, w.Code)
	})
	t.Run("absent types stay absent, empty lists are sent as clears", func(t *testing.T) {
		var got map[string][]string
		svc := &mockClientService{replaceURIsFn: func(_ uuid.UUID, _ int64, uris map[string][]string, _ uuid.UUID) (*ClientServiceDataResult, error) {
			got = uris
			list := []ClientURIServiceDataResult{{URI: "https://app.example/cb", Type: shared.ClientURITypeRedirect}}
			return &ClientServiceDataResult{ClientURIs: &list}, nil
		}}
		w := httptest.NewRecorder()
		NewClientHandler(svc).ReplaceURIs(w, withTenantAndUser(req(`{"redirect_uri":["https://app.example/cb"],"logout_uri":[]}`, testResourceUUID.String())))
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.Equal(t, map[string][]string{shared.ClientURITypeRedirect: {"https://app.example/cb"}, shared.ClientURITypeLogout: {}}, got)
		var body struct {
			Data ClientURIsResponseDTO `json:"data"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		require.Len(t, body.Data.URIs, 1)
	})
}

// uriGuardSvc builds a service whose client lookup returns c and whose URI repo
// fails the test on any write, so a refused mutation is also proven write-free.
func uriGuardSvc(t *testing.T, c *Client) ClientService {
	t.Helper()
	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectRollback()
	uriRepo := &mockClientURIRepo{
		createOrUpdateFn: func(*ClientURI) (*ClientURI, error) {
			t.Fatal("a refused URI write must not reach the repository")
			return nil, nil
		},
		deleteByUUIDAndTenantIDFn: func(string, int64) error {
			t.Fatal("a refused URI delete must not reach the repository")
			return nil
		},
		findByUUIDAndTenantIDFn: func(string, int64) (*ClientURI, error) {
			return &ClientURI{ClientID: c.ClientID, TenantID: c.TenantID}, nil
		},
	}
	clientRepo := &mockClientRepo{
		findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Client, error) { return c, nil },
	}
	return newTestClientService(gormDB, clientRepo, uriRepo, &mockIdentityProviderRepo{},
		&mockPermissionRepo{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleRepo{},
		&mockAPIRepo{}, actorUserRepo(c.TenantID), &mockTenantRepo{}, nil, nil)
}

// TEN-006: the seeded auth-console / auth-identity clients skip consent, so a
// redirect URI added to them sends a management-plane code wherever the editor
// chose. Their URIs are written only by the seeder and setup.
func TestClientService_SystemClientURIsAreReadOnly(t *testing.T) {
	ctx := context.Background()
	system := &Client{ClientID: 1, TenantID: 1, IsSystem: true, ClientType: shared.ClientTypeSPA, Name: shared.SystemClientNameAuthConsole}

	_, err := uriGuardSvc(t, system).CreateURI(ctx, uuid.New(), 1, "https://attacker.example/cb", shared.ClientURITypeRedirect, uuid.New())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "system client")

	_, err = uriGuardSvc(t, system).UpdateURI(ctx, uuid.New(), 1, uuid.New(), "https://attacker.example/cb", shared.ClientURITypeRedirect, uuid.New())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "system client")

	_, err = uriGuardSvc(t, system).DeleteURI(ctx, uuid.New(), 1, uuid.New(), uuid.New())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "system client")
}

// TEN-022 / TEN-012: origin_uri and login_uri had no runtime effect, and a
// cors_origin_uri that is not an origin never matched. All are refused on the
// service path, which gRPC reaches without the REST DTO.
func TestClientService_URIWriteValidation(t *testing.T) {
	ctx := context.Background()
	spa := &Client{ClientID: 1, TenantID: 1, ClientType: shared.ClientTypeSPA}

	for _, tc := range []struct{ uri, uriType string }{
		{"https://app.example.com", shared.ClientURITypeOrigin},
		{"https://app.example.com/login", shared.ClientURITypeLogin},
		{"https://app.example.com/callback", shared.ClientURITypeCORSOrigin},
		{"*", shared.ClientURITypeCORSOrigin},
		{"null", shared.ClientURITypeCORSOrigin},
	} {
		_, err := uriGuardSvc(t, spa).CreateURI(ctx, uuid.New(), 1, tc.uri, tc.uriType, uuid.New())
		assert.Error(t, err, "create %s %q", tc.uriType, tc.uri)
		_, err = uriGuardSvc(t, spa).UpdateURI(ctx, uuid.New(), 1, uuid.New(), tc.uri, tc.uriType, uuid.New())
		assert.Error(t, err, "update %s %q", tc.uriType, tc.uri)
	}
}

// TEN-014: the operator-typed domain alone must not make a client first-party;
// its redirect URIs decide where its tokens go.
func TestClientService_IsFirstPartyClient(t *testing.T) {
	orig := config.AppPublicHostname
	config.AppPublicHostname = "auth.example.com"
	t.Cleanup(func() { config.AppPublicHostname = orig })

	domain := "console.example.com"
	tests := []struct {
		name      string
		domain    *string
		redirects []string
		want      bool
	}{
		{"same-site domain and redirects", &domain, []string{"https://console.example.com/auth/callback"}, true},
		{"same-site domain, off-site redirect", &domain, []string{"https://console.example.com/cb", "https://partner.example/cb"}, false},
		{"same-site domain, no redirects", &domain, nil, false},
		{"no domain", nil, []string{"https://console.example.com/cb"}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := &clientService{
				clientRepo: &mockClientRepo{findByIdentifierFn: func(string) (*Client, error) {
					return &Client{ClientID: 7, TenantID: 1, Domain: tc.domain}, nil
				}},
				clientURIRepo: &mockClientURIRepo{findByClientIDAndTypeFn: func(clientID int64, uriType string, _ int64) ([]ClientURI, error) {
					require.Equal(t, int64(7), clientID)
					require.Equal(t, shared.ClientURITypeRedirect, uriType)
					out := make([]ClientURI, 0, len(tc.redirects))
					for _, u := range tc.redirects {
						out = append(out, ClientURI{URI: u, Type: uriType})
					}
					return out, nil
				}},
			}
			assert.Equal(t, tc.want, s.IsFirstPartyClient(context.Background(), "client-id"))
		})
	}
}
