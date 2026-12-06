package iam

import (
	"context"
	"errors"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/event"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

var errOutboxWrite = errors.New("outbox write failed")

// emitCase is one IAM mutation that emits its integration event inside the
// RunInTx transaction (ADR-0005).
type emitCase struct {
	name     string
	wantType string
	// expectSQL registers the statements the mutation runs inside the
	// transaction before it emits.
	expectSQL func(sqlmock.Sqlmock)
	run       func(db *gorm.DB, events event.EventService) error
}

// runEmitCases checks, for every case, that the event is emitted and committed
// with the mutation, and that a failed emit rolls the mutation back and is
// returned to the caller.
func runEmitCases(t *testing.T, cases []emitCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name+" emits inside the committed transaction", func(t *testing.T) {
			db, mock := newMockGormDB(t)
			mock.ExpectBegin()
			if tc.expectSQL != nil {
				tc.expectSQL(mock)
			}
			mock.ExpectCommit()
			events := &recordingEventService{}

			require.NoError(t, tc.run(db, events))
			require.Len(t, events.emitted, 1)
			assert.Equal(t, tc.wantType, events.emitted[0].EventType)
			assert.Equal(t, tenantID, events.emitted[0].TenantID)
			require.NoError(t, mock.ExpectationsWereMet())
		})

		t.Run(tc.name+" emit error rolls back", func(t *testing.T) {
			db, mock := newMockGormDB(t)
			mock.ExpectBegin()
			if tc.expectSQL != nil {
				tc.expectSQL(mock)
			}
			mock.ExpectRollback()
			events := &recordingEventService{err: errOutboxWrite}

			err := tc.run(db, events)
			require.ErrorIs(t, err, errOutboxWrite)
			require.Len(t, events.emitted, 1)
			assert.Equal(t, tc.wantType, events.emitted[0].EventType)
			require.NoError(t, mock.ExpectationsWereMet(), "no commit after a failed emit")
		})
	}
}

func TestServiceService_EmitInTransaction(t *testing.T) {
	svcUUID := uuid.New()
	polUUID := uuid.New()
	service := func() *Service {
		return &Service{ServiceID: 1, ServiceUUID: svcUUID, TenantID: tenantID, Name: "svc"}
	}
	newSvc := func(db *gorm.DB, events event.EventService, spRepo *mockServicePolicyRepo) ServiceService {
		return mustNewServiceService(ServiceServiceDeps{
			DB: db,
			ServiceRepo: &mockServiceRepo{
				findByUUIDFn: func(any, ...string) (*Service, error) { return service(), nil },
			},
			APIRepo:           &mockAPIRepo{},
			ServicePolicyRepo: spRepo,
			PolicyRepo: &mockPolicyRepo{
				findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Policy, error) {
					return &Policy{PolicyID: 2, PolicyUUID: polUUID}, nil
				},
			},
			EventService: events,
		})
	}

	runEmitCases(t, []emitCase{
		{
			name: "Create", wantType: event.EventTypeServiceCreated,
			run: func(db *gorm.DB, events event.EventService) error {
				_, err := newSvc(db, events, &mockServicePolicyRepo{}).Create(context.Background(), "svc", "Svc", "d", "v1", false, shared.StatusActive, tenantID)
				return err
			},
		},
		{
			name: "Update", wantType: event.EventTypeServiceUpdated,
			run: func(db *gorm.DB, events event.EventService) error {
				_, err := newSvc(db, events, &mockServicePolicyRepo{}).Update(context.Background(), svcUUID, tenantID, "svc", "Svc", "d", "v2", false, shared.StatusActive)
				return err
			},
		},
		{
			name: "SetStatusByUUID", wantType: event.EventTypeServiceStatusChanged,
			run: func(db *gorm.DB, events event.EventService) error {
				_, err := newSvc(db, events, &mockServicePolicyRepo{}).SetStatusByUUID(context.Background(), svcUUID, tenantID, shared.StatusInactive)
				return err
			},
		},
		{
			name: "DeleteByUUID", wantType: event.EventTypeServiceDeleted,
			expectSQL: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery(`SELECT "api_id" FROM "apis"`).WillReturnRows(sqlmock.NewRows([]string{"api_id"}))
			},
			run: func(db *gorm.DB, events event.EventService) error {
				_, err := newSvc(db, events, &mockServicePolicyRepo{}).DeleteByUUID(context.Background(), svcUUID, tenantID)
				return err
			},
		},
		{
			name: "AssignPolicy", wantType: event.EventTypeIAMServicePolicyAssigned,
			run: func(db *gorm.DB, events event.EventService) error {
				return newSvc(db, events, &mockServicePolicyRepo{
					findByServiceAndPolicyFn: func(int64, int64) (*ServicePolicy, error) { return nil, nil },
				}).AssignPolicy(context.Background(), svcUUID, polUUID, tenantID, nil)
			},
		},
		{
			name: "RemovePolicy", wantType: event.EventTypeIAMServicePolicyRemoved,
			run: func(db *gorm.DB, events event.EventService) error {
				return newSvc(db, events, &mockServicePolicyRepo{
					findByServiceAndPolicyFn: func(int64, int64) (*ServicePolicy, error) {
						return &ServicePolicy{ServicePolicyID: 3}, nil
					},
				}).RemovePolicy(context.Background(), svcUUID, polUUID, tenantID, nil)
			},
		},
	})
}

