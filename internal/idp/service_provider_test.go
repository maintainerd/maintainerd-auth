package idp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func newIDP(tenantID int64, name string) *IdentityProvider {
	return &IdentityProvider{
		IdentityProviderID:   1,
		IdentityProviderUUID: uuid.New(),
		TenantID:             tenantID,
		Name:                 name,
		DisplayName:          name,
		Provider:             "local",
		ProviderType:         "password",
		Status:               shared.StatusActive,
		Tenant:               &Tenant{TenantID: tenantID},
	}
}

func actorUserWithDefaultTenant(tenantID int64) *shared.ActorRef {
	return &shared.ActorRef{UserID: 1, TenantIDs: []int64{tenantID}}
}

// createInput / updateInput keep the positional test call sites compact while the
// service now takes input structs.
func createInput(name, display, provider, providerType string, config datatypes.JSON, status, tenantUUID string, tenantID int64, actor uuid.UUID) IdentityProviderCreateInput {
	return IdentityProviderCreateInput{
		Name: name, DisplayName: display, Provider: provider, ProviderType: providerType,
		Config: config, Status: status, TenantUUID: tenantUUID, TenantID: tenantID, ActorUserUUID: actor,
	}
}

func updateInput(id uuid.UUID, name, display, provider, providerType string, config datatypes.JSON, status string, tenantID int64, actor uuid.UUID) IdentityProviderUpdateInput {
	return IdentityProviderUpdateInput{
		IdpUUID: id, Name: name, DisplayName: display, Provider: provider, ProviderType: providerType,
		Config: config, Status: status, TenantID: tenantID, ActorUserUUID: actor,
	}
}

// ---------------------------------------------------------------------------
// IdentityProviderService.Get
// ---------------------------------------------------------------------------

func TestIdentityProviderService_Get(t *testing.T) {
	tenantID := int64(1)

	t.Run("repo error → propagated", func(t *testing.T) {
		idpRepo := &mockIdentityProviderRepo{
			findPaginatedFn: func(_ IdentityProviderRepositoryGetFilter) (*PaginationResult[IdentityProvider], error) {
				return nil, errors.New("db error")
			},
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: &mockActorReader{}})
		_, err := svc.Get(context.Background(), IdentityProviderServiceGetFilter{TenantID: tenantID, Page: 1, Limit: 10})
		require.Error(t, err)
	})

	t.Run("success → returns mapped results", func(t *testing.T) {
		idp := newIDP(tenantID, "local")
		idpRepo := &mockIdentityProviderRepo{
			findPaginatedFn: func(_ IdentityProviderRepositoryGetFilter) (*PaginationResult[IdentityProvider], error) {
				return &PaginationResult[IdentityProvider]{
					Data: []IdentityProvider{*idp}, Total: 1, Page: 1, Limit: 10, TotalPages: 1,
				}, nil
			},
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: &mockActorReader{}})
		result, err := svc.Get(context.Background(), IdentityProviderServiceGetFilter{TenantID: tenantID, Page: 1, Limit: 10})
		require.NoError(t, err)
		assert.Len(t, result.Data, 1)
		assert.Equal(t, "local", result.Data[0].Name)
	})
}

// ---------------------------------------------------------------------------
// IdentityProviderService.GetByUUID
// ---------------------------------------------------------------------------

func TestIdentityProviderService_GetByUUID(t *testing.T) {
	tenantID := int64(1)
	idpUUID := uuid.New()

	t.Run("idp not found → error", func(t *testing.T) {
		idpRepo := &mockIdentityProviderRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) { return nil, nil },
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: &mockActorReader{}})
		_, err := svc.GetByUUID(context.Background(), idpUUID, tenantID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("wrong tenant → access denied", func(t *testing.T) {
		idpRepo := &mockIdentityProviderRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) {
				return newIDP(999, "other"), nil // different tenant
			},
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: &mockActorReader{}})
		_, err := svc.GetByUUID(context.Background(), idpUUID, tenantID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("found, same tenant → success", func(t *testing.T) {
		idp := newIDP(tenantID, "local")
		idpRepo := &mockIdentityProviderRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) { return idp, nil },
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: &mockActorReader{}})
		result, err := svc.GetByUUID(context.Background(), idpUUID, tenantID)
		require.NoError(t, err)
		assert.Equal(t, "local", result.Name)
	})

	// Regression: the detail/edit read must preload BOTH child relations, or a
	// re-opened provider shows empty email domains / allowed audiences even
	// though they were saved.
	t.Run("preloads EmailDomains and AllowedAudiences", func(t *testing.T) {
		var preloads []string
		idpRepo := &mockIdentityProviderRepo{
			findByUUIDSafeFn: func(_ any, p ...string) (*IdentityProvider, error) {
				preloads = p
				return newIDP(tenantID, "local"), nil
			},
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: &mockActorReader{}})
		_, err := svc.GetByUUID(context.Background(), idpUUID, tenantID)
		require.NoError(t, err)
		assert.Contains(t, preloads, "EmailDomains")
		assert.Contains(t, preloads, "AllowedAudiences")
	})
}

// ---------------------------------------------------------------------------
// IdentityProviderService.DeleteByUUID
// ---------------------------------------------------------------------------

