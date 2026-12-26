package user

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// The picture write and the profile_url update share one transaction: the
// repository joins it through ctx, and a failed write rolls both back.
func TestProfileService_PictureWritesJoinOneTransaction(t *testing.T) {
	profileUUID := uuid.New()
	newSvc := func(t *testing.T) (ProfileService, sqlmock.Sqlmock) {
		db, mock := newMockGormDB(t)
		profiles := &mockProfileRepo{findByUUIDFn: func(any, ...string) (*Profile, error) {
			return &Profile{ProfileID: 3, ProfileUUID: profileUUID, UserID: 7}, nil
		}}
		rec, _ := testAudit(t)
		svc, err := NewProfileService(db, profiles, &mockUserRepo{}, rec,
			WithProfilePictureRepository(NewProfilePictureRepository(db)))
		require.NoError(t, err)
		return svc, mock
	}
	picture := &ProfilePicture{Data: []byte{1}, ContentType: "image/png", ETag: "e"}

	t.Run("set commits the upsert and the url together", func(t *testing.T) {
		svc, mock := newSvc(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`INSERT INTO "profile_pictures"`).WillReturnRows(sqlmock.NewRows([]string{"profile_picture_id"}).AddRow(1))
		mock.ExpectExec(`UPDATE "profiles" SET "profile_url"`).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()
		url, err := svc.SetProfilePicture(context.Background(), profileUUID, 7, picture)
		require.NoError(t, err)
		require.Equal(t, ProfilePictureURL(profileUUID), url)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("set rolls back when the upsert fails", func(t *testing.T) {
		svc, mock := newSvc(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`INSERT INTO "profile_pictures"`).WillReturnError(errors.New("db down"))
		mock.ExpectRollback()
		_, err := svc.SetProfilePicture(context.Background(), profileUUID, 7, picture)
		require.Error(t, err)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("clear commits the delete and the url together", func(t *testing.T) {
		svc, mock := newSvc(t)
		mock.ExpectBegin()
		mock.ExpectExec(`DELETE FROM "profile_pictures"`).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec(`UPDATE "profiles" SET "profile_url"`).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()
		require.NoError(t, svc.ClearProfilePicture(context.Background(), profileUUID, 7))
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("clear rolls back when the delete fails", func(t *testing.T) {
		svc, mock := newSvc(t)
		mock.ExpectBegin()
		mock.ExpectExec(`DELETE FROM "profile_pictures"`).WillReturnError(errors.New("db down"))
		mock.ExpectRollback()
		require.Error(t, svc.ClearProfilePicture(context.Background(), profileUUID, 7))
		require.NoError(t, mock.ExpectationsWereMet())
	})
}

// unsetOnRealRepo runs UnsetDefaultProfiles on a real repository, so the test
// sees whether it joins the transaction in ctx.
type unsetOnRealRepo struct {
	*mockProfileRepo
	real ProfileRepository
}

func (r unsetOnRealRepo) UnsetDefaultProfiles(ctx context.Context, userID int64) error {
	return r.real.UnsetDefaultProfiles(ctx, userID)
}

func TestProfileService_SetDefaultJoinsOneTransaction(t *testing.T) {
	userUUID, profileUUID := uuid.New(), uuid.New()
	newSvc := func(t *testing.T) (ProfileService, sqlmock.Sqlmock) {
		db, mock := newMockGormDB(t)
		profiles := unsetOnRealRepo{
			mockProfileRepo: &mockProfileRepo{findByUUIDFn: func(any, ...string) (*Profile, error) {
				return &Profile{ProfileID: 3, ProfileUUID: profileUUID, UserID: 7}, nil
			}},
			real: NewProfileRepository(db),
		}
		users := &mockUserRepo{findByUUIDFn: func(any, ...string) (*User, error) {
			return &User{UserID: 7, UserUUID: userUUID}, nil
		}}
		rec, _ := testAudit(t)
		svc, err := NewProfileService(db, profiles, users, rec)
		require.NoError(t, err)
		return svc, mock
	}

	t.Run("unset and set commit together", func(t *testing.T) {
		svc, mock := newSvc(t)
		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE "profiles" SET "is_default"=.* WHERE \(user_id = \$\d+ AND is_default = \$\d+\)`).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec(`UPDATE "profiles" SET "is_default"=.* WHERE profile_id = \$\d+`).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()
		got, err := svc.SetDefault(context.Background(), ProfileOpSetDefault, profileUUID, userUUID)
		require.NoError(t, err)
		require.NotNil(t, got)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("a failed unset rolls back", func(t *testing.T) {
		svc, mock := newSvc(t)
		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE "profiles" SET "is_default"`).WillReturnError(errors.New("db down"))
		mock.ExpectRollback()
		_, err := svc.SetDefault(context.Background(), ProfileOpSetDefault, profileUUID, userUUID)
		require.Error(t, err)
		require.NoError(t, mock.ExpectationsWereMet())
	})
}
