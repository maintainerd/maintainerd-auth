package tenant

import (
	"context"
	"errors"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newTenant returns a minimal Tenant fixture for tests.
func newTenant(id int64, name string) *Tenant {
	return &Tenant{
		TenantID:   id,
		TenantUUID: uuid.New(),
		Name:       name,
		Status:     shared.StatusActive,
	}
}

// ---------------------------------------------------------------------------
// TenantService.GetByUUID
// ---------------------------------------------------------------------------

func TestTenantService_GetByUUID(t *testing.T) {
	cases := []struct {
		name        string
		setupRepo   func(r *mockTenantRepo)
		expectError bool
	}{
		{
			name: "found → success",
			setupRepo: func(r *mockTenantRepo) {
				r.findByUUIDFn = func(_ any, _ ...string) (*Tenant, error) {
					return newTenant(1, "acme"), nil
				}
			},
		},
		{
			name: "not found → error",
			setupRepo: func(r *mockTenantRepo) {
				r.findByUUIDFn = func(_ any, _ ...string) (*Tenant, error) {
					return nil, nil
				}
			},
			expectError: true,
		},
		{
			name: "repo error → error",
			setupRepo: func(r *mockTenantRepo) {
				r.findByUUIDFn = func(_ any, _ ...string) (*Tenant, error) {
					return nil, errors.New("db error")
				}
			},
			expectError: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockTenantRepo{}
			tc.setupRepo(repo)
			svc := newTestTenantService(t, TenantServiceDeps{
				TenantRepo: repo,
			})
			result, err := svc.GetByUUID(context.Background(), uuid.New())
			if tc.expectError {
				require.Error(t, err)
				assert.Nil(t, result)
			} else {
				require.NoError(t, err)
				assert.NotNil(t, result)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// TenantService.GetSystem
// ---------------------------------------------------------------------------

func TestTenantService_GetSystem(t *testing.T) {
	cases := []struct {
		name        string
		setupRepo   func(r *mockTenantRepo)
		expectError bool
	}{
		{
			name: "found → success",
			setupRepo: func(r *mockTenantRepo) {
				r.findSystemFn = func() (*Tenant, error) {
					t := newTenant(1, "system")
					t.IsSystem = true
					return t, nil
				}
			},
		},
		{
			name: "not found → error",
			setupRepo: func(r *mockTenantRepo) {
				r.findSystemFn = func() (*Tenant, error) { return nil, nil }
			},
			expectError: true,
		},
		{
			name: "repo error → error",
			setupRepo: func(r *mockTenantRepo) {
				r.findSystemFn = func() (*Tenant, error) { return nil, errors.New("db error") }
			},
			expectError: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockTenantRepo{}
			tc.setupRepo(repo)
			svc := newTestTenantService(t, TenantServiceDeps{
				TenantRepo: repo,
			})
			result, err := svc.GetSystem(context.Background())
			if tc.expectError {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				assert.NotNil(t, result)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// TenantService.GetByName
// ---------------------------------------------------------------------------

func TestTenantService_GetByName(t *testing.T) {
	cases := []struct {
		name        string
		tenantName  string
		setupRepo   func(r *mockTenantRepo)
		expectError bool
	}{
		{
			name:       "found → success",
			tenantName: "acme-corp",
			setupRepo: func(r *mockTenantRepo) {
				r.findByNameFn = func(id string) (*Tenant, error) {
					return newTenant(1, "Acme"), nil
				}
			},
		},
		{
			name:       "not found → error",
			tenantName: "unknown",
			setupRepo: func(r *mockTenantRepo) {
				r.findByNameFn = func(id string) (*Tenant, error) { return nil, nil }
			},
			expectError: true,
		},
		{
			name:       "repo error → error",
			tenantName: "acme-corp",
			setupRepo: func(r *mockTenantRepo) {
				r.findByNameFn = func(id string) (*Tenant, error) { return nil, errors.New("db error") }
			},
			expectError: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockTenantRepo{}
			tc.setupRepo(repo)
			svc := newTestTenantService(t, TenantServiceDeps{
				TenantRepo: repo,
			})
			result, err := svc.GetByName(context.Background(), tc.tenantName)
			if tc.expectError {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				assert.NotNil(t, result)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// TenantService.Get (paginated)
// ---------------------------------------------------------------------------

func TestTenantService_Get(t *testing.T) {
	t.Run("success – empty result", func(t *testing.T) {
		repo := &mockTenantRepo{}
		svc := newTestTenantService(t, TenantServiceDeps{
			TenantRepo: repo,
		})
		result, err := svc.Get(context.Background(), TenantServiceGetFilter{Page: 1, Limit: 10})
		require.NoError(t, err)
		assert.NotNil(t, result)
		assert.Empty(t, result.Data)
	})

	t.Run("repo error – propagated", func(t *testing.T) {
		repo := &mockTenantRepo{
			findPaginatedFn: func(_ TenantRepositoryGetFilter) (*PaginationResult[Tenant], error) {
				return nil, errors.New("db error")
			},
		}
		svc := newTestTenantService(t, TenantServiceDeps{
			TenantRepo: repo,
		})
		result, err := svc.Get(context.Background(), TenantServiceGetFilter{Page: 1, Limit: 10})
		require.Error(t, err)
		assert.Nil(t, result)
	})
}

// ---------------------------------------------------------------------------
// TenantService.DeleteByUUID
// ---------------------------------------------------------------------------

func TestTenantService_DeleteByUUID(t *testing.T) {
	tenantUUID := uuid.New()

	// cascadeCount is the number of SQL statements the cascade loop executes
	// (30 models, each generating one UPDATE or DELETE via GORM).
	const cascadeCount = 30

	cases := []struct {
		name        string
		setupRepo   func(r *mockTenantRepo)
		setupSQL    func(mock sqlmock.Sqlmock)
		expectError bool
		errContains string
	}{
		{
			name: "not found → error",
			setupRepo: func(r *mockTenantRepo) {
				r.findByUUIDFn = func(_ any, _ ...string) (*Tenant, error) { return nil, nil }
			},
			setupSQL: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectRollback()
			},
			expectError: true,
			errContains: "not found",
		},
		{
			name: "system tenant → error",
			setupRepo: func(r *mockTenantRepo) {
				r.findByUUIDFn = func(_ any, _ ...string) (*Tenant, error) {
					t := newTenant(1, "system")
					t.IsSystem = true
					return t, nil
				}
			},
			setupSQL: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectRollback()
			},
			expectError: true,
			errContains: "system tenant",
		},
		{
			name: "success",
			setupRepo: func(r *mockTenantRepo) {
				r.findByUUIDFn = func(_ any, _ ...string) (*Tenant, error) {
					return newTenant(1, "acme"), nil
				}
			},
			setupSQL: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				// MTN-008: every account of the tenant ends at deletion, not at
				// the purge: users inactive, sessions and refresh tokens revoked.
				mock.ExpectExec(`UPDATE users SET status = \$1 WHERE tenant_id = \$2`).WithArgs("inactive", int64(1), "inactive").WillReturnResult(sqlmock.NewResult(0, 3))
				mock.ExpectExec(`UPDATE user_sessions SET revoked_at`).WillReturnResult(sqlmock.NewResult(0, 2))
				mock.ExpectExec(`UPDATE oauth_refresh_tokens SET is_revoked`).WillReturnResult(sqlmock.NewResult(0, 1))
				for i := 0; i < cascadeCount; i++ {
					mock.ExpectExec(".*").WillReturnResult(sqlmock.NewResult(0, 0))
				}
				mock.ExpectCommit()
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock := newMockGormDB(t)
			tc.setupSQL(mock)
			repo := &mockTenantRepo{db: db}
			tc.setupRepo(repo)
			svc := newTestTenantService(t, TenantServiceDeps{
				TenantRepo: repo,
				UOW:        NewGormUnitOfWork(db, repo, &mockTenantMemberRepo{}, testCascadeModels()),
			})
			result, err := svc.DeleteByUUID(context.Background(), tenantUUID, 99)
			if tc.expectError {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.errContains)
			} else {
				require.NoError(t, err)
				assert.NotNil(t, result)
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// ---------------------------------------------------------------------------
// TenantService.SetStatusByUUID
// ---------------------------------------------------------------------------

func TestTenantService_SetStatusByUUID(t *testing.T) {
	tenantUUID := uuid.New()

	cases := []struct {
		name        string
		setupRepo   func(r *mockTenantRepo)
		expectError bool
	}{
		{
			name: "tenant not found → error",
			setupRepo: func(r *mockTenantRepo) {
				r.findByUUIDFn = func(_ any, _ ...string) (*Tenant, error) { return nil, nil }
			},
			expectError: true,
		},
		{
			name: "repo error → error",
			setupRepo: func(r *mockTenantRepo) {
				r.findByUUIDFn = func(_ any, _ ...string) (*Tenant, error) {
					return nil, errors.New("db error")
				}
			},
			expectError: true,
		},
		{
			name: "success",
			setupRepo: func(r *mockTenantRepo) {
				tenant := newTenant(1, "acme")
				calls := 0
				r.findByUUIDFn = func(_ any, _ ...string) (*Tenant, error) {
					calls++
					return tenant, nil
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockTenantRepo{}
			tc.setupRepo(repo)
			svc := newTestTenantService(t, TenantServiceDeps{
				TenantRepo: repo,
			})
			result, err := svc.SetStatusByUUID(context.Background(), tenantUUID, shared.StatusActive)
			if tc.expectError {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				assert.NotNil(t, result)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// TenantService.SetStatusByUUID – additional branches
// ---------------------------------------------------------------------------

// TEN-010: suspending a tenant ends its sessions and OAuth refresh tokens in
// the same transaction; reactivating revokes nothing.
func TestTenantService_SetStatusByUUID_RevokesSessionsOnSuspend(t *testing.T) {
	repo := &mockTenantRepo{findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) { return newTenant(7, "acme"), nil }}

	db, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE user_sessions SET revoked_at = now\(\), revoked_reason = \$1 WHERE tenant_id = \$2 AND revoked_at IS NULL`).
		WithArgs(shared.SessionRevokeAdmin, int64(7)).WillReturnResult(sqlmock.NewResult(0, 3))
	mock.ExpectExec(`UPDATE oauth_refresh_tokens SET is_revoked = TRUE, revoked_at = now\(\) WHERE tenant_id = \$1 AND is_revoked = FALSE`).
		WithArgs(int64(7)).WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()
	svc := newTestTenantService(t, TenantServiceDeps{
		TenantRepo: repo,
		UOW:        NewGormUnitOfWork(db, repo, &mockTenantMemberRepo{}, testCascadeModels()),
	})
	_, err := svc.SetStatusByUUID(context.Background(), uuid.New(), "suspended")
	require.NoError(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())

	db, mock = newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectCommit()
	svc = newTestTenantService(t, TenantServiceDeps{
		TenantRepo: repo,
		UOW:        NewGormUnitOfWork(db, repo, &mockTenantMemberRepo{}, testCascadeModels()),
	})
	_, err = svc.SetStatusByUUID(context.Background(), uuid.New(), shared.StatusActive)
	require.NoError(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestTenantService_SetStatusByUUID_Extra(t *testing.T) {
	tenantUUID := uuid.New()

	t.Run("SetStatusByUUID error", func(t *testing.T) {
		repo := &mockTenantRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) {
				return newTenant(1, "acme"), nil
			},
			setStatusByUUIDFn: func(_ uuid.UUID, _ string) error {
				return errors.New("set status err")
			},
		}
		svc := newTestTenantService(t, TenantServiceDeps{
			TenantRepo: repo,
		})
		_, err := svc.SetStatusByUUID(context.Background(), tenantUUID, "inactive")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "set status err")
	})

	t.Run("final fetch error", func(t *testing.T) {
		calls := 0
		repo := &mockTenantRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) {
				calls++
				if calls == 1 {
					return newTenant(1, "acme"), nil
				}
				return nil, errors.New("fetch err")
			},
		}
		svc := newTestTenantService(t, TenantServiceDeps{
			TenantRepo: repo,
		})
		_, err := svc.SetStatusByUUID(context.Background(), tenantUUID, "inactive")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "fetch err")
	})
}

// ---------------------------------------------------------------------------
// TenantService.Get – success with data
// ---------------------------------------------------------------------------

func TestTenantService_Get_WithData(t *testing.T) {
	repo := &mockTenantRepo{
		findPaginatedFn: func(_ TenantRepositoryGetFilter) (*PaginationResult[Tenant], error) {
			return &PaginationResult[Tenant]{
				Data:       []Tenant{*newTenant(1, "acme"), *newTenant(2, "beta")},
				Total:      2,
				Page:       1,
				Limit:      10,
				TotalPages: 1,
			}, nil
		},
	}
	svc := newTestTenantService(t, TenantServiceDeps{
		TenantRepo: repo,
	})
	res, err := svc.Get(context.Background(), TenantServiceGetFilter{Page: 1, Limit: 10})
	require.NoError(t, err)
	assert.Len(t, res.Data, 2)
	assert.Equal(t, int64(2), res.Total)
}

// ---------------------------------------------------------------------------
// TenantService.Create
// ---------------------------------------------------------------------------

func TestTenantService_Create(t *testing.T) {
	t.Run("FindByName error", func(t *testing.T) {
		repo := &mockTenantRepo{
			findByNameFn: func(_ string) (*Tenant, error) { return nil, errors.New("name err") },
		}
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := newTestTenantService(t, TenantServiceDeps{
			TenantRepo: repo,
			UOW:        NewGormUnitOfWork(db, repo, &mockTenantMemberRepo{}, testCascadeModels()),
		})
		_, err := svc.Create(context.Background(), "acme", "Acme Corp", "desc")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "name err")
	})

	t.Run("tenant already exists", func(t *testing.T) {
		repo := &mockTenantRepo{
			findByNameFn: func(_ string) (*Tenant, error) { return newTenant(1, "acme"), nil },
		}
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := newTestTenantService(t, TenantServiceDeps{
			TenantRepo: repo,
			UOW:        NewGormUnitOfWork(db, repo, &mockTenantMemberRepo{}, testCascadeModels()),
		})
		_, err := svc.Create(context.Background(), "acme", "Acme Corp", "desc")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "already exists")
	})

	t.Run("reserved slug rejected", func(t *testing.T) {
		repo := &mockTenantRepo{}
		db, _ := newMockGormDB(t)
		svc := newTestTenantService(t, TenantServiceDeps{
			TenantRepo: repo,
			UOW:        NewGormUnitOfWork(db, repo, &mockTenantMemberRepo{}, testCascadeModels()),
		})
		_, err := svc.Create(context.Background(), "console", "Console", "desc")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "reserved")
	})

	t.Run("CreateOrUpdate error", func(t *testing.T) {
		repo := &mockTenantRepo{
			createOrUpdateFn: func(_ *Tenant) (*Tenant, error) { return nil, errors.New("create err") },
		}
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := newTestTenantService(t, TenantServiceDeps{
			TenantRepo: repo,
			UOW:        NewGormUnitOfWork(db, repo, &mockTenantMemberRepo{}, testCascadeModels()),
		})
		_, err := svc.Create(context.Background(), "acme", "Acme Corp", "desc")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "create err")
	})

	t.Run("final fetch error", func(t *testing.T) {
		repo := &mockTenantRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) { return nil, errors.New("fetch err") },
		}
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := newTestTenantService(t, TenantServiceDeps{
			TenantRepo: repo,
			UOW:        NewGormUnitOfWork(db, repo, &mockTenantMemberRepo{}, testCascadeModels()),
		})
		_, err := svc.Create(context.Background(), "acme", "Acme Corp", "desc")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "fetch err")
	})

	t.Run("success", func(t *testing.T) {
		repo := &mockTenantRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) {
				return newTenant(1, "acme"), nil
			},
		}
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		svc := newTestTenantService(t, TenantServiceDeps{
			TenantRepo: repo,
			UOW:        NewGormUnitOfWork(db, repo, &mockTenantMemberRepo{}, testCascadeModels()),
		})
		res, err := svc.Create(context.Background(), "acme", "Acme Corp", "desc")
		require.NoError(t, err)
		assert.Equal(t, "acme", res.Name)
	})
}

// IAM-015: MRN grants are stored by slug, so a slug they name can be neither
// taken by a new tenant (it would inherit them) nor renamed away from (its
// grants would be orphaned and the slug freed for reuse).
func TestTenantService_SlugNamedByPolicies(t *testing.T) {
	tenantUUID := uuid.New()
	named := func(slugs ...string) func(string) (bool, error) {
		return func(s string) (bool, error) {
			for _, n := range slugs {
				if n == s {
					return true, nil
				}
			}
			return false, nil
		}
	}
	run := func(t *testing.T, repo *mockTenantRepo, fn func(TenantService) error) error {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		repo.createOrUpdateFn = func(*Tenant) (*Tenant, error) {
			t.Fatal("tenant must not be saved")
			return nil, nil
		}
		return fn(newTestTenantService(t, TenantServiceDeps{
			TenantRepo: repo,
			UOW:        NewGormUnitOfWork(db, repo, &mockTenantMemberRepo{}, testCascadeModels()),
		}))
	}

	t.Run("create with a slug other tenants' grants name", func(t *testing.T) {
		err := run(t, &mockTenantRepo{slugNamedFn: named("acme")}, func(s TenantService) error {
			_, err := s.Create(context.Background(), "acme", "Acme", "d")
			return err
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "named by existing policy grants")
	})

	t.Run("rename to a slug grants name", func(t *testing.T) {
		err := run(t, &mockTenantRepo{
			slugNamedFn: named("acme"),
			findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) {
				return &Tenant{TenantID: 2, TenantUUID: tenantUUID, Name: "other", Status: "active"}, nil
			},
		}, func(s TenantService) error {
			_, err := s.Update(context.Background(), tenantUUID, "acme", "Acme", "d", "active")
			return err
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "named by existing policy grants")
	})

	t.Run("rename away from a slug its grants name", func(t *testing.T) {
		err := run(t, &mockTenantRepo{
			slugNamedFn: named("acme"),
			findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) {
				return &Tenant{TenantID: 1, TenantUUID: tenantUUID, Name: "acme", Status: "active"}, nil
			},
		}, func(s TenantService) error {
			_, err := s.Update(context.Background(), tenantUUID, "acme-old", "Acme", "d", "active")
			return err
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "before renaming")
	})
}

// ---------------------------------------------------------------------------
// TenantService.Update
// ---------------------------------------------------------------------------

func TestTenantService_Update(t *testing.T) {
	tenantUUID := uuid.New()

	t.Run("authevent.FindByUUID error", func(t *testing.T) {
		repo := &mockTenantRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) { return nil, errors.New("find err") },
		}
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := newTestTenantService(t, TenantServiceDeps{
			TenantRepo: repo,
			UOW:        NewGormUnitOfWork(db, repo, &mockTenantMemberRepo{}, testCascadeModels()),
		})
		_, err := svc.Update(context.Background(), tenantUUID, "new", "New", "desc", "active")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "find err")
	})

	t.Run("tenant not found", func(t *testing.T) {
		repo := &mockTenantRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) { return nil, nil },
		}
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := newTestTenantService(t, TenantServiceDeps{
			TenantRepo: repo,
			UOW:        NewGormUnitOfWork(db, repo, &mockTenantMemberRepo{}, testCascadeModels()),
		})
		_, err := svc.Update(context.Background(), tenantUUID, "new", "New", "desc", "active")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "tenant not found")
	})

	t.Run("name conflict FindByName error", func(t *testing.T) {
		repo := &mockTenantRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) {
				return &Tenant{TenantID: 1, TenantUUID: tenantUUID, Name: "old", Status: "active"}, nil
			},
			findByNameFn: func(_ string) (*Tenant, error) { return nil, errors.New("name err") },
		}
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := newTestTenantService(t, TenantServiceDeps{
			TenantRepo: repo,
			UOW:        NewGormUnitOfWork(db, repo, &mockTenantMemberRepo{}, testCascadeModels()),
		})
		_, err := svc.Update(context.Background(), tenantUUID, "new", "New", "desc", "active")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "name err")
	})

	t.Run("name already exists", func(t *testing.T) {
		repo := &mockTenantRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) {
				return &Tenant{TenantID: 1, TenantUUID: tenantUUID, Name: "old", Status: "active"}, nil
			},
			findByNameFn: func(_ string) (*Tenant, error) { return newTenant(999, "new"), nil },
		}
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := newTestTenantService(t, TenantServiceDeps{
			TenantRepo: repo,
			UOW:        NewGormUnitOfWork(db, repo, &mockTenantMemberRepo{}, testCascadeModels()),
		})
		_, err := svc.Update(context.Background(), tenantUUID, "new", "New", "desc", "active")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "already exists")
	})

	t.Run("CreateOrUpdate error", func(t *testing.T) {
		repo := &mockTenantRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) {
				return &Tenant{TenantID: 1, TenantUUID: tenantUUID, Name: "old", Status: "active"}, nil
			},
			updateByIDFn: func(_, _ any) (*Tenant, error) { return nil, errors.New("save err") },
		}
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := newTestTenantService(t, TenantServiceDeps{
			TenantRepo: repo,
			UOW:        NewGormUnitOfWork(db, repo, &mockTenantMemberRepo{}, testCascadeModels()),
		})
		_, err := svc.Update(context.Background(), tenantUUID, "old", "New", "desc", "active") // same name → no conflict check
		require.Error(t, err)
		assert.Contains(t, err.Error(), "save err")
	})

	// DAT-013: the edit must not write back the status it read; a concurrent
	// suspension would otherwise be undone.
	t.Run("writes only name, display name and description", func(t *testing.T) {
		var got any
		repo := &mockTenantRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) {
				return &Tenant{TenantID: 9, TenantUUID: tenantUUID, Name: "old", Status: "active"}, nil
			},
			createOrUpdateFn: func(*Tenant) (*Tenant, error) {
				t.Fatal("a tenant edit must not save the whole row")
				return nil, nil
			},
			updateByIDFn: func(id, data any) (*Tenant, error) {
				assert.Equal(t, int64(9), id)
				got = data
				return nil, nil
			},
		}
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		svc := newTestTenantService(t, TenantServiceDeps{
			TenantRepo: repo,
			UOW:        NewGormUnitOfWork(db, repo, &mockTenantMemberRepo{}, testCascadeModels()),
		})
		res, err := svc.Update(context.Background(), tenantUUID, "old", "New", "desc", "active")
		require.NoError(t, err)
		assert.Equal(t, "New", res.DisplayName)
		assert.Equal(t, map[string]any{"name": "old", "display_name": "New", "description": "desc"}, got)
	})

	// TEN-007: gRPC UpdateTenant carries a status but no human-actor gate, so
	// Update must refuse a lifecycle change; SetStatusByUUID owns it.
	t.Run("status change is refused", func(t *testing.T) {
		repo := &mockTenantRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) {
				return &Tenant{TenantID: 1, TenantUUID: tenantUUID, Name: "acme", Status: "active"}, nil
			},
			updateByIDFn: func(_, _ any) (*Tenant, error) {
				t.Fatal("tenant must not be saved")
				return nil, nil
			},
		}
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := newTestTenantService(t, TenantServiceDeps{
			TenantRepo: repo,
			UOW:        NewGormUnitOfWork(db, repo, &mockTenantMemberRepo{}, testCascadeModels()),
		})
		_, err := svc.Update(context.Background(), tenantUUID, "acme", "Acme", "desc", "suspended")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "status endpoint")
	})

	t.Run("success — same name", func(t *testing.T) {
		repo := &mockTenantRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) {
				return &Tenant{TenantID: 1, TenantUUID: tenantUUID, Name: "acme", Status: "active"}, nil
			},
		}
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		svc := newTestTenantService(t, TenantServiceDeps{
			TenantRepo: repo,
			UOW:        NewGormUnitOfWork(db, repo, &mockTenantMemberRepo{}, testCascadeModels()),
		})
		res, err := svc.Update(context.Background(), tenantUUID, "acme", "Acme Corp", "desc", "active")
		require.NoError(t, err)
		assert.Equal(t, "Acme Corp", res.DisplayName)
	})

	t.Run("success — different name, no conflict", func(t *testing.T) {
		repo := &mockTenantRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) {
				return &Tenant{TenantID: 1, TenantUUID: tenantUUID, Name: "old", Status: "active"}, nil
			},
		}
		// TEN-005: a rename moves the system clients' seeded console/identity
		// hosts to the new slug in the same transaction.
		prevConsole, prevIdentity := config.AppFrontendConsoleHostname, config.AppFrontendIdentityHostname
		config.AppFrontendConsoleHostname, config.AppFrontendIdentityHostname = "console.example.com", "identity.example.com"
		t.Cleanup(func() {
			config.AppFrontendConsoleHostname, config.AppFrontendIdentityHostname = prevConsole, prevIdentity
		})
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		for _, surface := range []string{"console", "identity"} {
			oldHost, newHost := "https://old."+surface+".example.com", "https://new-name."+surface+".example.com"
			mock.ExpectExec(`UPDATE client_uris SET uri`).
				WithArgs(newHost, len(oldHost)+1, int64(1), oldHost, oldHost+"/%", int64(1)).
				WillReturnResult(sqlmock.NewResult(0, 4))
			mock.ExpectExec(`UPDATE clients SET domain`).
				WithArgs(newHost, int64(1), oldHost).
				WillReturnResult(sqlmock.NewResult(0, 1))
		}
		mock.ExpectCommit()
		svc := newTestTenantService(t, TenantServiceDeps{
			TenantRepo: repo,
			UOW:        NewGormUnitOfWork(db, repo, &mockTenantMemberRepo{}, testCascadeModels()),
		})
		res, err := svc.Update(context.Background(), tenantUUID, "new-name", "New Name", "desc", "active")
		require.NoError(t, err)
		assert.Equal(t, "new-name", res.Name)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// ---------------------------------------------------------------------------
// TenantService.DeleteByUUID – delete error
// ---------------------------------------------------------------------------

func TestTenantService_DeleteByUUID_DeleteError(t *testing.T) {
	tenantUUID := uuid.New()
	db, mock := newMockGormDB(t)
	mock.ExpectBegin()
	for i := 0; i < 3+30; i++ { // deactivation, then the cascade
		mock.ExpectExec(".*").WillReturnResult(sqlmock.NewResult(0, 0))
	}
	mock.ExpectRollback()

	repo := &mockTenantRepo{
		db:             db,
		findByUUIDFn:   func(_ any, _ ...string) (*Tenant, error) { return newTenant(1, "acme"), nil },
		deleteByUUIDFn: func(_ any) error { return errors.New("delete err") },
	}
	svc := newTestTenantService(t, TenantServiceDeps{
		TenantRepo: repo,
		UOW:        NewGormUnitOfWork(db, repo, &mockTenantMemberRepo{}, testCascadeModels()),
	})
	_, err := svc.DeleteByUUID(context.Background(), tenantUUID, 99)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "delete err")
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestTenantService_DeleteByUUID_AdditionalErrors(t *testing.T) {
	tenantUUID := uuid.New()

	t.Run("initial fetch error rolls back", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		repo := &mockTenantRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) {
				return nil, errors.New("fetch err")
			},
		}
		svc := newTestTenantService(t, TenantServiceDeps{
			TenantRepo: repo,
			UOW:        NewGormUnitOfWork(db, repo, &mockTenantMemberRepo{}, testCascadeModels()),
		})

		_, err := svc.DeleteByUUID(context.Background(), tenantUUID, 99)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "fetch err")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("cascade error rolls back", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectExec(".*").WillReturnError(errors.New("cascade err"))
		mock.ExpectRollback()
		repo := &mockTenantRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) {
				return newTenant(1, "acme"), nil
			},
		}
		svc := newTestTenantService(t, TenantServiceDeps{
			TenantRepo: repo,
			UOW:        NewGormUnitOfWork(db, repo, &mockTenantMemberRepo{}, testCascadeModels()),
		})

		_, err := svc.DeleteByUUID(context.Background(), tenantUUID, 99)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "cascade err")
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestValidateTenantAccess(t *testing.T) {
	cases := []struct {
		name        string
		user        AccessActor
		target      *Tenant
		expectError bool
		errContains string
	}{
		{
			name:        "nil actor → error",
			user:        nil,
			target:      buildTenant(10, false),
			expectError: true,
			errContains: "actor user not found",
		},
		{
			name:        "nil target → error",
			user:        buildUserWithIdentities([]AccessIdentity{buildIdentity(10, false)}),
			target:      nil,
			expectError: true,
			errContains: "tenant not found",
		},
		{
			name:        "no identities → error",
			user:        buildUserWithIdentities(nil),
			target:      buildTenant(10, false),
			expectError: true,
			errContains: "no identities",
		},
		{
			name: "system tenant user → denied on other tenant (strict isolation, no resource bypass)",
			user: buildUserWithIdentities([]AccessIdentity{
				buildIdentity(1, true),
			}),
			target:      buildTenant(99, false),
			expectError: true,
			errContains: "access denied",
		},
		{
			name: "user from same tenant → allowed",
			user: buildUserWithIdentities([]AccessIdentity{
				buildIdentity(10, false),
			}),
			target:      buildTenant(10, false),
			expectError: false,
		},
		{
			name: "user from different non-default tenant → denied",
			user: buildUserWithIdentities([]AccessIdentity{
				buildIdentity(20, false),
			}),
			target:      buildTenant(10, false),
			expectError: true,
			errContains: "access denied",
		},
		{
			name: "multiple identities; one matches target → allowed",
			user: buildUserWithIdentities([]AccessIdentity{
				buildIdentity(20, false),
				buildIdentity(10, false),
			}),
			target:      buildTenant(10, false),
			expectError: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateTenantAccess(tc.user, tc.target)
			if tc.expectError {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.errContains)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestValidateTenantAccessByID(t *testing.T) {
	cases := []struct {
		name           string
		user           AccessActor
		targetTenantID int64
		expectError    bool
		errContains    string
	}{
		{
			name:           "nil actor → error",
			user:           nil,
			targetTenantID: 10,
			expectError:    true,
			errContains:    "actor user not found",
		},
		{
			name:           "no identities → error",
			user:           buildUserWithIdentities(nil),
			targetTenantID: 10,
			expectError:    true,
			errContains:    "no identities",
		},
		{
			name: "system tenant user → denied on other tenant (strict isolation, no resource bypass)",
			user: buildUserWithIdentities([]AccessIdentity{
				buildIdentity(1, true),
			}),
			targetTenantID: 99,
			expectError:    true,
			errContains:    "access denied",
		},
		{
			name: "matching tenant ID → allowed",
			user: buildUserWithIdentities([]AccessIdentity{
				buildIdentity(10, false),
			}),
			targetTenantID: 10,
			expectError:    false,
		},
		{
			name: "non-matching non-default → denied",
			user: buildUserWithIdentities([]AccessIdentity{
				buildIdentity(20, false),
			}),
			targetTenantID: 10,
			expectError:    true,
			errContains:    "access denied",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateTenantAccessByID(tc.user, tc.targetTenantID)
			if tc.expectError {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.errContains)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

// TEN-004: the system tenant's status is the setup lock and its name is the
// platform host slug, so neither may change through REST or gRPC. Its display
// name and description stay editable.
func TestTenantService_SystemTenantImmutable(t *testing.T) {
	tenantUUID := uuid.New()
	systemTenant := func() *Tenant {
		return &Tenant{TenantID: 1, TenantUUID: tenantUUID, Name: "maintainerd", Status: shared.StatusActive, IsSystem: true}
	}

	t.Run("SetStatusByUUID refuses the system tenant", func(t *testing.T) {
		written := false
		repo := &mockTenantRepo{
			findByUUIDFn:      func(_ any, _ ...string) (*Tenant, error) { return systemTenant(), nil },
			setStatusByUUIDFn: func(uuid.UUID, string) error { written = true; return nil },
		}
		_, err := newTestTenantService(t, TenantServiceDeps{
			TenantRepo: repo,
		}).SetStatusByUUID(context.Background(), tenantUUID, shared.StatusSuspended)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "system tenant")
		assert.False(t, written, "status must be left unchanged")
	})

	for name, args := range map[string][2]string{
		"Update refuses a status change": {"maintainerd", shared.StatusInactive},
		"Update refuses a rename":        {"renamed", shared.StatusActive},
	} {
		t.Run(name, func(t *testing.T) {
			saved := false
			repo := &mockTenantRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) { return systemTenant(), nil },
				updateByIDFn: func(_, _ any) (*Tenant, error) { saved = true; return nil, nil },
			}
			db, mock := newMockGormDB(t)
			mock.ExpectBegin()
			mock.ExpectRollback()
			svc := newTestTenantService(t, TenantServiceDeps{
				TenantRepo: repo,
				UOW:        NewGormUnitOfWork(db, repo, &mockTenantMemberRepo{}, testCascadeModels()),
			})
			_, err := svc.Update(context.Background(), tenantUUID, args[0], "Maintainerd", "desc", args[1])
			require.Error(t, err)
			assert.Contains(t, err.Error(), "system tenant")
			assert.False(t, saved)
		})
	}

	t.Run("Update still allows display name and description", func(t *testing.T) {
		repo := &mockTenantRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) { return systemTenant(), nil },
		}
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		svc := newTestTenantService(t, TenantServiceDeps{
			TenantRepo: repo,
			UOW:        NewGormUnitOfWork(db, repo, &mockTenantMemberRepo{}, testCascadeModels()),
		})
		res, err := svc.Update(context.Background(), tenantUUID, "maintainerd", "New Display", "new desc", shared.StatusActive)
		require.NoError(t, err)
		assert.Equal(t, "New Display", res.DisplayName)
	})
}

// ARC-002: the tenant service records its own audit rows, whatever the
// transport; a refused change records nothing, as before.
func TestTenantService_RecordsAudit(t *testing.T) {
	acme := newTenant(44, "acme")
	newSvc := func(t *testing.T) (TenantService, *captureAuditLogger) {
		rec, audit := testAudit(t)
		repo := &mockTenantRepo{findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) { return acme, nil }}
		return newTestTenantService(t, TenantServiceDeps{TenantRepo: repo, Audit: rec}), audit
	}

	t.Run("set status records the after-state in the changed tenant", func(t *testing.T) {
		svc, audit := newSvc(t)
		_, err := svc.SetStatusByUUID(context.Background(), acme.TenantUUID, shared.StatusSuspended)
		require.NoError(t, err)
		require.Len(t, audit.entries, 1)
		e := audit.entries[0]
		assert.Equal(t, "tenant.set_status", e.Action)
		assert.Equal(t, "tenant", e.ResourceType)
		assert.Equal(t, int64(44), e.TenantID)
		assert.Equal(t, acme.TenantUUID.String(), e.ResourceID)
		assert.Contains(t, e.Changes, `"after":`)
	})

	t.Run("the row is written inside the change's transaction", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE user_sessions`).WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectExec(`UPDATE oauth_refresh_tokens`).WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectCommit()
		rec, audit := testAudit(t)
		audit.db = db
		repo := &mockTenantRepo{findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) { return acme, nil }}
		svc := newTestTenantService(t, TenantServiceDeps{
			TenantRepo: repo, Audit: rec,
			UOW: NewGormUnitOfWork(db, repo, &mockTenantMemberRepo{}, nil),
		})
		_, err := svc.SetStatusByUUID(context.Background(), acme.TenantUUID, shared.StatusSuspended)
		require.NoError(t, err)
		assert.Equal(t, []bool{true}, audit.inTx)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("the system tenant's refused change records nothing", func(t *testing.T) {
		rec, audit := testAudit(t)
		sys := newTenant(1, "system")
		sys.IsSystem = true
		repo := &mockTenantRepo{findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) { return sys, nil }}
		svc := newTestTenantService(t, TenantServiceDeps{TenantRepo: repo, Audit: rec})
		_, err := svc.SetStatusByUUID(context.Background(), sys.TenantUUID, shared.StatusSuspended)
		require.Error(t, err)
		assert.Empty(t, audit.entries)
	})
}

func TestNewTenantService_RequiresAnAuditRecorder(t *testing.T) {
	_, err := NewTenantService(TenantServiceDeps{})
	require.Error(t, err)
}
