package user

import (
	"context"
	"errors"
	"math"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
)

func newProfileSvc(profileRepo *mockProfileRepo, userRepo *mockUserRepo) ProfileService {
	return newTestProfileService(nil, profileRepo, userRepo)
}

// newTestProfileService builds the service with a recorder that discards its rows.
func newTestProfileService(db *gorm.DB, profileRepo ProfileRepository, userRepo UserRepository, opts ...ProfileServiceOption) ProfileService {
	rec, err := auditlog.NewRecorder(&captureAuditLogger{}, nil)
	if err != nil {
		panic(err)
	}
	svc, err := NewProfileService(db, profileRepo, userRepo, rec, opts...)
	if err != nil {
		panic(err)
	}
	return svc
}

// ---------------------------------------------------------------------------
// ProfileService.CreateOrUpdateProfile – transactional
// ---------------------------------------------------------------------------

func TestProfileService_CreateOrUpdateProfile(t *testing.T) {
	userUUID := uuid.New()
	userID := int64(42)

	t.Run("user not found → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := newTestProfileService(db, &mockProfileRepo{}, &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) { return nil, nil },
		})
		_, err := svc.CreateOrUpdateProfile(context.Background(), userUUID, "John", nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "user not found")
	})

	t.Run("FindDefaultByUserID error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := newTestProfileService(db, &mockProfileRepo{
			findDefaultByUserIDFn: func(_ int64) (*Profile, error) {
				return nil, errors.New("db error")
			},
		}, &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID, UserUUID: userUUID}, nil
			},
		})
		_, err := svc.CreateOrUpdateProfile(context.Background(), userUUID, "John", nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "db error")
	})

	t.Run("create new profile → Create error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := newTestProfileService(db, &mockProfileRepo{
			findDefaultByUserIDFn: func(_ int64) (*Profile, error) { return nil, nil },
			createFn: func(_ *Profile) (*Profile, error) {
				return nil, errors.New("create failed")
			},
		}, &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID, UserUUID: userUUID}, nil
			},
		})
		_, err := svc.CreateOrUpdateProfile(context.Background(), userUUID, "John", nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "create failed")
	})

	t.Run("create new profile success → commit", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		svc := newTestProfileService(db, &mockProfileRepo{
			findDefaultByUserIDFn: func(_ int64) (*Profile, error) { return nil, nil },
		}, &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID, UserUUID: userUUID}, nil
			},
		})
		res, err := svc.CreateOrUpdateProfile(context.Background(), userUUID, "John", nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
		require.NoError(t, err)
		assert.Equal(t, "John", res.FirstName)
		// Invariant: when no default exists, the created profile becomes the default.
		assert.True(t, res.IsDefault, "first/default profile must be marked default")
	})

	t.Run("create with metadata", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		meta := map[string]any{"key": "value"}
		svc := newTestProfileService(db, &mockProfileRepo{
			findDefaultByUserIDFn: func(_ int64) (*Profile, error) { return nil, nil },
		}, &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID, UserUUID: userUUID}, nil
			},
		})
		res, err := svc.CreateOrUpdateProfile(context.Background(), userUUID, "John", nil, nil, nil, nil, nil, nil, nil, nil, nil, meta)
		require.NoError(t, err)
		assert.Equal(t, "value", res.Metadata["key"])
	})

	t.Run("metadata marshal error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		badMeta := map[string]any{"bad": math.Inf(1)}
		svc := newTestProfileService(db, &mockProfileRepo{
			findDefaultByUserIDFn: func(_ int64) (*Profile, error) { return nil, nil },
		}, &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID, UserUUID: userUUID}, nil
			},
		})
		_, err := svc.CreateOrUpdateProfile(context.Background(), userUUID, "John", nil, nil, nil, nil, nil, nil, nil, nil, nil, badMeta)
		require.Error(t, err)
	})

	t.Run("update existing → UpdateByUserID error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		existing := &Profile{ProfileID: 10, ProfileUUID: uuid.New(), UserID: userID}
		svc := newTestProfileService(db, &mockProfileRepo{
			findDefaultByUserIDFn: func(_ int64) (*Profile, error) { return existing, nil },
			updateByUserIDFn: func(_ int64, _ *Profile) error {
				return errors.New("update failed")
			},
		}, &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID, UserUUID: userUUID}, nil
			},
		})
		_, err := svc.CreateOrUpdateProfile(context.Background(), userUUID, "Jane", nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "update failed")
	})

	t.Run("update existing success → commit", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		existing := &Profile{ProfileID: 10, ProfileUUID: uuid.New(), UserID: userID}
		svc := newTestProfileService(db, &mockProfileRepo{
			findDefaultByUserIDFn: func(_ int64) (*Profile, error) { return existing, nil },
		}, &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID, UserUUID: userUUID}, nil
			},
		})
		res, err := svc.CreateOrUpdateProfile(context.Background(), userUUID, "Jane", nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
		require.NoError(t, err)
		assert.Equal(t, "Jane", res.FirstName)
	})
}

