package app

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

// Every idp adapter read and write runs on the transaction ctx carries, so an
// idp service's RunInTx covers them without a WithTx copy (ADR-0005).
func TestIdpAdapters_JoinTheTransactionInCtx(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name string
		exec bool
		call func(context.Context, *gorm.DB) error
	}{
		{"user by username", false, func(ctx context.Context, db *gorm.DB) error {
			_, err := newIDPUserRepo(db).FindByUsernameAndTenantID(ctx, "ann", 1)
			return err
		}},
		{"user by email", false, func(ctx context.Context, db *gorm.DB) error {
			_, err := newIDPUserRepo(db).FindByEmailAndTenantID(ctx, "ann@example.com", 1)
			return err
		}},
		{"identity reachable at client", false, func(ctx context.Context, db *gorm.DB) error {
			_, err := newIDPUserIdentityRepo(db).FindByUserIDAndClientReachable(ctx, 1, 2)
			return err
		}},
		{"identities by user", false, func(ctx context.Context, db *gorm.DB) error {
			_, err := newIDPUserIdentityRepo(db).FindByUserID(ctx, 1)
			return err
		}},
		{"identity by provider and sub", false, func(ctx context.Context, db *gorm.DB) error {
			_, err := newIDPUserIdentityRepo(db).FindByIdentityProviderAndSub(ctx, 1, 2, "sub")
			return err
		}},
		{"identity by user and provider", false, func(ctx context.Context, db *gorm.DB) error {
			_, err := newIDPUserIdentityRepo(db).FindByUserIDAndProvider(ctx, 1, "google")
			return err
		}},
		{"identity by user and idp", false, func(ctx context.Context, db *gorm.DB) error {
			_, err := newIDPUserIdentityRepo(db).FindByUserIDAndIdentityProviderID(ctx, 1, 2)
			return err
		}},
		{"delete identities of user", true, func(ctx context.Context, db *gorm.DB) error {
			return newIDPUserIdentityRepo(db).DeleteByUserID(ctx, 1)
		}},
		{"client redirect uris", false, func(ctx context.Context, db *gorm.DB) error {
			_, err := newIDPClientRepo(db).FindRedirectURIs(ctx, 1)
			return err
		}},
		{"client by identifier and provider", false, func(ctx context.Context, db *gorm.DB) error {
			_, err := newIDPClientRepo(db).FindByClientIDAndIdentityProvider(ctx, "c", "p")
			return err
		}},
		{"token exchange grant", false, func(ctx context.Context, db *gorm.DB) error {
			_, err := newIDPClientRepo(db).FindTokenExchangeGrant(ctx, "c", "p")
			return err
		}},
		{"user roles", false, func(ctx context.Context, db *gorm.DB) error {
			_, err := newIDPUserRoleRepo(db).FindByUserID(ctx, 1)
			return err
		}},
		{"user role", false, func(ctx context.Context, db *gorm.DB) error {
			_, err := newIDPUserRoleRepo(db).FindByUserIDAndRoleID(ctx, 1, 2)
			return err
		}},
		{"delete user role", true, func(ctx context.Context, db *gorm.DB) error {
			return newIDPUserRoleRepo(db).DeleteByUserIDAndRoleID(ctx, 1, 2)
		}},
		{"role by name", false, func(ctx context.Context, db *gorm.DB) error {
			_, err := newIDPRoleRepo(db).FindByNameAndTenantID(ctx, "registered", 1)
			return err
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, done := newIdentityAdapterDB(t)
			defer done()
			mock.ExpectBegin()
			if tc.exec {
				mock.ExpectExec(`DELETE`).WillReturnResult(sqlmock.NewResult(0, 1))
			} else {
				mock.ExpectQuery(`SELECT`).WillReturnRows(sqlmock.NewRows([]string{"id"}))
			}
			mock.ExpectCommit()
			if err := database.RunInTx(ctx, db, func(ctx context.Context) error { return tc.call(ctx, db) }); err != nil {
				t.Fatal(err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// The redeem-time grant cap reads the flow's roles and each role's permissions
// on the registration's transaction, and drops a role with an elevated one.
func TestAuthnRegistrationFlowRoleAdapter_GrantableRolesJoinTheTransaction(t *testing.T) {
	db, mock, done := newIdentityAdapterDB(t)
	defer done()
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT r.role_id AS role_id, r.name AS name FROM registration_flow_roles AS rfr`).
		WithArgs(int64(3), int64(1), "active").
		WillReturnRows(sqlmock.NewRows([]string{"role_id", "name"}).AddRow(int64(7), "member").AddRow(int64(8), "admin"))
	mock.ExpectQuery(`SELECT "p"."name" FROM role_permissions AS rp`).
		WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("account:profile:self"))
	mock.ExpectQuery(`SELECT "p"."name" FROM role_permissions AS rp`).
		WithArgs(int64(8)).
		WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("user:delete"))
	mock.ExpectCommit()

	var ids []int64
	err := database.RunInTx(context.Background(), db, func(ctx context.Context) error {
		var err error
		ids, err = newAuthnRegistrationFlowRoleRepoAdapter(db, nil).FindGrantableRoleIDsByRegistrationFlowID(ctx, 3, 1)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 1 || ids[0] != 7 {
		t.Fatalf("ids = %v, want [7]", ids)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