func TestIdentityProviderService_DeleteByUUID(t *testing.T) {
	tenantID := int64(1)
	idpUUID := uuid.New()
	actorUUID := uuid.New()

	t.Run("idp not found → error", func(t *testing.T) {
		idpRepo := &mockIdentityProviderRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) { return nil, nil },
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: &mockActorReader{}})
		_, err := svc.DeleteByUUID(context.Background(), idpUUID, tenantID, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("wrong tenant → access denied", func(t *testing.T) {
		idpRepo := &mockIdentityProviderRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) {
				return newIDP(999, "other"), nil
			},
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: &mockActorReader{}})
		_, err := svc.DeleteByUUID(context.Background(), idpUUID, tenantID, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("actor user not found → error", func(t *testing.T) {
		idpRepo := &mockIdentityProviderRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) {
				return newIDP(tenantID, "local"), nil
			},
		}
		actors := &mockActorReader{
			findActorFn: func(_ uuid.UUID) (*shared.ActorRef, error) { return nil, nil },
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: actors})
		_, err := svc.DeleteByUUID(context.Background(), idpUUID, tenantID, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "actor user not found")
	})

	t.Run("system idp → cannot delete", func(t *testing.T) {
		idp := newIDP(tenantID, "sys")
		idp.IsSystem = true
		idpRepo := &mockIdentityProviderRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) { return idp, nil },
		}
		actors := &mockActorReader{
			findActorFn: func(_ uuid.UUID) (*shared.ActorRef, error) {
				return actorUserWithDefaultTenant(tenantID), nil
			},
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: actors})
		_, err := svc.DeleteByUUID(context.Background(), idpUUID, tenantID, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "system idp")
	})

	t.Run("success → deleted clears child rows", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		// The provider's client connections are soft-deleted in the same tx, so
		// a deleted provider never shows as still connected to a client.
		mock.ExpectExec(`UPDATE client_identity_providers`).
			WithArgs(int64(1)).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()
		idp := newIDP(tenantID, "local")
		var domainsCleared, audiencesCleared bool
		idpRepo := &mockIdentityProviderRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) { return idp, nil },
		}
		emailRepo := &mockIdentityProviderEmailDomainRepo{
			replaceForProviderFn: func(_ int64, _ int64, domains []string) error {
				domainsCleared = domains == nil
				return nil
			},
		}
		audienceRepo := &mockIdentityProviderAllowedAudienceRepo{
			replaceForProviderFn: func(_ int64, _ int64, audiences []string) error {
				audiencesCleared = audiences == nil
				return nil
			},
		}
		actors := &mockActorReader{
			findActorFn: func(_ uuid.UUID) (*shared.ActorRef, error) {
				return actorUserWithDefaultTenant(tenantID), nil
			},
		}
		rec, audit := testAudit(t)
		audit.db = gormDB
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: idpRepo, EmailDomainRepo: emailRepo, AllowedAudienceRepo: audienceRepo, TenantRepo: &mockTenantRepo{}, Actors: actors, Audit: rec})
		result, err := svc.DeleteByUUID(context.Background(), idpUUID, tenantID, actorUUID)
		require.NoError(t, err)
		assert.Equal(t, "local", result.Name)
		assert.True(t, domainsCleared, "email domains should be cleared on delete")
		assert.True(t, audiencesCleared, "allowed audiences should be cleared on delete")
		require.Len(t, audit.entries, 1)
		assert.Equal(t, "identity_provider.delete", audit.entries[0].Action)
		assert.JSONEq(t, `{"before":{"id":"`+idpUUID.String()+`"}}`, audit.entries[0].Changes)
		assert.Equal(t, []bool{true}, audit.inTx, "ADR-0005: the row is written inside the delete's transaction")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("default idp → cannot delete", func(t *testing.T) {
		idp := newIDP(tenantID, "default-idp")
		idp.IsDefault = true
		idpRepo := &mockIdentityProviderRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) { return idp, nil },
		}
		actors := &mockActorReader{
			findActorFn: func(_ uuid.UUID) (*shared.ActorRef, error) {
				return actorUserWithDefaultTenant(tenantID), nil
			},
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: actors})
		_, err := svc.DeleteByUUID(context.Background(), idpUUID, tenantID, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "default idp")
	})

	t.Run("delete repo error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE client_identity_providers`).
			WithArgs(int64(1)).
			WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectRollback()
		idp := newIDP(tenantID, "local")
		idpRepo := &mockIdentityProviderRepo{
			findByUUIDFn:   func(_ any, _ ...string) (*IdentityProvider, error) { return idp, nil },
			deleteByUUIDFn: func(_ any) error { return errors.New("del err") },
		}
		actors := &mockActorReader{
			findActorFn: func(_ uuid.UUID) (*shared.ActorRef, error) {
				return actorUserWithDefaultTenant(tenantID), nil
			},
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: actors})
		_, err := svc.DeleteByUUID(context.Background(), idpUUID, tenantID, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "del err")
	})

	t.Run("ValidateTenantAccess error", func(t *testing.T) {
		idp := newIDP(tenantID, "local")
		idpRepo := &mockIdentityProviderRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) { return idp, nil },
		}
		// Non-default tenant user trying to access a different tenant
		actors := &mockActorReader{
			findActorFn: func(_ uuid.UUID) (*shared.ActorRef, error) {
				return &shared.ActorRef{UserID: 1, TenantIDs: []int64{999}}, nil
			},
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: actors})
		_, err := svc.DeleteByUUID(context.Background(), idpUUID, tenantID, actorUUID)
		require.Error(t, err)
	})
}

// ---------------------------------------------------------------------------
// IdentityProviderService.Create
// ---------------------------------------------------------------------------