// ---------------------------------------------------------------------------
// ProfileService.CreateOrUpdateSpecificProfile – transactional
// ---------------------------------------------------------------------------

func TestProfileService_CreateOrUpdateSpecificProfile(t *testing.T) {
	profileUUID := uuid.New()
	userUUID := uuid.New()
	userID := int64(42)

	t.Run("user not found → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := newTestProfileService(db, &mockProfileRepo{}, &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) { return nil, nil },
		})
		_, err := svc.CreateOrUpdateSpecificProfile(context.Background(), ProfileOpUpdate, profileUUID, userUUID, "John", nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "user not found")
	})

	t.Run("authevent.FindByUUID error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := newTestProfileService(db, &mockProfileRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Profile, error) {
				return nil, errors.New("db error")
			},
		}, &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID, UserUUID: userUUID}, nil
			},
		})
		_, err := svc.CreateOrUpdateSpecificProfile(context.Background(), ProfileOpUpdate, profileUUID, userUUID, "John", nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "db error")
	})

	t.Run("new profile → FindByUserID error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := newTestProfileService(db, &mockProfileRepo{
			findByUserIDFn: func(_ int64) (*Profile, error) {
				return nil, errors.New("find user prof err")
			},
		}, &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID, UserUUID: userUUID}, nil
			},
		})
		_, err := svc.CreateOrUpdateSpecificProfile(context.Background(), ProfileOpUpdate, profileUUID, userUUID, "John", nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "find user prof err")
	})

	t.Run("new profile first profile → Create error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := newTestProfileService(db, &mockProfileRepo{
			createFn: func(_ *Profile) (*Profile, error) {
				return nil, errors.New("create failed")
			},
		}, &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID, UserUUID: userUUID}, nil
			},
		})
		_, err := svc.CreateOrUpdateSpecificProfile(context.Background(), ProfileOpUpdate, profileUUID, userUUID, "John", nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "create failed")
	})

	t.Run("new profile first → success → commit", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		svc := newTestProfileService(db, &mockProfileRepo{}, &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID, UserUUID: userUUID}, nil
			},
		})
		res, err := svc.CreateOrUpdateSpecificProfile(context.Background(), ProfileOpUpdate, profileUUID, userUUID, "John", nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
		require.NoError(t, err)
		assert.Equal(t, "John", res.FirstName)
		// Invariant: the user's first profile becomes the default.
		assert.True(t, res.IsDefault, "first profile must be the default")
	})

	t.Run("new profile not first → success → commit", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		svc := newTestProfileService(db, &mockProfileRepo{
			findByUserIDFn: func(_ int64) (*Profile, error) {
				return &Profile{ProfileID: 99}, nil // existing profile exists
			},
		}, &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID, UserUUID: userUUID}, nil
			},
		})
		res, err := svc.CreateOrUpdateSpecificProfile(context.Background(), ProfileOpUpdate, profileUUID, userUUID, "John", nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
		require.NoError(t, err)
		// Invariant: a subsequent profile is NOT default (must be promoted explicitly).
		assert.False(t, res.IsDefault, "subsequent profiles must not be default")
	})

	t.Run("new profile with metadata → success", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		meta := map[string]any{"role": "admin"}
		svc := newTestProfileService(db, &mockProfileRepo{}, &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID, UserUUID: userUUID}, nil
			},
		})
		res, err := svc.CreateOrUpdateSpecificProfile(context.Background(), ProfileOpUpdate, profileUUID, userUUID, "John", nil, nil, nil, nil, nil, nil, nil, nil, nil, meta)
		require.NoError(t, err)
		assert.Equal(t, "admin", res.Metadata["role"])
	})

	t.Run("metadata marshal error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		badMeta := map[string]any{"bad": math.Inf(1)}
		svc := newTestProfileService(db, &mockProfileRepo{}, &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID, UserUUID: userUUID}, nil
			},
		})
		_, err := svc.CreateOrUpdateSpecificProfile(context.Background(), ProfileOpUpdate, profileUUID, userUUID, "John", nil, nil, nil, nil, nil, nil, nil, nil, nil, badMeta)
		require.Error(t, err)
	})

	t.Run("existing profile belongs to different user → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := newTestProfileService(db, &mockProfileRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Profile, error) {
				return &Profile{ProfileID: 10, ProfileUUID: profileUUID, UserID: 999}, nil
			},
		}, &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID, UserUUID: userUUID}, nil
			},
		})
		_, err := svc.CreateOrUpdateSpecificProfile(context.Background(), ProfileOpUpdate, profileUUID, userUUID, "John", nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
		require.Error(t, err)
		var nf *apperror.NotFoundError
		require.ErrorAs(t, err, &nf, "another user's profile is indistinguishable from a missing one (IDP-044)")
		assert.NotContains(t, err.Error(), "does not belong")
	})

	t.Run("update existing → CreateOrUpdate error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		existing := &Profile{ProfileID: 10, ProfileUUID: profileUUID, UserID: userID}
		svc := newTestProfileService(db, &mockProfileRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Profile, error) { return existing, nil },
			createOrUpdateFn: func(_ *Profile) (*Profile, error) {
				return nil, errors.New("update failed")
			},
		}, &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID, UserUUID: userUUID}, nil
			},
		})
		_, err := svc.CreateOrUpdateSpecificProfile(context.Background(), ProfileOpUpdate, profileUUID, userUUID, "Jane", nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "update failed")
	})

	t.Run("update existing → success → commit", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		existing := &Profile{ProfileID: 10, ProfileUUID: profileUUID, UserID: userID}
		svc := newTestProfileService(db, &mockProfileRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Profile, error) { return existing, nil },
		}, &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID, UserUUID: userUUID}, nil
			},
		})
		res, err := svc.CreateOrUpdateSpecificProfile(context.Background(), ProfileOpUpdate, profileUUID, userUUID, "Jane", nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
		require.NoError(t, err)
		assert.Equal(t, "Jane", res.FirstName)
	})
}

