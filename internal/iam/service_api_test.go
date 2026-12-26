package iam

import (
	"context"
	"errors"
	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newAPI returns a minimal API fixture.
func newAPI(id int64, name string, tenantID int64) *API {
	return &API{
		APIID:    id,
		APIUUID:  uuid.New(),
		Name:     name,
		TenantID: tenantID,
		Status:   shared.StatusActive,
	}
}

func newAPIService(apiRepo *mockAPIRepo, svcRepo *mockServiceRepo) APIService {
	return mustNewAPIService(APIServiceDeps{APIRepo: apiRepo, ServiceRepo: svcRepo})
}

// ---------------------------------------------------------------------------
// APIService.GetByUUID
// ---------------------------------------------------------------------------

func TestAPIService_GetByUUID(t *testing.T) {
	tenantID := int64(1)
	apiUUID := uuid.New()

	cases := []struct {
		name        string
		setupRepo   func(r *mockAPIRepo)
		expectError bool
		errContains string
	}{
		{
			name: "found → success",
			setupRepo: func(r *mockAPIRepo) {
				r.findByUUIDAndTenantIDFn = func(_ uuid.UUID, _ int64) (*API, error) {
					return newAPI(1, "users-api", tenantID), nil
				}
			},
		},
		{
			name: "not found → error",
			setupRepo: func(r *mockAPIRepo) {
				r.findByUUIDAndTenantIDFn = func(_ uuid.UUID, _ int64) (*API, error) {
					return nil, nil
				}
			},
			expectError: true,
			errContains: "api not found",
		},
		{
			name: "repo error → propagated",
			setupRepo: func(r *mockAPIRepo) {
				r.findByUUIDAndTenantIDFn = func(_ uuid.UUID, _ int64) (*API, error) {
					return nil, errors.New("db error")
				}
			},
			expectError: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			apiRepo := &mockAPIRepo{}
			tc.setupRepo(apiRepo)
			svc := newAPIService(apiRepo, &mockServiceRepo{})
			result, err := svc.GetByUUID(context.Background(), apiUUID, tenantID)
			if tc.expectError {
				require.Error(t, err)
				if tc.errContains != "" {
					assert.Contains(t, err.Error(), tc.errContains)
				}
			} else {
				require.NoError(t, err)
				assert.NotNil(t, result)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// APIService.Get
// ---------------------------------------------------------------------------

func TestAPIService_Get(t *testing.T) {
	t.Run("success – empty result", func(t *testing.T) {
		svc := newAPIService(&mockAPIRepo{}, &mockServiceRepo{})
		result, err := svc.Get(context.Background(), APIServiceGetFilter{TenantID: 1, Page: 1, Limit: 10})
		require.NoError(t, err)
		assert.NotNil(t, result)
		assert.Empty(t, result.Data)
	})

	t.Run("repo error → propagated", func(t *testing.T) {
		apiRepo := &mockAPIRepo{
			findPaginatedFn: func(_ APIRepositoryGetFilter) (*PaginationResult[API], error) {
				return nil, errors.New("db error")
			},
		}
		svc := newAPIService(apiRepo, &mockServiceRepo{})
		_, err := svc.Get(context.Background(), APIServiceGetFilter{TenantID: 1, Page: 1, Limit: 10})
		require.Error(t, err)
	})

	t.Run("success with service preloaded", func(t *testing.T) {
		api := newAPI(1, "users-api", 1)
		api.Service = &Service{ServiceUUID: uuid.New(), Name: "users-svc"}
		apiRepo := &mockAPIRepo{
			findPaginatedFn: func(_ APIRepositoryGetFilter) (*PaginationResult[API], error) {
				return &PaginationResult[API]{
					Data: []API{*api}, Total: 1, Page: 1, Limit: 10, TotalPages: 1,
				}, nil
			},
		}
		svc := newAPIService(apiRepo, &mockServiceRepo{})
		result, err := svc.Get(context.Background(), APIServiceGetFilter{TenantID: 1, Page: 1, Limit: 10})
		require.NoError(t, err)
		assert.Len(t, result.Data, 1)
		assert.NotNil(t, result.Data[0].Service)
		assert.Equal(t, "users-svc", result.Data[0].Service.Name)
	})
}

// ---------------------------------------------------------------------------
// APIService.GetServiceIDByUUID
// ---------------------------------------------------------------------------

func TestAPIService_GetServiceIDByUUID(t *testing.T) {
	serviceUUID := uuid.New()
	tenantID := int64(1)

	t.Run("service found → returns ID", func(t *testing.T) {
		svcRepo := &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return &Service{ServiceID: 42, TenantID: tenantID}, nil
			},
		}
		svc := newAPIService(&mockAPIRepo{}, svcRepo)
		id, err := svc.GetServiceIDByUUID(context.Background(), serviceUUID, tenantID)
		require.NoError(t, err)
		assert.Equal(t, int64(42), id)
	})

	t.Run("service not found → error", func(t *testing.T) {
		svcRepo := &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) { return nil, nil },
		}
		svc := newAPIService(&mockAPIRepo{}, svcRepo)
		_, err := svc.GetServiceIDByUUID(context.Background(), serviceUUID, tenantID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "service not found")
	})

	t.Run("repo error → not found error", func(t *testing.T) {
		svcRepo := &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return nil, errors.New("db error")
			},
		}
		svc := newAPIService(&mockAPIRepo{}, svcRepo)

		id, err := svc.GetServiceIDByUUID(context.Background(), serviceUUID, tenantID)

		require.Error(t, err)
		assert.Zero(t, id)
		assert.Contains(t, err.Error(), "service not found")
	})

	t.Run("cross-tenant service → not found", func(t *testing.T) {
		svcRepo := &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return &Service{ServiceID: 42, TenantID: 999}, nil
			},
		}
		svc := newAPIService(&mockAPIRepo{}, svcRepo)
		_, err := svc.GetServiceIDByUUID(context.Background(), serviceUUID, tenantID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "service not found")
	})
}