func TestIdentityProviderService_Create(t *testing.T) {
	tenantID := int64(1)
	actorUUID := uuid.New()
	tenantUUID := uuid.New()
	cfg := datatypes.JSON([]byte(`{}`))

	t.Run("invalid tenant UUID", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: &mockIdentityProviderRepo{}, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: &mockActorReader{}})
		_, err := svc.Create(context.Background(), createInput("idp", "IDP", "local", "password", cfg, "active", "invalid-uuid", tenantID, actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid tenant UUID")
	})

	t.Run("system provider type is rejected (reserved for the built-in)", func(t *testing.T) {
		// The 'system' type is seeded-only; it can never be created via the API,
		// which guarantees exactly one built-in provider per tenant. The guard
		// returns before the DB transaction, so no mock expectations are needed.
		gormDB, _ := newMockGormDB(t)
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: &mockIdentityProviderRepo{}, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: &mockActorReader{}})
		_, err := svc.Create(context.Background(), createInput("maintainerd", "Built-in", shared.IDPProviderMaintainerd, shared.IDPTypeSystem, cfg, "active", tenantUUID.String(), tenantID, actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "reserved for the built-in")
	})

	// FIX C: an omitted config must be normalized to '{}' so the JSONB NOT NULL
	// column is never written as SQL NULL.
	t.Run("empty config is normalized to {} before save", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		tenant := &Tenant{TenantID: tenantID, TenantUUID: tenantUUID, IsSystem: true}
		tenantRepo := &mockTenantRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) { return tenant, nil },
		}
		actors := &mockActorReader{
			findActorFn: func(_ uuid.UUID) (*shared.ActorRef, error) {
				return actorUserWithDefaultTenant(tenantID), nil
			},
		}
		var savedConfig datatypes.JSON
		idpRepo := &mockIdentityProviderRepo{
			createOrUpdateFn: func(e *IdentityProvider) (*IdentityProvider, error) {
				savedConfig = e.Config
				return e, nil
			},
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) {
				return &IdentityProvider{Name: "idp", TenantID: tenantID, Tenant: tenant}, nil
			},
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: tenantRepo, Actors: actors})
		_, err := svc.Create(context.Background(), createInput("idp", "IDP", "local", "password", nil, "active", tenantUUID.String(), tenantID, actorUUID))
		require.NoError(t, err)
		assert.Equal(t, "{}", string(savedConfig))

		// A JSON null config ("config": null passes the inactive-provider
		// validators) is stored as '{}' too: chk_identity_providers_config_object
		// rejects a null (DAT-016).
		mock.ExpectBegin()
		mock.ExpectCommit()
		_, err = svc.Create(context.Background(), createInput("idp", "IDP", "local", "password", datatypes.JSON(`null`), "active", tenantUUID.String(), tenantID, actorUUID))
		require.NoError(t, err)
		assert.Equal(t, "{}", string(savedConfig))
	})

	t.Run("tenant not found", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		tenantRepo := &mockTenantRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) { return nil, nil },
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: &mockIdentityProviderRepo{}, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: tenantRepo, Actors: &mockActorReader{}})
		_, err := svc.Create(context.Background(), createInput("idp", "IDP", "local", "password", cfg, "active", tenantUUID.String(), tenantID, actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "tenant not found")
	})

	t.Run("tenant find error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		tenantRepo := &mockTenantRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) { return nil, errors.New("db err") },
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: &mockIdentityProviderRepo{}, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: tenantRepo, Actors: &mockActorReader{}})
		_, err := svc.Create(context.Background(), createInput("idp", "IDP", "local", "password", cfg, "active", tenantUUID.String(), tenantID, actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "lookup failed")
	})

	t.Run("tenant ownership mismatch", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		tenantRepo := &mockTenantRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) {
				return &Tenant{TenantID: 999}, nil // different from tenantID=1
			},
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: &mockIdentityProviderRepo{}, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: tenantRepo, Actors: &mockActorReader{}})
		_, err := svc.Create(context.Background(), createInput("idp", "IDP", "local", "password", cfg, "active", tenantUUID.String(), tenantID, actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("actor user not found", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		tenantRepo := &mockTenantRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) {
				return &Tenant{TenantID: tenantID, IsSystem: true}, nil
			},
		}
		actors := &mockActorReader{
			findActorFn: func(_ uuid.UUID) (*shared.ActorRef, error) { return nil, nil },
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: &mockIdentityProviderRepo{}, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: tenantRepo, Actors: actors})
		_, err := svc.Create(context.Background(), createInput("idp", "IDP", "local", "password", cfg, "active", tenantUUID.String(), tenantID, actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "actor user not found")
	})

	t.Run("ValidateTenantAccess error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		tenantRepo := &mockTenantRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) {
				return &Tenant{TenantID: tenantID, IsSystem: false}, nil
			},
		}
		actors := &mockActorReader{
			findActorFn: func(_ uuid.UUID) (*shared.ActorRef, error) {
				return &shared.ActorRef{UserID: 1, TenantIDs: []int64{999}}, nil
			},
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: &mockIdentityProviderRepo{}, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: tenantRepo, Actors: actors})
		_, err := svc.Create(context.Background(), createInput("idp", "IDP", "local", "password", cfg, "active", tenantUUID.String(), tenantID, actorUUID))
		require.Error(t, err)
	})

	t.Run("findByName error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		tenantRepo := &mockTenantRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) {
				return &Tenant{TenantID: tenantID, IsSystem: true}, nil
			},
		}
		actors := &mockActorReader{
			findActorFn: func(_ uuid.UUID) (*shared.ActorRef, error) {
				return actorUserWithDefaultTenant(tenantID), nil
			},
		}
		idpRepo := &mockIdentityProviderRepo{
			findByNameFn: func(_ string, _ int64) (*IdentityProvider, error) {
				return nil, errors.New("db err")
			},
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: tenantRepo, Actors: actors})
		_, err := svc.Create(context.Background(), createInput("idp", "IDP", "local", "password", cfg, "active", tenantUUID.String(), tenantID, actorUUID))
		require.Error(t, err)
	})

	t.Run("idp already exists", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		tenantRepo := &mockTenantRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) {
				return &Tenant{TenantID: tenantID, IsSystem: true}, nil
			},
		}
		actors := &mockActorReader{
			findActorFn: func(_ uuid.UUID) (*shared.ActorRef, error) {
				return actorUserWithDefaultTenant(tenantID), nil
			},
		}
		idpRepo := &mockIdentityProviderRepo{
			findByNameFn: func(_ string, _ int64) (*IdentityProvider, error) {
				return &IdentityProvider{Name: "idp"}, nil
			},
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: tenantRepo, Actors: actors})
		_, err := svc.Create(context.Background(), createInput("idp", "IDP", "local", "password", cfg, "active", tenantUUID.String(), tenantID, actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "already exists")
	})

	t.Run("GenerateIdentifier failure", func(t *testing.T) {
		orig := crypto.GenerateIdentifier
		defer func() { crypto.GenerateIdentifier = orig }()
		crypto.GenerateIdentifier = func(int) (string, error) { return "", errors.New("rand failure") }

		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		tenantRepo := &mockTenantRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) {
				return &Tenant{TenantID: tenantID, IsSystem: true}, nil
			},
		}
		actors := &mockActorReader{
			findActorFn: func(_ uuid.UUID) (*shared.ActorRef, error) {
				return actorUserWithDefaultTenant(tenantID), nil
			},
		}
		idpRepo := &mockIdentityProviderRepo{}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: tenantRepo, Actors: actors})
		_, err := svc.Create(context.Background(), createInput("idp", "IDP", "local", "password", cfg, "active", tenantUUID.String(), tenantID, actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "rand failure")
	})

	t.Run("createOrUpdate error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		tenantRepo := &mockTenantRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) {
				return &Tenant{TenantID: tenantID, IsSystem: true}, nil
			},
		}
		actors := &mockActorReader{
			findActorFn: func(_ uuid.UUID) (*shared.ActorRef, error) {
				return actorUserWithDefaultTenant(tenantID), nil
			},
		}
		idpRepo := &mockIdentityProviderRepo{
			createOrUpdateFn: func(_ *IdentityProvider) (*IdentityProvider, error) {
				return nil, errors.New("create err")
			},
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: tenantRepo, Actors: actors})
		_, err := svc.Create(context.Background(), createInput("idp", "IDP", "local", "password", cfg, "active", tenantUUID.String(), tenantID, actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "create err")
	})

	t.Run("client secret encryption failure", func(t *testing.T) {
		orig := crypto.EncryptAtRest
		defer func() { crypto.EncryptAtRest = orig }()
		crypto.EncryptAtRest = func(string, string) (string, error) { return "", errors.New("encrypt failure") }

		cfgWithSecret := datatypes.JSON(json.RawMessage(`{"client_secret":"secret"}`))
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		tenant := &Tenant{TenantID: tenantID, TenantUUID: tenantUUID, IsSystem: true}
		tenantRepo := &mockTenantRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) { return tenant, nil },
		}
		actors := &mockActorReader{
			findActorFn: func(_ uuid.UUID) (*shared.ActorRef, error) {
				return actorUserWithDefaultTenant(tenantID), nil
			},
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: &mockIdentityProviderRepo{}, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: tenantRepo, Actors: actors})
		in := createInput("idp", "IDP", "local", "password", cfgWithSecret, "active", tenantUUID.String(), tenantID, actorUUID)
		in.ProviderClientSecret = "secret"
		_, err := svc.Create(context.Background(), in)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "encrypt failure")
	})

	t.Run("findByUUID after create error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		tenantRepo := &mockTenantRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) {
				return &Tenant{TenantID: tenantID, IsSystem: true}, nil
			},
		}
		actors := &mockActorReader{
			findActorFn: func(_ uuid.UUID) (*shared.ActorRef, error) {
				return actorUserWithDefaultTenant(tenantID), nil
			},
		}
		idpRepo := &mockIdentityProviderRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) {
				return nil, errors.New("fetch err")
			},
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: tenantRepo, Actors: actors})
		_, err := svc.Create(context.Background(), createInput("idp", "IDP", "local", "password", cfg, "active", tenantUUID.String(), tenantID, actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "fetch err")
	})

	t.Run("success", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		tenant := &Tenant{TenantID: tenantID, TenantUUID: tenantUUID, IsSystem: true}
		tenantRepo := &mockTenantRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) { return tenant, nil },
		}
		actors := &mockActorReader{
			findActorFn: func(_ uuid.UUID) (*shared.ActorRef, error) {
				return actorUserWithDefaultTenant(tenantID), nil
			},
		}
		idpRepo := &mockIdentityProviderRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) {
				return &IdentityProvider{
					Name: "idp", DisplayName: "IDP", TenantID: tenantID,
					Tenant: tenant,
				}, nil
			},
		}
		rec, audit := testAudit(t)
		audit.db = gormDB
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: tenantRepo, Actors: actors, Audit: rec})
		res, err := svc.Create(context.Background(), createInput("idp", "IDP", "local", "password", cfg, "active", tenantUUID.String(), tenantID, actorUUID))
		require.NoError(t, err)
		assert.Equal(t, "idp", res.Name)
		assert.NotNil(t, res.Tenant)
		require.Len(t, audit.entries, 1)
		assert.Equal(t, "identity_provider.create", audit.entries[0].Action)
		assert.Contains(t, audit.entries[0].Changes, `"after":`)
		assert.Equal(t, []bool{true}, audit.inTx, "ADR-0005: the row is written inside the create's transaction")
	})
}