func TestAPIService_EmitInTransaction(t *testing.T) {
	apiUUID := uuid.New()
	svcUUID := uuid.New()
	api := func() *API {
		return &API{APIID: 1, APIUUID: apiUUID, TenantID: tenantID, ServiceID: 2, Name: "orders"}
	}
	newSvc := func(db *gorm.DB, events event.EventService) APIService {
		return mustNewAPIService(APIServiceDeps{
			DB: db,
			APIRepo: &mockAPIRepo{
				findByUUIDFn:            func(any, ...string) (*API, error) { return api(), nil },
				findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*API, error) { return api(), nil },
			},
			ServiceRepo: &mockServiceRepo{
				findByUUIDFn: func(any, ...string) (*Service, error) {
					return &Service{ServiceID: 2, ServiceUUID: svcUUID, TenantID: tenantID}, nil
				},
			},
			EventService: events,
		})
	}

	runEmitCases(t, []emitCase{
		{
			name: "Create", wantType: event.EventTypeAPICreated,
			run: func(db *gorm.DB, events event.EventService) error {
				_, err := newSvc(db, events).Create(context.Background(), tenantID, "orders", "Orders", "d", shared.StatusActive, false, svcUUID.String(), "urn:test:api:orders")
				return err
			},
		},
		{
			name: "Update", wantType: event.EventTypeAPIUpdated,
			run: func(db *gorm.DB, events event.EventService) error {
				_, err := newSvc(db, events).Update(context.Background(), apiUUID, tenantID, "orders", "Orders v2", "d", shared.StatusActive, svcUUID.String(), nil)
				return err
			},
		},
		{
			name: "SetStatusByUUID", wantType: event.EventTypeAPIStatusChanged,
			run: func(db *gorm.DB, events event.EventService) error {
				_, err := newSvc(db, events).SetStatusByUUID(context.Background(), apiUUID, tenantID, shared.StatusInactive)
				return err
			},
		},
		{
			name: "DeleteByUUID", wantType: event.EventTypeAPIDeleted,
			expectSQL: func(mock sqlmock.Sqlmock) {
				mock.ExpectExec(`UPDATE "permissions" SET "deleted_at"`).WillReturnResult(sqlmock.NewResult(0, 0))
			},
			run: func(db *gorm.DB, events event.EventService) error {
				_, err := newSvc(db, events).DeleteByUUID(context.Background(), apiUUID, tenantID)
				return err
			},
		},
	})
}