// ---------------------------------------------------------------------------
// APIService.Create – transactional
// ---------------------------------------------------------------------------

func TestAPIService_Create(t *testing.T) {
	tenantID := int64(1)
	serviceUUID := uuid.New().String()

	t.Run("api already exists → error", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		existing := newAPI(1, "users-api", tenantID)
		apiRepo := &mockAPIRepo{
			findByNameFn: func(_ string, _ int64) (*API, error) {
				return existing, nil // already exists
			},
		}
		rec, audit := testAudit(t)
		svc := mustNewAPIService(APIServiceDeps{Audit: rec, DB: db, APIRepo: apiRepo, ServiceRepo: &mockServiceRepo{}})
		_, err := svc.Create(context.Background(), tenantID, "users-api", "", "", shared.StatusActive, false, serviceUUID, "")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "already exists")
		assert.Empty(t, audit.entries, "a refused or failed write records no row")
		var conflict *apperror.ConflictError
		require.ErrorAs(t, err, &conflict)
		assert.Equal(t, existing.APIUUID.String(), conflict.ExistingID, "ECO-037: the colliding API is named")
	})

	t.Run("service not found → error", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svcRepo := &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) { return nil, nil },
		}
		svc := mustNewAPIService(APIServiceDeps{DB: db, APIRepo: &mockAPIRepo{}, ServiceRepo: svcRepo})
		_, err := svc.Create(context.Background(), tenantID, "users-api", "", "", shared.StatusActive, false, serviceUUID, "")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "service not found")
	})

	t.Run("GenerateIdentifier failure", func(t *testing.T) {
		orig := crypto.GenerateIdentifier
		defer func() { crypto.GenerateIdentifier = orig }()
		crypto.GenerateIdentifier = func(int) (string, error) { return "", errors.New("rand failure") }

		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svcRepo := &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return &Service{ServiceID: 1, TenantID: tenantID}, nil
			},
		}
		svc := mustNewAPIService(APIServiceDeps{DB: db, APIRepo: &mockAPIRepo{}, ServiceRepo: svcRepo})
		_, err := svc.Create(context.Background(), tenantID, "users-api", "", "", shared.StatusActive, false, serviceUUID, "")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "rand failure")
	})

	t.Run("success", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		svcRepo := &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return &Service{ServiceID: 1, TenantID: tenantID}, nil
			},
		}
		createdAPI := newAPI(1, "users-api", tenantID)
		apiRepo := &mockAPIRepo{
			findByUUIDFn: func(_ any, _ ...string) (*API, error) { return createdAPI, nil },
		}
		rec, audit := testAudit(t)
		svc := mustNewAPIService(APIServiceDeps{Audit: rec, DB: db, APIRepo: apiRepo, ServiceRepo: svcRepo})
		result, err := svc.Create(context.Background(), tenantID, "users-api", "", "", shared.StatusActive, false, serviceUUID, "")
		require.NoError(t, err)
		assert.NotNil(t, result)
		require.Len(t, audit.entries, 1)
		assert.Equal(t, "api.create", audit.entries[0].Action)
		assert.Equal(t, "api", audit.entries[0].ResourceType)
		assert.Equal(t, result.APIUUID.String(), audit.entries[0].ResourceID)
		assert.Equal(t, "success", audit.entries[0].Outcome)
		assert.Contains(t, audit.entries[0].Changes, `"after":{"api_id"`)
	})

	// ECO-017: the identifier is the audience; a chosen URI is stored as given,
	// a generated one is a URN so RFC 8707 `resource` can name it, and a
	// duplicate within the tenant is a conflict.
	t.Run("identifier: chosen, generated and duplicate", func(t *testing.T) {
		run := func(t *testing.T, identifier string, existing *API) (string, error) {
			db, mock := newMockGormDB(t)
			mock.ExpectBegin()
			if existing != nil {
				mock.ExpectRollback()
			} else {
				mock.ExpectCommit()
			}
			var stored string
			apiRepo := &mockAPIRepo{
				findByIdentifierFn: func(string) (*API, error) { return existing, nil },
				createOrUpdateFn:   func(a *API) (*API, error) { stored = a.Identifier; return a, nil },
				findByUUIDFn:       func(_ any, _ ...string) (*API, error) { return newAPI(1, "users-api", tenantID), nil },
			}
			svcRepo := &mockServiceRepo{findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return &Service{ServiceID: 1, TenantID: tenantID}, nil
			}}
			_, err := mustNewAPIService(APIServiceDeps{DB: db, APIRepo: apiRepo, ServiceRepo: svcRepo}).Create(context.Background(), tenantID, "users-api", "", "", shared.StatusActive, false, serviceUUID, identifier)
			return stored, err
		}
		got, err := run(t, "https://api.example.com", nil)
		require.NoError(t, err)
		assert.Equal(t, "https://api.example.com", got)

		got, err = run(t, "", nil)
		require.NoError(t, err)
		assert.True(t, strings.HasPrefix(got, "urn:maintainerd:api:"), got)

		// MTN-002: a live identifier in ANOTHER tenant is a conflict too, and
		// it is not named (ECO-037: no cross-tenant oracle).
		_, err = run(t, "https://api.example.com", &API{APIID: 2, TenantID: tenantID + 1, APIUUID: uuid.New()})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "identifier already exists")
		var conflict *apperror.ConflictError
		require.ErrorAs(t, err, &conflict)
		assert.Empty(t, conflict.ExistingID)

		own := uuid.New()
		_, err = run(t, "https://api.example.com", &API{APIID: 3, TenantID: tenantID, APIUUID: own})
		require.ErrorAs(t, err, &conflict)
		assert.Equal(t, own.String(), conflict.ExistingID, "the caller's own tenant's API is named")
	})
}