// ---------------------------------------------------------------------------
// IdentityProviderService.Update
// ---------------------------------------------------------------------------

func TestIdentityProviderService_Update(t *testing.T) {
	tenantID := int64(1)
	idpUUID := uuid.New()
	actorUUID := uuid.New()
	cfg := datatypes.JSON([]byte(`{}`))

	t.Run("idp not found", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		idpRepo := &mockIdentityProviderRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) { return nil, nil },
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: &mockActorReader{}})
		_, err := svc.Update(context.Background(), updateInput(idpUUID, "n", "d", "local", "password", cfg, "active", tenantID, actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("wrong tenant", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		idpRepo := &mockIdentityProviderRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) {
				return newIDP(999, "other"), nil
			},
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: &mockActorReader{}})
		_, err := svc.Update(context.Background(), updateInput(idpUUID, "n", "d", "local", "password", cfg, "active", tenantID, actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("actor user not found", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		idpRepo := &mockIdentityProviderRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) {
				return newIDP(tenantID, "local"), nil
			},
		}
		actors := &mockActorReader{
			findActorFn: func(_ uuid.UUID) (*shared.ActorRef, error) { return nil, nil },
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: actors})
		_, err := svc.Update(context.Background(), updateInput(idpUUID, "n", "d", "local", "password", cfg, "active", tenantID, actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "actor user not found")
	})

	t.Run("ValidateTenantAccess error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		idpRepo := &mockIdentityProviderRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) {
				return newIDP(tenantID, "local"), nil
			},
		}
		actors := &mockActorReader{
			findActorFn: func(_ uuid.UUID) (*shared.ActorRef, error) {
				return &shared.ActorRef{UserID: 1, TenantIDs: []int64{999}}, nil
			},
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: actors})
		_, err := svc.Update(context.Background(), updateInput(idpUUID, "n", "d", "local", "password", cfg, "active", tenantID, actorUUID))
		require.Error(t, err)
	})

	t.Run("system idp blocked", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		idp := newIDP(tenantID, "sys")
		idp.IsSystem = true
		idpRepo := &mockIdentityProviderRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) { return idp, nil },
		}
		actors := &mockActorReader{
			findActorFn: func(_ uuid.UUID) (*shared.ActorRef, error) {
				return actorUserWithDefaultTenant(tenantID), nil
			},
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: actors})
		_, err := svc.Update(context.Background(), updateInput(idpUUID, "n", "d", "local", "password", cfg, "active", tenantID, actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "system idp")
	})

	t.Run("default idp blocked", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		idp := newIDP(tenantID, "def")
		idp.IsDefault = true
		idpRepo := &mockIdentityProviderRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) { return idp, nil },
		}
		actors := &mockActorReader{
			findActorFn: func(_ uuid.UUID) (*shared.ActorRef, error) {
				return actorUserWithDefaultTenant(tenantID), nil
			},
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: actors})
		_, err := svc.Update(context.Background(), updateInput(idpUUID, "n", "d", "local", "password", cfg, "active", tenantID, actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "default idp")
	})

	t.Run("duplicate name error from findByName", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		idp := newIDP(tenantID, "old-name")
		idpRepo := &mockIdentityProviderRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) { return idp, nil },
			findByNameFn: func(_ string, _ int64) (*IdentityProvider, error) {
				return nil, errors.New("db err")
			},
		}
		actors := &mockActorReader{
			findActorFn: func(_ uuid.UUID) (*shared.ActorRef, error) {
				return actorUserWithDefaultTenant(tenantID), nil
			},
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: actors})
		_, err := svc.Update(context.Background(), updateInput(idpUUID, "new-name", "d", "local", "password", cfg, "active", tenantID, actorUUID))
		require.Error(t, err)
	})

	t.Run("duplicate name exists", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		idp := newIDP(tenantID, "old-name")
		otherUUID := uuid.New()
		idpRepo := &mockIdentityProviderRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) { return idp, nil },
			findByNameFn: func(_ string, _ int64) (*IdentityProvider, error) {
				return &IdentityProvider{IdentityProviderUUID: otherUUID}, nil
			},
		}
		actors := &mockActorReader{
			findActorFn: func(_ uuid.UUID) (*shared.ActorRef, error) {
				return actorUserWithDefaultTenant(tenantID), nil
			},
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: actors})
		_, err := svc.Update(context.Background(), updateInput(idpUUID, "new-name", "d", "local", "password", cfg, "active", tenantID, actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "already exists")
	})

	t.Run("createOrUpdate error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		idp := newIDP(tenantID, "local")
		idpRepo := &mockIdentityProviderRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) { return idp, nil },
			createOrUpdateFn: func(_ *IdentityProvider) (*IdentityProvider, error) {
				return nil, errors.New("save err")
			},
		}
		actors := &mockActorReader{
			findActorFn: func(_ uuid.UUID) (*shared.ActorRef, error) {
				return actorUserWithDefaultTenant(tenantID), nil
			},
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: actors})
		_, err := svc.Update(context.Background(), updateInput(idpUUID, "local", "d", "local", "password", cfg, "active", tenantID, actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "save err")
	})

	t.Run("success same name", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		idp := newIDP(tenantID, "local")
		idpRepo := &mockIdentityProviderRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) { return idp, nil },
		}
		actors := &mockActorReader{
			findActorFn: func(_ uuid.UUID) (*shared.ActorRef, error) {
				return actorUserWithDefaultTenant(tenantID), nil
			},
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: actors})
		res, err := svc.Update(context.Background(), updateInput(idpUUID, "local", "New Display", "local", "password", cfg, "active", tenantID, actorUUID))
		require.NoError(t, err)
		assert.Equal(t, "New Display", res.DisplayName)
	})

	t.Run("success different name no conflict", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		idp := newIDP(tenantID, "old-name")
		idpRepo := &mockIdentityProviderRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) { return idp, nil },
			findByNameFn: func(_ string, _ int64) (*IdentityProvider, error) { return nil, nil },
		}
		actors := &mockActorReader{
			findActorFn: func(_ uuid.UUID) (*shared.ActorRef, error) {
				return actorUserWithDefaultTenant(tenantID), nil
			},
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: actors})
		res, err := svc.Update(context.Background(), updateInput(idpUUID, "new-name", "d", "local", "password", cfg, "active", tenantID, actorUUID))
		require.NoError(t, err)
		assert.Equal(t, "new-name", res.Name)
	})

	// FIX C: config is JSONB NOT NULL. An omitted/empty config must be normalized to
	// '{}' before the row is saved, otherwise GORM writes SQL NULL and the update 500s.
	t.Run("empty config is normalized to {} before save", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		idp := newIDP(tenantID, "local")
		var savedConfig datatypes.JSON
		idpRepo := &mockIdentityProviderRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) { return idp, nil },
			createOrUpdateFn: func(e *IdentityProvider) (*IdentityProvider, error) {
				savedConfig = e.Config
				return e, nil
			},
		}
		actors := &mockActorReader{
			findActorFn: func(_ uuid.UUID) (*shared.ActorRef, error) {
				return actorUserWithDefaultTenant(tenantID), nil
			},
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: actors})
		// nil config in the input must not reach the DB as NULL.
		res, err := svc.Update(context.Background(), updateInput(idpUUID, "local", "d", "local", "password", nil, "active", tenantID, actorUUID))
		require.NoError(t, err)
		assert.Equal(t, "{}", string(savedConfig))
		assert.Equal(t, "local", res.Name)
	})

	t.Run("client secret encryption failure", func(t *testing.T) {
		orig := crypto.EncryptAtRest
		defer func() { crypto.EncryptAtRest = orig }()
		crypto.EncryptAtRest = func(string, string) (string, error) { return "", errors.New("encrypt failure") }

		cfgWithSecret := datatypes.JSON(json.RawMessage(`{"client_secret":"secret"}`))
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		idp := newIDP(tenantID, "local")
		idpRepo := &mockIdentityProviderRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) { return idp, nil },
		}
		actors := &mockActorReader{
			findActorFn: func(_ uuid.UUID) (*shared.ActorRef, error) {
				return actorUserWithDefaultTenant(tenantID), nil
			},
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: actors})
		in := updateInput(idpUUID, "local", "d", "local", "password", cfgWithSecret, "active", tenantID, actorUUID)
		in.ProviderClientSecret = "secret"
		_, err := svc.Update(context.Background(), in)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "encrypt failure")
	})
}