func TestPermissionService_EmitInTransaction(t *testing.T) {
	permUUID := uuid.New()
	apiUUID := uuid.New()
	perm := func() *Permission {
		return &Permission{PermissionID: 1, PermissionUUID: permUUID, TenantID: tenantID, Name: "orders:read", API: &API{APIID: 1, ServiceID: 2}}
	}
	newSvc := func(db *gorm.DB, events event.EventService) PermissionService {
		return mustNewPermissionService(PermissionServiceDeps{
			DB: db,
			PermissionRepo: &mockPermissionRepo{
				findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Permission, error) { return perm(), nil },
			},
			APIRepo: &mockAPIRepo{
				findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*API, error) {
					return &API{APIID: 1, APIUUID: apiUUID, ServiceID: 2, TenantID: tenantID}, nil
				},
			},
			RoleRepo:     &mockRoleRepo{},
			ClientRepo:   &mockClientRepo{},
			EventService: events,
		})
	}

	runEmitCases(t, []emitCase{
		{
			name: "Create", wantType: event.EventTypePermissionCreated,
			run: func(db *gorm.DB, events event.EventService) error {
				_, err := newSvc(db, events).Create(context.Background(), tenantID, "orders:read", "d", shared.StatusActive, false, apiUUID.String())
				return err
			},
		},
		{
			name: "Update", wantType: event.EventTypePermissionUpdated,
			run: func(db *gorm.DB, events event.EventService) error {
				_, err := newSvc(db, events).Update(context.Background(), permUUID, tenantID, "orders:write", "d", shared.StatusActive)
				return err
			},
		},
		{
			name: "DeleteByUUID", wantType: event.EventTypePermissionDeleted,
			run: func(db *gorm.DB, events event.EventService) error {
				_, err := newSvc(db, events).DeleteByUUID(context.Background(), permUUID, tenantID)
				return err
			},
		},
	})
}

func TestPolicyService_EmitInTransaction(t *testing.T) {
	policyUUID := uuid.New()
	doc := datatypes.JSON(`{"version":"v1","statement":[]}`)
	policy := func() *Policy {
		return &Policy{PolicyID: 1, PolicyUUID: policyUUID, TenantID: tenantID, Name: "old", Version: "v1", Status: shared.StatusActive, Document: doc}
	}
	newSvc := func(db *gorm.DB, events event.EventService) PolicyService {
		return mustNewPolicyService(PolicyServiceDeps{
			DB: db,
			PolicyRepo: &mockPolicyRepo{
				findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Policy, error) { return policy(), nil },
				findByNameAndVersionFn:  func(string, string, int64) (*Policy, error) { return nil, nil },
				updateByUUIDFn:          func(any, any) (*Policy, error) { return policy(), nil },
			},
			ServiceRepo:  &mockServiceRepo{},
			APIRepo:      &mockAPIRepo{},
			EventService: events,
		})
	}

	runEmitCases(t, []emitCase{
		{
			name: "Create", wantType: event.EventTypePolicyCreated,
			run: func(db *gorm.DB, events event.EventService) error {
				_, err := newSvc(db, events).Create(context.Background(), tenantID, "read-only", nil, nil, "v1", shared.StatusActive, false)
				return err
			},
		},
		{
			name: "Update", wantType: event.EventTypeIAMPolicyUpdated,
			run: func(db *gorm.DB, events event.EventService) error {
				_, err := newSvc(db, events).Update(context.Background(), policyUUID, tenantID, "new", nil, doc, "v1", shared.StatusActive, PolicyChangeContext{})
				return err
			},
		},
		{
			name: "DeleteByUUID", wantType: event.EventTypePolicyDeleted,
			run: func(db *gorm.DB, events event.EventService) error {
				_, err := newSvc(db, events).DeleteByUUID(context.Background(), policyUUID, tenantID)
				return err
			},
		},
	})
}

func TestRoleService_EmitInTransaction(t *testing.T) {
	roleUUID := uuid.New()
	actorUUID := uuid.New()

	runEmitCases(t, []emitCase{
		{
			name: "DeleteByUUID", wantType: event.EventTypeRoleDeleted,
			run: func(db *gorm.DB, events event.EventService) error {
				svc := mustNewRoleService(RoleServiceDeps{
					DB: db,
					RoleRepo: &mockRoleRepo{
						findByUUIDFn: func(any, ...string) (*Role, error) { return newRole(1, "admin", tenantID), nil },
					},
					PermissionRepo:     &mockPermissionRepo{},
					RolePermissionRepo: &mockRolePermissionRepo{},
					Actors: &mockActorReader{
						findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return roleActorUser(tenantID), nil },
					},
					TenantRepo:   &mockTenantRepo{},
					EventService: events,
				})
				_, err := svc.DeleteByUUID(context.Background(), roleUUID, tenantID, actorUUID)
				return err
			},
		},
	})
}