func TestValidateAPIIdentifier(t *testing.T) {
	for _, ok := range []string{"", "https://api.example.com", "https://api.example.com/v1", "urn:example:orders"} {
		assert.NoError(t, validateAPIIdentifier(ok), ok)
	}
	for _, bad := range []string{"api-abc", "http://api.example.com", "https://api.example.com#x", "https://", "urn:", " https://a.example"} {
		assert.Error(t, validateAPIIdentifier(bad), bad)
	}
}

// ---------------------------------------------------------------------------
// APIService.DeleteByUUID
// ---------------------------------------------------------------------------

func TestAPIService_DeleteByUUID(t *testing.T) {
	tenantID := int64(1)
	apiUUID := uuid.New()

	cases := []struct {
		name        string
		apiRepo     *mockAPIRepo
		expectError bool
		errContains string
	}{
		{
			name: "repo error → propagated",
			apiRepo: &mockAPIRepo{
				findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*API, error) {
					return nil, errors.New("db error")
				},
			},
			expectError: true,
			errContains: "db error",
		},
		{
			name: "not found → error",
			apiRepo: &mockAPIRepo{
				findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*API, error) { return nil, nil },
			},
			expectError: true,
			errContains: "api not found",
		},
		{
			name: "system api → cannot delete",
			apiRepo: &mockAPIRepo{
				findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*API, error) {
					a := newAPI(1, "system-api", tenantID)
					a.IsSystem = true
					return a, nil
				},
			},
			expectError: true,
			errContains: "system API",
		},
		{
			name: "success",
			apiRepo: &mockAPIRepo{
				findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*API, error) {
					return newAPI(1, "users-api", tenantID), nil
				},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// DeleteByUUID now wraps the delete + event emission in a transaction.
			db, mock := newMockGormDB(t)
			if !tc.expectError {
				mock.ExpectBegin()
				// Deleting an API cascades to its permissions: the FK carries ON
				// DELETE CASCADE but the API is soft-deleted, so the FK never fires.
				expectAnyUpdate(mock, "permissions").WillReturnResult(sqlmock.NewResult(0, 2))
				mock.ExpectCommit()
			}
			svc := mustNewAPIService(APIServiceDeps{DB: db, APIRepo: tc.apiRepo, ServiceRepo: &mockServiceRepo{}})
			result, err := svc.DeleteByUUID(context.Background(), apiUUID, tenantID)
			if tc.expectError {
				require.Error(t, err)
				if tc.errContains != "" {
					assert.Contains(t, err.Error(), tc.errContains)
				}
			} else {
				require.NoError(t, err)
				assert.NotNil(t, result)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// APIService.DeleteByUUID – service tenant validation
// ---------------------------------------------------------------------------

func TestAPIService_DeleteByUUID_ServiceTenantValidation(t *testing.T) {
	tenantID := int64(1)
	apiUUID := uuid.New()

	t.Run("service belongs to tenant → success", func(t *testing.T) {
		apiRepo := &mockAPIRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*API, error) {
				a := newAPI(1, "my-api", tenantID)
				a.ServiceID = 10
				return a, nil
			},
		}
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		// The API delete cascades to its permissions before deleting the API.
		expectAnyUpdate(mock, "permissions").WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()
		svc := mustNewAPIService(APIServiceDeps{DB: db, APIRepo: apiRepo, ServiceRepo: &mockServiceRepo{}})
		result, err := svc.DeleteByUUID(context.Background(), apiUUID, tenantID)
		require.NoError(t, err)
		assert.NotNil(t, result)
	})

	t.Run("delete error → propagated", func(t *testing.T) {
		apiRepo := &mockAPIRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*API, error) {
				return newAPI(1, "my-api", tenantID), nil
			},
			deleteByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) error {
				return errors.New("delete failed")
			},
		}
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		// The API delete cascades to its permissions before deleting the API.
		expectAnyUpdate(mock, "permissions").WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectRollback()
		svc := mustNewAPIService(APIServiceDeps{DB: db, APIRepo: apiRepo, ServiceRepo: &mockServiceRepo{}})
		_, err := svc.DeleteByUUID(context.Background(), apiUUID, tenantID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "delete failed")
	})
}