// ---------------------------------------------------------------------------
// IdentityProviderService.SetStatusByUUID
// ---------------------------------------------------------------------------

func TestIdentityProviderService_SetStatusByUUID(t *testing.T) {
	tenantID := int64(1)
	idpUUID := uuid.New()
	actorUUID := uuid.New()

	t.Run("idp not found", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		idpRepo := &mockIdentityProviderRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) { return nil, nil },
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: &mockActorReader{}})
		_, err := svc.SetStatusByUUID(context.Background(), idpUUID, "active", tenantID, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("wrong tenant", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		idpRepo := &mockIdentityProviderRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) {
				return newIDP(999, "other"), nil
			},
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: &mockActorReader{}})
		_, err := svc.SetStatusByUUID(context.Background(), idpUUID, "active", tenantID, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("actor user not found", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		idpRepo := &mockIdentityProviderRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) {
				return newIDP(tenantID, "local"), nil
			},
		}
		actors := &mockActorReader{
			findActorFn: func(_ uuid.UUID) (*shared.ActorRef, error) { return nil, nil },
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: actors})
		_, err := svc.SetStatusByUUID(context.Background(), idpUUID, "active", tenantID, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "actor user not found")
	})

	t.Run("ValidateTenantAccess error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		idpRepo := &mockIdentityProviderRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) {
				return newIDP(tenantID, "local"), nil
			},
		}
		actors := &mockActorReader{
			findActorFn: func(_ uuid.UUID) (*shared.ActorRef, error) {
				return &shared.ActorRef{UserID: 1, TenantIDs: []int64{999}}, nil
			},
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: actors})
		_, err := svc.SetStatusByUUID(context.Background(), idpUUID, "active", tenantID, actorUUID)
		require.Error(t, err)
	})

	t.Run("system idp blocked", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		idp := newIDP(tenantID, "sys")
		idp.IsSystem = true
		idpRepo := &mockIdentityProviderRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) { return idp, nil },
		}
		actors := &mockActorReader{
			findActorFn: func(_ uuid.UUID) (*shared.ActorRef, error) {
				return actorUserWithDefaultTenant(tenantID), nil
			},
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: actors})
		_, err := svc.SetStatusByUUID(context.Background(), idpUUID, "active", tenantID, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "system idp")
	})

	t.Run("default idp blocked", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		idp := newIDP(tenantID, "def")
		idp.IsDefault = true
		idpRepo := &mockIdentityProviderRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) { return idp, nil },
		}
		actors := &mockActorReader{
			findActorFn: func(_ uuid.UUID) (*shared.ActorRef, error) {
				return actorUserWithDefaultTenant(tenantID), nil
			},
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: actors})
		_, err := svc.SetStatusByUUID(context.Background(), idpUUID, "active", tenantID, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "default idp")
	})

	t.Run("createOrUpdate error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		idp := newIDP(tenantID, "local")
		idpRepo := &mockIdentityProviderRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) { return idp, nil },
			updateByIDFn: func(_, data any) (*IdentityProvider, error) {
				assert.Equal(t, map[string]any{"status": "active"}, data, "status only (DAT-013)")
				return nil, errors.New("save err")
			},
		}
		actors := &mockActorReader{
			findActorFn: func(_ uuid.UUID) (*shared.ActorRef, error) {
				return actorUserWithDefaultTenant(tenantID), nil
			},
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: actors})
		_, err := svc.SetStatusByUUID(context.Background(), idpUUID, "active", tenantID, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "save err")
	})

	t.Run("success", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		idp := newIDP(tenantID, "local")
		idpRepo := &mockIdentityProviderRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) { return idp, nil },
		}
		actors := &mockActorReader{
			findActorFn: func(_ uuid.UUID) (*shared.ActorRef, error) {
				return actorUserWithDefaultTenant(tenantID), nil
			},
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: actors})
		res, err := svc.SetStatusByUUID(context.Background(), idpUUID, "inactive", tenantID, actorUUID)
		require.NoError(t, err)
		assert.Equal(t, "local", res.Name)
	})

	// FIX B: activating a provider must re-run the structural validation the
	// create/update DTOs enforce, so a draft can't be flipped ACTIVE unconfigured.

	// draftExternal builds a stored, inactive enterprise google provider missing
	// its issuer/client_id — a draft that must NOT be activatable as-is.
	draftExternal := func() *IdentityProvider {
		idp := newIDP(tenantID, "google-draft")
		idp.Provider = shared.IDPProviderGoogle
		idp.ProviderType = shared.IDPTypeEnterprise
		idp.Status = shared.StatusInactive
		idp.Issuer = nil
		idp.ProviderClientID = nil
		idp.Config = nil
		return idp
	}

	t.Run("activate draft missing issuer/config is rejected", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		idpRepo := &mockIdentityProviderRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) { return draftExternal(), nil },
		}
		actors := &mockActorReader{
			findActorFn: func(_ uuid.UUID) (*shared.ActorRef, error) {
				return actorUserWithDefaultTenant(tenantID), nil
			},
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: actors})
		_, err := svc.SetStatusByUUID(context.Background(), idpUUID, shared.StatusActive, tenantID, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "issuer is required")
	})

	t.Run("deactivate draft is always allowed", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		idp := draftExternal()
		idp.Status = shared.StatusActive // pretend it was somehow active; deactivate it
		idpRepo := &mockIdentityProviderRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) { return idp, nil },
		}
		actors := &mockActorReader{
			findActorFn: func(_ uuid.UUID) (*shared.ActorRef, error) {
				return actorUserWithDefaultTenant(tenantID), nil
			},
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: actors})
		_, err := svc.SetStatusByUUID(context.Background(), idpUUID, shared.StatusInactive, tenantID, actorUUID)
		require.NoError(t, err)
	})

	t.Run("activate fully-configured provider succeeds", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		issuer := "https://accounts.google.com"
		clientID := "client-abc"
		idp := draftExternal()
		idp.Issuer = &issuer
		idp.ProviderClientID = &clientID
		idp.Config = datatypes.JSON(`{"scopes":["openid","email"]}`)
		idpRepo := &mockIdentityProviderRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) { return idp, nil },
		}
		actors := &mockActorReader{
			findActorFn: func(_ uuid.UUID) (*shared.ActorRef, error) {
				return actorUserWithDefaultTenant(tenantID), nil
			},
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: actors})
		_, err := svc.SetStatusByUUID(context.Background(), idpUUID, shared.StatusActive, tenantID, actorUUID)
		require.NoError(t, err)
	})
}