func TestProfileService_GetByUUID(t *testing.T) {
	profileUUID := uuid.New()
	userUUID := uuid.New()
	userID := int64(42)

	t.Run("user not found", func(t *testing.T) {
		svc := newProfileSvc(&mockProfileRepo{}, &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) { return nil, nil },
		})
		_, err := svc.GetByUUID(context.Background(), profileUUID, userUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "user not found")
	})

	t.Run("profile not found", func(t *testing.T) {
		svc := newProfileSvc(&mockProfileRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Profile, error) { return nil, nil },
		}, &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID}, nil
			},
		})
		_, err := svc.GetByUUID(context.Background(), profileUUID, userUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "profile not found")
	})

	t.Run("profile belongs to different user", func(t *testing.T) {
		svc := newProfileSvc(&mockProfileRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Profile, error) {
				return &Profile{ProfileUUID: profileUUID, UserID: 999}, nil
			},
		}, &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID}, nil
			},
		})
		_, err := svc.GetByUUID(context.Background(), profileUUID, userUUID)
		require.Error(t, err)
		var nf *apperror.NotFoundError
		require.ErrorAs(t, err, &nf, "another user's profile is indistinguishable from a missing one (IDP-044)")
		assert.NotContains(t, err.Error(), "does not belong")
	})

	t.Run("success", func(t *testing.T) {
		svc := newProfileSvc(&mockProfileRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Profile, error) {
				return &Profile{ProfileUUID: profileUUID, UserID: userID}, nil
			},
		}, &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID}, nil
			},
		})
		res, err := svc.GetByUUID(context.Background(), profileUUID, userUUID)
		require.NoError(t, err)
		assert.Equal(t, profileUUID, res.ProfileUUID)
	})
}