// ---------------------------------------------------------------------------
// APIService.Update – transactional
// ---------------------------------------------------------------------------

func TestAPIService_Update(t *testing.T) {
	tenantID := int64(1)
	apiUUID := uuid.New()
	serviceUUID := uuid.New().String()

	t.Run("api not found → error", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		apiRepo := &mockAPIRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*API, error) { return nil, nil },
		}
		svc := mustNewAPIService(APIServiceDeps{DB: db, APIRepo: apiRepo, ServiceRepo: &mockServiceRepo{}})
		_, err := svc.Update(context.Background(), apiUUID, tenantID, "n", "d", "desc", "active", serviceUUID, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("api repo error → propagated", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		apiRepo := &mockAPIRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*API, error) {
				return nil, errors.New("db error")
			},
		}
		svc := mustNewAPIService(APIServiceDeps{DB: db, APIRepo: apiRepo, ServiceRepo: &mockServiceRepo{}})
		_, err := svc.Update(context.Background(), apiUUID, tenantID, "n", "d", "desc", "active", serviceUUID, nil)
		require.Error(t, err)
	})

	t.Run("system api → cannot update", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		api := newAPI(1, "sys", tenantID)
		api.IsSystem = true
		apiRepo := &mockAPIRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*API, error) { return api, nil },
		}
		svc := mustNewAPIService(APIServiceDeps{DB: db, APIRepo: apiRepo, ServiceRepo: &mockServiceRepo{}})
		_, err := svc.Update(context.Background(), apiUUID, tenantID, "n", "d", "desc", "active", serviceUUID, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "system API")
	})

	t.Run("invalid service UUID → error", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		apiRepo := &mockAPIRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*API, error) {
				return newAPI(1, "old", tenantID), nil
			},
		}
		svc := mustNewAPIService(APIServiceDeps{DB: db, APIRepo: apiRepo, ServiceRepo: &mockServiceRepo{}})
		_, err := svc.Update(context.Background(), apiUUID, tenantID, "n", "d", "desc", "active", "bad-uuid", nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid service UUID")
	})

	t.Run("service not found → error", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		apiRepo := &mockAPIRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*API, error) {
				return newAPI(1, "old", tenantID), nil
			},
		}
		svcRepo := &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) { return nil, nil },
		}
		svc := mustNewAPIService(APIServiceDeps{DB: db, APIRepo: apiRepo, ServiceRepo: svcRepo})
		_, err := svc.Update(context.Background(), apiUUID, tenantID, "n", "d", "desc", "active", serviceUUID, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "service not found")
	})

	t.Run("new service NOT linked to tenant → access denied", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		apiRepo := &mockAPIRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*API, error) {
				return newAPI(1, "old", tenantID), nil
			},
		}
		svcRepo := &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				// TenantID=0 != tenantID=1 → access denied
				return &Service{ServiceID: 5}, nil
			},
		}
		svc := mustNewAPIService(APIServiceDeps{DB: db, APIRepo: apiRepo, ServiceRepo: svcRepo})
		_, err := svc.Update(context.Background(), apiUUID, tenantID, "n", "d", "desc", "active", serviceUUID, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "service not found")
	})

	t.Run("name conflict → error", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		apiRepo := &mockAPIRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*API, error) {
				return newAPI(1, "old-name", tenantID), nil
			},
			findByNameFn: func(_ string, _ int64) (*API, error) {
				other := newAPI(2, "new-name", tenantID)
				return other, nil
			},
		}
		svcRepo := &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return &Service{ServiceID: 5, TenantID: tenantID}, nil
			},
		}
		svc := mustNewAPIService(APIServiceDeps{DB: db, APIRepo: apiRepo, ServiceRepo: svcRepo})
		_, err := svc.Update(context.Background(), apiUUID, tenantID, "new-name", "d", "desc", "active", serviceUUID, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "already exists")
	})

	t.Run("update error → propagated", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		apiRepo := &mockAPIRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*API, error) {
				return newAPI(1, "old", tenantID), nil
			},
			createOrUpdateFn: func(_ *API) (*API, error) {
				return nil, errors.New("save failed")
			},
		}
		svcRepo := &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return &Service{ServiceID: 5, TenantID: tenantID}, nil
			},
		}
		svc := mustNewAPIService(APIServiceDeps{DB: db, APIRepo: apiRepo, ServiceRepo: svcRepo})
		_, err := svc.Update(context.Background(), apiUUID, tenantID, "old", "d", "desc", "active", serviceUUID, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "save failed")
	})

	t.Run("success", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		api := newAPI(1, "old", tenantID)
		apiRepo := &mockAPIRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*API, error) { return api, nil },
		}
		svcRepo := &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return &Service{ServiceID: 5, TenantID: tenantID}, nil
			},
		}
		inv := &recordingAuthzInvalidator{}
		svc := mustNewAPIService(APIServiceDeps{DB: db, APIRepo: apiRepo, ServiceRepo: svcRepo, AuthzInvalidator: inv})
		result, err := svc.Update(context.Background(), apiUUID, tenantID, "old", "New Display", "desc", "active", serviceUUID, nil)
		require.NoError(t, err)
		assert.NotNil(t, result)
		assert.Equal(t, 1, inv.policySets, "an API edit retires the PDP policy sets its permissions feed (IAM-029)")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("the permissions-in-token switch is saved; absent leaves it unchanged (OAU-027)", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		mock.ExpectBegin()
		mock.ExpectCommit()
		api := newAPI(1, "old", tenantID)
		api.IncludePermissionsInToken = true
		var saved []bool
		apiRepo := &mockAPIRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*API, error) { return api, nil },
			createOrUpdateFn:        func(a *API) (*API, error) { saved = append(saved, a.IncludePermissionsInToken); return a, nil },
		}
		svcRepo := &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return &Service{ServiceID: 5, TenantID: tenantID}, nil
			},
		}
		svc := mustNewAPIService(APIServiceDeps{DB: db, APIRepo: apiRepo, ServiceRepo: svcRepo})
		off := false
		result, err := svc.Update(context.Background(), apiUUID, tenantID, "old", "d", "desc", "active", serviceUUID, &off)
		require.NoError(t, err)
		assert.False(t, result.IncludePermissionsInToken)
		_, err = svc.Update(context.Background(), apiUUID, tenantID, "old", "d", "desc", "active", serviceUUID, nil)
		require.NoError(t, err)
		assert.Equal(t, []bool{false, false}, saved)
	})

	// IAM-003: names are unique per service, so moving an API whose permission
	// name the target service already defines is refused.
	t.Run("moving into a service that defines a same-named permission → conflict", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		api := newAPI(1, "old", tenantID)
		api.ServiceID = 5
		var gotService int64
		apiRepo := &mockAPIRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*API, error) { return api, nil },
			countCollisionsFn:       func(_, serviceID int64) (int64, error) { gotService = serviceID; return 1, nil },
			createOrUpdateFn: func(*API) (*API, error) {
				t.Fatal("the move must not be written")
				return nil, nil
			},
		}
		svcRepo := &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return &Service{ServiceID: 9, TenantID: tenantID}, nil
			},
		}
		_, err := mustNewAPIService(APIServiceDeps{DB: db, APIRepo: apiRepo, ServiceRepo: svcRepo}).Update(context.Background(), apiUUID, tenantID, "old", "d", "desc", "active", serviceUUID, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "already defines a permission")
		assert.Equal(t, int64(9), gotService)
	})

	// Reassigning an API moved only the FK; api.Service still held the association
	// preloaded before the change, and the handler serialises it — so a successful
	// reassignment answered 200 describing the OLD service.
	t.Run("reassignment returns the new service, not the preloaded one", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		oldService := &Service{ServiceID: 5, ServiceUUID: uuid.New(), TenantID: tenantID, Name: "old-service"}
		newService := &Service{ServiceID: 9, ServiceUUID: uuid.New(), TenantID: tenantID, Name: "new-service"}
		api := newAPI(1, "old", tenantID)
		api.ServiceID = oldService.ServiceID
		api.Service = oldService
		apiRepo := &mockAPIRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*API, error) { return api, nil },
		}
		svcRepo := &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) { return newService, nil },
		}
		svc := mustNewAPIService(APIServiceDeps{DB: db, APIRepo: apiRepo, ServiceRepo: svcRepo})

		result, err := svc.Update(context.Background(), apiUUID, tenantID, "old", "New Display", "desc", "active", newService.ServiceUUID.String(), nil)

		require.NoError(t, err)
		assert.Equal(t, newService.ServiceID, api.ServiceID)
		require.NotNil(t, result.Service)
		assert.Equal(t, newService.ServiceUUID, result.Service.ServiceUUID)
		assert.Equal(t, "new-service", result.Service.Name)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("service repo authevent.FindByUUID error is not a missing service", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		apiRepo := &mockAPIRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*API, error) {
				return newAPI(1, "old", tenantID), nil
			},
		}
		svcRepo := &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return nil, errors.New("svc lookup err")
			},
		}
		svc := mustNewAPIService(APIServiceDeps{DB: db, APIRepo: apiRepo, ServiceRepo: svcRepo})
		_, err := svc.Update(context.Background(), apiUUID, tenantID, "n", "d", "desc", "active", serviceUUID, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "lookup failed")
	})

	t.Run("new service tenant-service repo error → access denied", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		apiRepo := &mockAPIRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*API, error) {
				return newAPI(1, "old", tenantID), nil
			},
		}
		svcRepo := &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				// TenantID=0 != tenantID=1 → access denied
				return &Service{ServiceID: 5}, nil
			},
		}
		svc := mustNewAPIService(APIServiceDeps{DB: db, APIRepo: apiRepo, ServiceRepo: svcRepo})
		_, err := svc.Update(context.Background(), apiUUID, tenantID, "n", "d", "desc", "active", serviceUUID, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "service not found")
	})

	t.Run("FindByName error → propagated", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		apiRepo := &mockAPIRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*API, error) {
				return newAPI(1, "old-name", tenantID), nil
			},
			findByNameFn: func(_ string, _ int64) (*API, error) {
				return nil, errors.New("name lookup err")
			},
		}
		svcRepo := &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return &Service{ServiceID: 5, TenantID: tenantID}, nil
			},
		}
		svc := mustNewAPIService(APIServiceDeps{DB: db, APIRepo: apiRepo, ServiceRepo: svcRepo})
		_, err := svc.Update(context.Background(), apiUUID, tenantID, "new-name", "d", "desc", "active", serviceUUID, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "name lookup err")
	})
}