// ---------------------------------------------------------------------------
// toIdpServiceDataResult
// ---------------------------------------------------------------------------

func TestToIdpServiceDataResult(t *testing.T) {
	t.Run("nil input", func(t *testing.T) {
		assert.Nil(t, toIdpServiceDataResult(nil))
	})

	t.Run("with tenant", func(t *testing.T) {
		idp := &IdentityProvider{
			Name:   "idp",
			Tenant: &Tenant{TenantID: 1, Name: "t"},
		}
		res := toIdpServiceDataResult(idp)
		require.NotNil(t, res.Tenant)
		assert.Equal(t, "t", res.Tenant.Name)
	})

	t.Run("without tenant", func(t *testing.T) {
		idp := &IdentityProvider{Name: "idp"}
		res := toIdpServiceDataResult(idp)
		assert.Nil(t, res.Tenant)
	})
}

// ---------------------------------------------------------------------------
// External-active validation (gated on status=active)
// ---------------------------------------------------------------------------

func TestValidateExternalProviderColumns(t *testing.T) {
	// Drafts (inactive) are never constrained — they can be created before being
	// fully configured.
	require.NoError(t, validateExternalProviderColumns(shared.IDPProviderGoogle, shared.IDPTypeSocial, shared.StatusInactive, "", ""))
	require.NoError(t, validateExternalProviderColumns(shared.IDPProviderCognito, shared.IDPTypeEnterprise, shared.StatusInactive, "", ""))
	// System providers never need upstream creds.
	require.NoError(t, validateExternalProviderColumns(shared.IDPProviderMaintainerd, shared.IDPTypeSystem, shared.StatusActive, "", ""))
	// Active OIDC social/enterprise require both issuer and client_id.
	err := validateExternalProviderColumns(shared.IDPProviderGoogle, shared.IDPTypeSocial, shared.StatusActive, "", "client")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "issuer is required")
	err = validateExternalProviderColumns(shared.IDPProviderCognito, shared.IDPTypeEnterprise, shared.StatusActive, "https://idp", "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "client_id is required")
	// Complete active external config passes.
	require.NoError(t, validateExternalProviderColumns(shared.IDPProviderGoogle, shared.IDPTypeSocial, shared.StatusActive, "https://idp", "client"))
	// OAuth2-only providers (github/facebook/twitter) have no issuer, so an active
	// one is valid with just a client_id — but still requires that client_id.
	require.NoError(t, validateExternalProviderColumns(shared.IDPProviderGitHub, shared.IDPTypeSocial, shared.StatusActive, "", "client"))
	err = validateExternalProviderColumns(shared.IDPProviderGitHub, shared.IDPTypeSocial, shared.StatusActive, "", "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "client_id is required")
}

func TestIdentityProviderService_Create_ExternalActiveRejected(t *testing.T) {
	tenantID := int64(1)
	actorUUID := uuid.New()
	tenantUUID := uuid.New()
	cfg := datatypes.JSON([]byte(`{}`))
	// nil db is safe: the guard runs before any transaction.
	svc := newTestIDPService(t, IdentityProviderServiceDeps{IdpRepo: &mockIdentityProviderRepo{}, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: &mockActorReader{}})

	in := createInput("g", "Google Display", shared.IDPProviderGoogle, shared.IDPTypeSocial, cfg, shared.StatusActive, tenantUUID.String(), tenantID, actorUUID)
	in.ProviderClientID = "client-1" // issuer still missing
	_, err := svc.Create(context.Background(), in)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "issuer is required")
}

