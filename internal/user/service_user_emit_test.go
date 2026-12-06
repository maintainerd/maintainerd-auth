package user

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/event"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ADR-0005: each user mutation emits its integration event inside its own
// transaction (Emit reads the tx from ctx). The event is written with the
// change, and a failed Emit rolls the change back and is returned.
func TestUserService_EmitsIntegrationEventInTx(t *testing.T) {
	uid := uuid.New()
	roleUUID := uuid.New()
	actorUUID := uuid.New()
	tenantUUID := uuid.New().String()
	errEmit := errors.New("outbox write failed")

	// targetThenActor answers the target user first and the acting admin after.
	targetThenActor := func(target *User) func(any, ...string) (*User, error) {
		calls := 0
		return func(any, ...string) (*User, error) {
			calls++
			if calls == 1 {
				return target, nil
			}
			return userWithAccess(2, 1), nil
		}
	}
	inTenant := func() *User {
		return &User{UserID: 1, UserUUID: uid, Status: shared.StatusActive, UserIdentities: []UserIdentity{{TenantID: 1, Tenant: &Tenant{TenantID: 1}}}}
	}

	cases := []struct {
		name      string
		eventType string
		setup     func(ur *mockUserRepo, rr *mockRoleRepo, tr *mockTenantRepo, cr *mockClientRepo)
		// expectPreTx sets the SQL the method runs before it opens its transaction.
		expectPreTx func(mock sqlmock.Sqlmock)
		// expectSQL sets the SQL the method runs before it emits; Begin is set by the loop.
		expectSQL func(mock sqlmock.Sqlmock)
		call      func(svc UserService) error
	}{
		{
			name:      "Create",
			eventType: event.EventTypeUserCreated,
			setup: func(ur *mockUserRepo, rr *mockRoleRepo, tr *mockTenantRepo, cr *mockClientRepo) {
				tr.findByUUIDFn = func(any, ...string) (*Tenant, error) { return &Tenant{TenantID: 1}, nil }
				calls := 0
				ur.findByUUIDFn = func(any, ...string) (*User, error) {
					calls++
					if calls == 1 {
						return userWithAccess(2, 1), nil
					}
					return &User{UserUUID: uid, Username: "user"}, nil
				}
				ur.createFn = func(u *User) (*User, error) { u.UserID = 10; return u, nil }
				cr.findDefaultByTenantIDFn = func(int64) (*Client, error) { return &Client{ClientID: 1}, nil }
				rr.findPaginatedFn = func(RoleRepositoryGetFilter) (*PaginationResult[Role], error) {
					return &PaginationResult[Role]{Data: []Role{{RoleID: 1}}}, nil
				}
			},
			expectSQL: func(sqlmock.Sqlmock) {},
			call: func(svc UserService) error {
				_, err := svc.Create(context.Background(), "user", nil, nil, "P@ssW0rd1Long", "active", nil, tenantUUID, actorUUID)
				return err
			},
		},
		{
			name:      "Update",
			eventType: event.EventTypeUserUpdated,
			setup: func(ur *mockUserRepo, _ *mockRoleRepo, _ *mockTenantRepo, _ *mockClientRepo) {
				ur.findByUUIDFn = targetThenActor(&User{UserID: 1, Username: "u", Status: shared.StatusActive, UserIdentities: []UserIdentity{{TenantID: 1, Tenant: &Tenant{TenantID: 1}}}})
			},
			// A renamed user is evicted before the event is written.
			expectSQL: expectCredentialRevocation,
			call: func(svc UserService) error {
				_, err := svc.Update(context.Background(), uid, 1, "renamed", nil, nil, shared.StatusActive, nil, actorUUID)
				return err
			},
		},
		{
			name:      "SetStatus",
			eventType: event.EventTypeUserStatusChanged,
			setup: func(ur *mockUserRepo, _ *mockRoleRepo, _ *mockTenantRepo, _ *mockClientRepo) {
				ur.findByUUIDFn = targetThenActor(inTenant())
			},
			expectSQL: expectCredentialRevocation,
			call: func(svc UserService) error {
				_, err := svc.SetStatus(context.Background(), uid, 1, "inactive", actorUUID)
				return err
			},
		},
		{
			name:      "DeleteByUUID",
			eventType: event.EventTypeUserDeleted,
			setup: func(ur *mockUserRepo, _ *mockRoleRepo, _ *mockTenantRepo, _ *mockClientRepo) {
				ur.findByUUIDFn = targetThenActor(inTenant())
			},
			// The delete first reads the user's memberships outside the transaction.
			expectPreTx: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery(`SELECT .+ FROM "tenant_members"`).WillReturnRows(sqlmock.NewRows([]string{"tenant_id", "is_system"}))
			},
			expectSQL: func(mock sqlmock.Sqlmock) {
				mock.ExpectExec(`DELETE FROM user_identities`).WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectExec(`UPDATE user_sessions`).WillReturnResult(sqlmock.NewResult(0, 0))
				mock.ExpectExec(`UPDATE oauth_refresh_tokens`).WillReturnResult(sqlmock.NewResult(0, 0))
			},
			call: func(svc UserService) error {
				_, err := svc.DeleteByUUID(context.Background(), uid, 1, actorUUID)
				return err
			},
		},
		{
			name:      "AssignUserRoles",
			eventType: event.EventTypeUserRoleAssigned,
			setup: func(ur *mockUserRepo, rr *mockRoleRepo, _ *mockTenantRepo, _ *mockClientRepo) {
				ur.findByUUIDFn = func(any, ...string) (*User, error) {
					return &User{UserID: 1, UserUUID: uid, UserIdentities: []UserIdentity{{TenantID: 1}}}, nil
				}
				rr.findByUUIDFn = func(any, ...string) (*Role, error) { return &Role{RoleID: 5, TenantID: 1}, nil }
			},
			expectSQL: func(sqlmock.Sqlmock) {},
			call: func(svc UserService) error {
				_, err := svc.AssignUserRoles(context.Background(), uid, []uuid.UUID{roleUUID}, 1, actorUUID)
				return err
			},
		},
		{
			name:      "RemoveUserRole",
			eventType: event.EventTypeUserRoleRemoved,
			setup: func(ur *mockUserRepo, rr *mockRoleRepo, _ *mockTenantRepo, _ *mockClientRepo) {
				ur.findByUUIDFn = func(any, ...string) (*User, error) {
					return &User{UserID: 1, UserUUID: uid, UserIdentities: []UserIdentity{{TenantID: 1}}}, nil
				}
				rr.findByUUIDFn = func(any, ...string) (*Role, error) { return &Role{RoleID: 5, TenantID: 1}, nil }
			},
			expectSQL: func(sqlmock.Sqlmock) {},
			call: func(svc UserService) error {
				_, err := svc.RemoveUserRole(context.Background(), uid, roleUUID, 1, actorUUID)
				return err
			},
		},
	}

	for _, tc := range cases {
		newSvc := func(t *testing.T, events *mockEventService) (UserService, sqlmock.Sqlmock) {
			ur, ui, urr, rr, tr, idp, cr := defaultMocks()
			tc.setup(ur, rr, tr, cr)
			_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
			svc.(*userService).eventService = events
			if tc.expectPreTx != nil {
				tc.expectPreTx(mock)
			}
			return svc, mock
		}

		t.Run(tc.name+" emits "+tc.eventType+" and commits", func(t *testing.T) {
			events := &mockEventService{}
			svc, mock := newSvc(t, events)
			mock.ExpectBegin()
			tc.expectSQL(mock)
			mock.ExpectCommit()

			require.NoError(t, tc.call(svc))
			assert.Equal(t, []string{tc.eventType}, events.emitted)
			assert.NoError(t, mock.ExpectationsWereMet())
		})

		t.Run(tc.name+" emit error rolls back and is returned", func(t *testing.T) {
			events := &mockEventService{emitFn: func(*event.IntegrationEvent) (*event.IntegrationEvent, error) { return nil, errEmit }}
			svc, mock := newSvc(t, events)
			mock.ExpectBegin()
			tc.expectSQL(mock)
			mock.ExpectRollback()

			require.ErrorIs(t, tc.call(svc), errEmit)
			assert.Equal(t, []string{tc.eventType}, events.emitted)
			assert.NoError(t, mock.ExpectationsWereMet(), "the transaction rolls back, never commits")
		})
	}
}