// ---------------------------------------------------------------------------
// APIService.SetStatusByUUID – transactional
// ---------------------------------------------------------------------------

func TestAPIService_SetStatusByUUID(t *testing.T) {
	tenantID := int64(1)
	apiUUID := uuid.New()

	t.Run("api repo error → propagated", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		apiRepo := &mockAPIRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*API, error) {
				return nil, errors.New("db error")
			},
		}
		svc := mustNewAPIService(APIServiceDeps{DB: db, APIRepo: apiRepo, ServiceRepo: &mockServiceRepo{}})
		_, err := svc.SetStatusByUUID(context.Background(), apiUUID, tenantID, "inactive")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "db error")
	})

	t.Run("api not found → error", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		apiRepo := &mockAPIRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*API, error) { return nil, nil },
		}
		svc := mustNewAPIService(APIServiceDeps{DB: db, APIRepo: apiRepo, ServiceRepo: &mockServiceRepo{}})
		_, err := svc.SetStatusByUUID(context.Background(), apiUUID, tenantID, "inactive")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("system api → cannot update status", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		api := newAPI(1, "sys", tenantID)
		api.IsSystem = true
		apiRepo := &mockAPIRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*API, error) { return api, nil },
		}
		svc := mustNewAPIService(APIServiceDeps{DB: db, APIRepo: apiRepo, ServiceRepo: &mockServiceRepo{}})
		_, err := svc.SetStatusByUUID(context.Background(), apiUUID, tenantID, "inactive")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "system API")
	})

	t.Run("save error → propagated", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		apiRepo := &mockAPIRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*API, error) {
				return newAPI(1, "a", tenantID), nil
			},
			createOrUpdateFn: func(_ *API) (*API, error) { return nil, errors.New("save err") },
		}
		svc := mustNewAPIService(APIServiceDeps{DB: db, APIRepo: apiRepo, ServiceRepo: &mockServiceRepo{}})
		_, err := svc.SetStatusByUUID(context.Background(), apiUUID, tenantID, "inactive")
		require.Error(t, err)
	})

	t.Run("success", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		apiRepo := &mockAPIRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*API, error) {
				return newAPI(1, "a", tenantID), nil
			},
		}
		inv := &recordingAuthzInvalidator{}
		svc := mustNewAPIService(APIServiceDeps{DB: db, APIRepo: apiRepo, ServiceRepo: &mockServiceRepo{}, AuthzInvalidator: inv})
		result, err := svc.SetStatusByUUID(context.Background(), apiUUID, tenantID, "inactive")
		require.NoError(t, err)
		assert.NotNil(t, result)
		assert.Equal(t, 1, inv.policySets, "an API status change retires the PDP policy sets (IAM-029)")
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// ---------------------------------------------------------------------------
// APIService.Create – additional edge cases
// ---------------------------------------------------------------------------