// ---------------------------------------------------------------------------
// Secret never appears in read/list responses (column-level omit)
// ---------------------------------------------------------------------------

func TestIdpResult_NeverExposesSecret(t *testing.T) {
	issuer := "https://idp.example.com"
	clientID := "client-1"
	enc := "ENCRYPTED_SECRET_VALUE"
	idp := &IdentityProvider{
		Name:                          "google",
		Issuer:                        &issuer,
		ProviderClientID:              &clientID,
		ProviderClientSecretEncrypted: &enc,
		AllowJITProvisioning:          true,
		Config:                        datatypes.JSON([]byte(`{"scopes":["openid"]}`)),
		EmailDomains: []IdentityProviderEmailDomain{
			{Domain: "example.com"},
			{Domain: "foo.com"},
		},
	}

	res := toIdpServiceDataResult(idp)
	require.NotNil(t, res)
	assert.Equal(t, issuer, res.Issuer)
	assert.Equal(t, clientID, res.ProviderClientID)
	assert.True(t, res.AllowJITProvisioning)
	assert.ElementsMatch(t, []string{"example.com", "foo.com"}, res.EmailDomains)

	// The detail DTO is exactly what GET returns; it must never carry the secret.
	detail := toIdpDetailResponseDTO(*res)
	raw, err := json.Marshal(detail)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), enc)
	assert.NotContains(t, string(raw), "client_secret")
	assert.NotContains(t, string(raw), "client_secret_encrypted")
}

// ---------------------------------------------------------------------------
// Email-domain membership is replaced transactionally on create
// ---------------------------------------------------------------------------

func TestIdentityProviderService_Create_ReplacesEmailDomains(t *testing.T) {
	tenantID := int64(1)
	actorUUID := uuid.New()
	tenantUUID := uuid.New()
	cfg := datatypes.JSON([]byte(`{}`))

	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectCommit()
	tenant := &Tenant{TenantID: tenantID, TenantUUID: tenantUUID, IsSystem: true}
	tenantRepo := &mockTenantRepo{findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) { return tenant, nil }}
	actors := &mockActorReader{findActorFn: func(_ uuid.UUID) (*shared.ActorRef, error) {
		return actorUserWithDefaultTenant(tenantID), nil
	}}
	idpRepo := &mockIdentityProviderRepo{
		findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) {
			return &IdentityProvider{Name: "idp", TenantID: tenantID, Tenant: tenant}, nil
		},
	}
	var captured []string
	emailRepo := &mockIdentityProviderEmailDomainRepo{
		replaceForProviderFn: func(_ int64, _ int64, domains []string) error {
			captured = domains
			return nil
		},
	}
	svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: idpRepo, EmailDomainRepo: emailRepo, TenantRepo: tenantRepo, Actors: actors})
	in := createInput("idp", "IDP", "local", "password", cfg, "active", tenantUUID.String(), tenantID, actorUUID)
	in.Issuer = "https://idp.example.com"
	in.ProviderClientID = "client-1"
	in.EmailDomains = []string{"example.com", "foo.com"}
	_, err := svc.Create(context.Background(), in)
	require.NoError(t, err)
	assert.Equal(t, []string{"example.com", "foo.com"}, captured)
}

func TestIdentityProviderService_Create_EmailDomainReplaceError(t *testing.T) {
	tenantID := int64(1)
	actorUUID := uuid.New()
	tenantUUID := uuid.New()
	cfg := datatypes.JSON([]byte(`{}`))

	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectRollback()
	tenant := &Tenant{TenantID: tenantID, TenantUUID: tenantUUID, IsSystem: true}
	tenantRepo := &mockTenantRepo{findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) { return tenant, nil }}
	actors := &mockActorReader{findActorFn: func(_ uuid.UUID) (*shared.ActorRef, error) {
		return actorUserWithDefaultTenant(tenantID), nil
	}}
	emailRepo := &mockIdentityProviderEmailDomainRepo{
		replaceForProviderFn: func(_ int64, _ int64, _ []string) error {
			return errors.New("domain err")
		},
	}
	svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: &mockIdentityProviderRepo{}, EmailDomainRepo: emailRepo, TenantRepo: tenantRepo, Actors: actors})
	in := createInput("idp", "IDP", "local", "password", cfg, "active", tenantUUID.String(), tenantID, actorUUID)
	in.EmailDomains = []string{"example.com"}
	_, err := svc.Create(context.Background(), in)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "domain err")
}