func TestProfileService_GetByUserUUID(t *testing.T) {
	userUUID := uuid.New()

	t.Run("user not found", func(t *testing.T) {
		svc := newProfileSvc(&mockProfileRepo{}, &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) { return nil, nil },
		})
		_, err := svc.GetByUserUUID(context.Background(), userUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "user not found")
	})

	t.Run("profile not found", func(t *testing.T) {
		svc := newProfileSvc(&mockProfileRepo{
			findDefaultByUserIDFn: func(_ int64) (*Profile, error) { return nil, nil },
		}, &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: 1}, nil
			},
		})
		_, err := svc.GetByUserUUID(context.Background(), userUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "profile not found")
	})

	t.Run("success", func(t *testing.T) {
		pid := uuid.New()
		svc := newProfileSvc(&mockProfileRepo{
			findDefaultByUserIDFn: func(_ int64) (*Profile, error) {
				return &Profile{ProfileUUID: pid}, nil
			},
		}, &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: 1}, nil
			},
		})
		res, err := svc.GetByUserUUID(context.Background(), userUUID)
		require.NoError(t, err)
		assert.Equal(t, pid, res.ProfileUUID)
	})
}

func TestProfileService_GetAll(t *testing.T) {
	userUUID := uuid.New()

	t.Run("user not found", func(t *testing.T) {
		svc := newProfileSvc(&mockProfileRepo{}, &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) { return nil, errors.New("db") },
		})
		_, err := svc.GetAll(context.Background(), userUUID, nil, nil, nil, 1, 10, "created_at", "asc")
		require.Error(t, err)
	})

	t.Run("FindAllByUserID error", func(t *testing.T) {
		svc := newProfileSvc(&mockProfileRepo{
			findAllByUserIDFn: func(_ ProfileRepositoryGetFilter) (*PaginationResult[Profile], error) {
				return nil, errors.New("repo error")
			},
		}, &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: 1}, nil
			},
		})
		_, err := svc.GetAll(context.Background(), userUUID, nil, nil, nil, 1, 10, "created_at", "asc")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "repo error")
	})

	t.Run("success with results", func(t *testing.T) {
		svc := newProfileSvc(&mockProfileRepo{
			findAllByUserIDFn: func(_ ProfileRepositoryGetFilter) (*PaginationResult[Profile], error) {
				return &PaginationResult[Profile]{
					Data:  []Profile{{ProfileUUID: uuid.New()}},
					Total: 1, Page: 1, Limit: 10, TotalPages: 1,
				}, nil
			},
		}, &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: 1}, nil
			},
		})
		res, err := svc.GetAll(context.Background(), userUUID, nil, nil, nil, 1, 10, "created_at", "asc")
		require.NoError(t, err)
		assert.Equal(t, int64(1), res.Total)
	})
}