func TestAPIService_Create_FindByNameError(t *testing.T) {
	db, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectRollback()
	apiRepo := &mockAPIRepo{
		findByNameFn: func(_ string, _ int64) (*API, error) { return nil, errors.New("name lookup err") },
	}
	svc := mustNewAPIService(APIServiceDeps{DB: db, APIRepo: apiRepo, ServiceRepo: &mockServiceRepo{}})
	_, err := svc.Create(context.Background(), 1, "api", "", "", "active", false, uuid.New().String(), "")
	require.Error(t, err)
}

func TestAPIService_Create_SaveError(t *testing.T) {
	db, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectRollback()
	apiRepo := &mockAPIRepo{
		createOrUpdateFn: func(_ *API) (*API, error) { return nil, errors.New("save err") },
	}
	svcRepo := &mockServiceRepo{
		findByUUIDFn: func(_ any, _ ...string) (*Service, error) { return &Service{ServiceID: 1, TenantID: tenantID}, nil },
	}
	svc := mustNewAPIService(APIServiceDeps{DB: db, APIRepo: apiRepo, ServiceRepo: svcRepo})
	_, err := svc.Create(context.Background(), 1, "api", "", "", "active", false, uuid.New().String(), "")
	require.Error(t, err)
}

func TestAPIService_Create_FetchAfterSaveError(t *testing.T) {
	db, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectRollback()
	apiRepo := &mockAPIRepo{
		findByUUIDFn: func(_ any, _ ...string) (*API, error) { return nil, errors.New("fetch err") },
	}
	svcRepo := &mockServiceRepo{
		findByUUIDFn: func(_ any, _ ...string) (*Service, error) { return &Service{ServiceID: 1, TenantID: tenantID}, nil },
	}
	svc := mustNewAPIService(APIServiceDeps{DB: db, APIRepo: apiRepo, ServiceRepo: svcRepo})
	_, err := svc.Create(context.Background(), 1, "api", "", "", "active", false, uuid.New().String(), "")
	require.Error(t, err)
}