// ARC-002: the service records its own audit rows, whatever the transport, and
// the update row never carries the write-only client secret.
func TestIdentityProviderService_RecordsAudit(t *testing.T) {
	idpUUID := uuid.New()
	actorUUID := uuid.New()
	cfg := datatypes.JSON([]byte(`{}`))
	const secret = "super-secret-value"
	newSvc := func(t *testing.T, mockErr error) (IdentityProviderService, *captureAuditLogger) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		if mockErr != nil {
			mock.ExpectRollback()
		} else {
			mock.ExpectCommit()
		}
		idp := newIDP(tenantID, "local")
		idpRepo := &mockIdentityProviderRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) { return idp, nil },
			updateByIDFn: func(_ any, _ any) (*IdentityProvider, error) { return idp, mockErr },
		}
		actors := &mockActorReader{
			findActorFn: func(_ uuid.UUID) (*shared.ActorRef, error) {
				return actorUserWithDefaultTenant(tenantID), nil
			},
		}
		rec, audit := testAudit(t)
		audit.db = gormDB
		return newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: actors, Audit: rec}), audit
	}

	t.Run("update records the after-state without the secret", func(t *testing.T) {
		svc, audit := newSvc(t, nil)
		in := updateInput(idpUUID, "local", "New Display", "local", "password", cfg, "active", tenantID, actorUUID)
		in.ProviderClientSecret = secret
		_, err := svc.Update(context.Background(), in)
		require.NoError(t, err)
		require.Len(t, audit.entries, 1)
		e := audit.entries[0]
		assert.Equal(t, "identity_provider.update", e.Action)
		assert.Equal(t, "identity_provider", e.ResourceType)
		assert.Equal(t, tenantID, e.TenantID)
		assert.Equal(t, idpUUID.String(), e.ResourceID)
		assert.Equal(t, "success", e.Outcome)
		assert.Contains(t, e.Changes, `"after":`)
		assert.Contains(t, e.Changes, "New Display")
		assert.NotContains(t, e.Changes, secret)
		assert.Equal(t, []bool{true}, audit.inTx, "ADR-0005: the row is written inside the update's transaction")
	})

	t.Run("set status records the new status", func(t *testing.T) {
		svc, audit := newSvc(t, nil)
		_, err := svc.SetStatusByUUID(context.Background(), idpUUID, "inactive", tenantID, actorUUID)
		require.NoError(t, err)
		require.Len(t, audit.entries, 1)
		assert.Equal(t, "identity_provider.set_status", audit.entries[0].Action)
		assert.JSONEq(t, `{"before":{"status":"active"},"after":{"status":"inactive"}}`, audit.entries[0].Changes)
		assert.Equal(t, []bool{true}, audit.inTx, "ADR-0005: the row is written inside the status change's transaction")
	})

	t.Run("a failed write records nothing, as before", func(t *testing.T) {
		svc, audit := newSvc(t, errors.New("db down"))
		_, err := svc.SetStatusByUUID(context.Background(), idpUUID, "inactive", tenantID, actorUUID)
		require.Error(t, err)
		assert.Empty(t, audit.entries)
	})
}

func TestNewIdentityProviderService_RequiresAnAuditRecorder(t *testing.T) {
	_, err := NewIdentityProviderService(IdentityProviderServiceDeps{})
	require.Error(t, err)
}

func TestIdentityProviderService_CountByStatus_AsksTheRepository(t *testing.T) {
	repo := &mockIdentityProviderRepo{countByStatusFn: func(tenantID int64, status string) (int64, error) {
		assert.Equal(t, int64(9), tenantID)
		assert.Equal(t, "active", status)
		return 4, nil
	}}
	n, err := (&identityProviderService{idpRepo: repo}).CountByStatus(context.Background(), 9, "active")
	require.NoError(t, err)
	assert.Equal(t, int64(4), n)
}

func TestDuplicateProviderConflict(t *testing.T) {
	duplicate := func(constraint string) error {
		return fmt.Errorf("%w: %w", gorm.ErrDuplicatedKey, &pgconn.PgError{Code: "23505", ConstraintName: constraint})
	}

	t.Run("a duplicate issuer is a conflict that names the issuer", func(t *testing.T) {
		err := duplicateProviderConflict(duplicate(uqProviderIssuer), "okta")
		var conflict *apperror.ConflictError
		require.ErrorAs(t, err, &conflict)
		assert.Contains(t, conflict.Reason, "issuer")
	})

	t.Run("a duplicate name raced past the pre-check keeps the name message", func(t *testing.T) {
		err := duplicateProviderConflict(duplicate(uqProviderTenantName), "okta")
		var conflict *apperror.ConflictError
		require.ErrorAs(t, err, &conflict)
		assert.Equal(t, "an identity provider named okta already exists", conflict.Reason)
	})

	t.Run("another constraint and other errors pass through", func(t *testing.T) {
		other := duplicate("uq_identity_providers_identifier")
		assert.Equal(t, other, duplicateProviderConflict(other, "okta"))
		plain := errors.New("boom")
		assert.Equal(t, plain, duplicateProviderConflict(plain, "okta"))
		bare := gorm.ErrDuplicatedKey
		assert.Equal(t, bare, duplicateProviderConflict(bare, "okta"))
	})
}

func TestIdentityProviderService_SaveDuplicateIssuer(t *testing.T) {
	tenantID := int64(1)
	actorUUID := uuid.New()
	tenantUUID := uuid.New()
	idpUUID := uuid.New()
	cfg := datatypes.JSON([]byte(`{}`))
	duplicateIssuer := func(_ *IdentityProvider) (*IdentityProvider, error) {
		return nil, fmt.Errorf("%w: %w", gorm.ErrDuplicatedKey, &pgconn.PgError{Code: "23505", ConstraintName: uqProviderIssuer})
	}
	actors := &mockActorReader{
		findActorFn: func(_ uuid.UUID) (*shared.ActorRef, error) { return actorUserWithDefaultTenant(tenantID), nil },
	}

	t.Run("create answers a 409 about the issuer", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		tenantRepo := &mockTenantRepo{findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) { return &Tenant{TenantID: tenantID, IsSystem: true}, nil }}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: &mockIdentityProviderRepo{createOrUpdateFn: duplicateIssuer}, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: tenantRepo, Actors: actors})
		_, err := svc.Create(context.Background(), createInput("idp", "IDP", "local", "password", cfg, "active", tenantUUID.String(), tenantID, actorUUID))
		var conflict *apperror.ConflictError
		require.ErrorAs(t, err, &conflict)
		assert.Contains(t, conflict.Reason, "issuer")
	})

	t.Run("update answers a 409 about the issuer", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		idp := newIDP(tenantID, "local")
		idpRepo := &mockIdentityProviderRepo{
			findByUUIDFn:     func(_ any, _ ...string) (*IdentityProvider, error) { return idp, nil },
			createOrUpdateFn: duplicateIssuer,
		}
		svc := newTestIDPService(t, IdentityProviderServiceDeps{DB: gormDB, IdpRepo: idpRepo, EmailDomainRepo: &mockIdentityProviderEmailDomainRepo{}, TenantRepo: &mockTenantRepo{}, Actors: actors})
		_, err := svc.Update(context.Background(), updateInput(idpUUID, "local", "d", "local", "password", cfg, "active", tenantID, actorUUID))
		var conflict *apperror.ConflictError
		require.ErrorAs(t, err, &conflict)
		assert.Contains(t, conflict.Reason, "issuer")
	})
}