func TestProfileService_DeleteByUUID(t *testing.T) {
	profileUUID := uuid.New()
	userUUID := uuid.New()
	userID := int64(1)

	t.Run("user not found", func(t *testing.T) {
		svc := newProfileSvc(&mockProfileRepo{}, &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) { return nil, nil },
		})
		_, err := svc.DeleteByUUID(context.Background(), ProfileOpDelete, profileUUID, userUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "user not found")
	})

	t.Run("profile not found", func(t *testing.T) {
		svc := newProfileSvc(&mockProfileRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Profile, error) { return nil, nil },
		}, &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID}, nil
			},
		})
		_, err := svc.DeleteByUUID(context.Background(), ProfileOpDelete, profileUUID, userUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "profile not found")
	})

	t.Run("profile belongs to different user", func(t *testing.T) {
		svc := newProfileSvc(&mockProfileRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Profile, error) {
				return &Profile{UserID: 999}, nil
			},
		}, &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID}, nil
			},
		})
		_, err := svc.DeleteByUUID(context.Background(), ProfileOpDelete, profileUUID, userUUID)
		require.Error(t, err)
		var nf *apperror.NotFoundError
		require.ErrorAs(t, err, &nf, "another user's profile is indistinguishable from a missing one (IDP-044)")
		assert.NotContains(t, err.Error(), "does not belong")
	})

	t.Run("DeleteByUUID repo error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := newTestProfileService(db, &mockProfileRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Profile, error) {
				return &Profile{ProfileUUID: profileUUID, UserID: userID}, nil
			},
			deleteByUUIDFn: func(_ any) error { return errors.New("delete failed") },
		}, &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID}, nil
			},
		})
		_, err := svc.DeleteByUUID(context.Background(), ProfileOpDelete, profileUUID, userUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "delete failed")
	})

	t.Run("success (non-default) → commit, no promotion", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		svc := newTestProfileService(db, &mockProfileRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Profile, error) {
				return &Profile{ProfileUUID: profileUUID, UserID: userID, IsDefault: false}, nil
			},
			deleteByUUIDFn: func(_ any) error { return nil },
			findByUserIDFn: func(_ int64) (*Profile, error) {
				t.Fatal("promotion must not run when a non-default profile is deleted")
				return nil, nil
			},
		}, &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID}, nil
			},
		})
		res, err := svc.DeleteByUUID(context.Background(), ProfileOpDelete, profileUUID, userUUID)
		require.NoError(t, err)
		assert.Equal(t, profileUUID, res.ProfileUUID)
	})

	t.Run("default deleted → promotes oldest remaining profile", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		// The promotion issues a direct UPDATE on the tx (unset happens via the
		// mocked repo, so only the promote UPDATE reaches the DB).
		mock.ExpectExec(`UPDATE "profiles" SET`).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()
		unsetCalled := false
		svc := newTestProfileService(db, &mockProfileRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Profile, error) {
				return &Profile{ProfileUUID: profileUUID, UserID: userID, IsDefault: true}, nil
			},
			deleteByUUIDFn: func(_ any) error { return nil },
			findByUserIDFn: func(_ int64) (*Profile, error) {
				return &Profile{ProfileID: 7, UserID: userID}, nil
			},
			unsetDefaultProfilesFn: func(_ int64) error { unsetCalled = true; return nil },
		}, &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID}, nil
			},
		})
		res, err := svc.DeleteByUUID(context.Background(), ProfileOpDelete, profileUUID, userUUID)
		require.NoError(t, err)
		assert.Equal(t, profileUUID, res.ProfileUUID)
		assert.True(t, unsetCalled, "stray defaults must be cleared before promoting")
	})

	t.Run("default deleted → no remaining profile → no promotion", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		svc := newTestProfileService(db, &mockProfileRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Profile, error) {
				return &Profile{ProfileUUID: profileUUID, UserID: userID, IsDefault: true}, nil
			},
			deleteByUUIDFn: func(_ any) error { return nil },
			findByUserIDFn: func(_ int64) (*Profile, error) { return nil, nil },
		}, &mockUserRepo{
			findByUUIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID}, nil
			},
		})
		res, err := svc.DeleteByUUID(context.Background(), ProfileOpDelete, profileUUID, userUUID)
		require.NoError(t, err)
		assert.Equal(t, profileUUID, res.ProfileUUID)
	})
}

// ---------------------------------------------------------------------------
// toProfileServiceDataResult
// ---------------------------------------------------------------------------

func TestToProfileServiceDataResult(t *testing.T) {
	t.Run("nil input → nil", func(t *testing.T) {
		assert.Nil(t, toProfileServiceDataResult(nil))
	})

	t.Run("invalid metadata JSON → metadata is nil", func(t *testing.T) {
		p := &Profile{
			ProfileUUID: uuid.New(),
			FirstName:   "John",
			Metadata:    []byte("not-json"),
		}
		res := toProfileServiceDataResult(p)
		require.NotNil(t, res)
		assert.Nil(t, res.Metadata)
		assert.Equal(t, "John", res.FirstName)
	})

	t.Run("valid metadata JSON", func(t *testing.T) {
		p := &Profile{
			ProfileUUID: uuid.New(),
			FirstName:   "Jane",
			Metadata:    []byte(`{"key":"val"}`),
		}
		res := toProfileServiceDataResult(p)
		require.NotNil(t, res)
		assert.Equal(t, "val", res.Metadata["key"])
	})
}

// IDP-044: set-default on another user's profile answers NotFound, like a missing one.
func TestProfileService_SetDefaultForeignProfileIsNotFound(t *testing.T) {
	profileUUID, userUUID := uuid.New(), uuid.New()
	svc := newProfileSvc(&mockProfileRepo{
		findByUUIDFn: func(_ any, _ ...string) (*Profile, error) {
			return &Profile{ProfileUUID: profileUUID, UserID: 999}, nil
		},
	}, &mockUserRepo{
		findByUUIDFn: func(_ any, _ ...string) (*User, error) { return &User{UserID: 1}, nil },
	})
	_, err := svc.SetDefault(context.Background(), ProfileOpSetDefault, profileUUID, userUUID)
	var nf *apperror.NotFoundError
	require.ErrorAs(t, err, &nf)
}