// ---------------------------------------------------------------------------
// toAPIServiceDataResult – nil input
// ---------------------------------------------------------------------------

func TestToAPIServiceDataResult_Nil(t *testing.T) {
	result := toAPIServiceDataResult(nil)
	assert.Nil(t, result)
}

// The ownership chain is service → api → permission, and every level is
// SOFT-deleted, so the ON DELETE CASCADE on the FKs never fires. Without an explicit
// cascade the children survive their parent and stay attached to roles and clients — and (before the resolver fix) kept being written into access tokens.
func TestAPIService_DeleteByUUID_CascadesToPermissions(t *testing.T) {
	tenantID := int64(1)
	apiUUID := uuid.New()

	db, mock := newMockGormDB(t)
	mock.ExpectBegin()
	permissionCascade := expectAnyUpdate(mock, "permissions").WillReturnResult(sqlmock.NewResult(0, 3))
	mock.ExpectCommit()

	svc := mustNewAPIService(APIServiceDeps{
		DB: db,
		APIRepo: &mockAPIRepo{
			findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*API, error) {
				return &API{APIID: 42, APIUUID: apiUUID, TenantID: tenantID}, nil
			},
		},
		ServiceRepo: &mockServiceRepo{},
	})

	_, err := svc.DeleteByUUID(context.Background(), apiUUID, tenantID)
	require.NoError(t, err)
	// The expectation itself is the assertion: ExpectationsWereMet fails if the
	// permission cascade never ran.
	require.NoError(t, mock.ExpectationsWereMet())
	_ = permissionCascade
}
