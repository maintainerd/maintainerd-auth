package client

import (
	"context"
	"errors"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/event"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ADR-0005: each client mutation emits its integration event inside its own
// transaction (Emit reads the tx from ctx). The event is written with the
// change, and a failed Emit rolls the change back and is returned.
func TestClientService_EmitsIntegrationEventInTx(t *testing.T) {
	tenantID := int64(1)
	actorUUID := uuid.New()
	cUUID := uuid.New()
	errEmit := errors.New("outbox write failed")

	actorRepo := func() *mockActorReader {
		return &mockActorReader{findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return actorUser(tenantID), nil }}
	}
	cases := []struct {
		name      string
		eventType string
		// expectWrites sets the SQL the method runs before it emits.
		expectWrites func(mock sqlmock.Sqlmock)
		clientRepo   func() *mockClientRepo
		idpRepo      *mockIdentityProviderRepo
		call         func(svc ClientService) error
	}{
		{
			name:         "Create",
			eventType:    event.EventTypeClientCreated,
			expectWrites: expectClientIdentityProviderConnectionInsert,
			clientRepo: func() *mockClientRepo {
				created := clientWithIDP(tenantID)
				return &mockClientRepo{findByUUIDFn: func(_ any, _ ...string) (*Client, error) { return created, nil }}
			},
			idpRepo: &mockIdentityProviderRepo{
				findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) {
					return &IdentityProvider{IdentityProviderID: 1, Tenant: &Tenant{TenantID: tenantID, IsSystem: true}}, nil
				},
			},
			call: func(svc ClientService) error {
				_, err := svc.Create(context.Background(), tenantID, "test", "Test", "public", "example.com", nil, "active", uuid.New().String(), nil, true, nil, nil, nil, nil, UserActor(actorUUID), nil)
				return err
			},
		},
		{
			name:         "Update",
			eventType:    event.EventTypeClientUpdated,
			expectWrites: func(sqlmock.Sqlmock) {},
			clientRepo: func() *mockClientRepo {
				c := clientWithIDP(tenantID)
				return &mockClientRepo{findByUUIDFn: func(_ any, _ ...string) (*Client, error) { return c, nil }}
			},
			call: func(svc ClientService) error {
				_, err := svc.Update(context.Background(), cUUID, tenantID, "test", "Test", "pub", "ex.com", nil, "active", nil, testBoolPtr(true), nil, nil, nil, nil, nil, UserActor(actorUUID), nil, nil)
				return err
			},
		},
		{
			name:         "SetStatusByUUID",
			eventType:    event.EventTypeClientStatusChanged,
			expectWrites: func(sqlmock.Sqlmock) {},
			clientRepo: func() *mockClientRepo {
				return &mockClientRepo{findByUUIDFn: func(_ any, _ ...string) (*Client, error) { return clientWithIDP(tenantID), nil }}
			},
			call: func(svc ClientService) error {
				_, err := svc.SetStatusByUUID(context.Background(), cUUID, tenantID, "inactive", actorUUID)
				return err
			},
		},
		{
			name:      "DeleteByUUID",
			eventType: event.EventTypeClientDeleted,
			expectWrites: func(mock sqlmock.Sqlmock) {
				mock.ExpectExec(`DELETE FROM "client_permissions"`).WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectExec(`UPDATE "client_uris" SET "deleted_at"=`).WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectExec(`UPDATE "client_identity_providers" SET "deleted_at"=`).WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectExec(`DELETE FROM "client_apis"`).WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectExec(`DELETE FROM "client_roles"`).WillReturnResult(sqlmock.NewResult(0, 1))
			},
			clientRepo: func() *mockClientRepo {
				return &mockClientRepo{findByUUIDFn: func(_ any, _ ...string) (*Client, error) { return clientWithIDP(tenantID), nil }}
			},
			call: func(svc ClientService) error {
				_, err := svc.DeleteByUUID(context.Background(), cUUID, tenantID, actorUUID)
				return err
			},
		},
		{
			name:         "RotateSecret",
			eventType:    event.EventTypeClientSecretRotated,
			expectWrites: func(sqlmock.Sqlmock) {},
			clientRepo: func() *mockClientRepo {
				return &mockClientRepo{findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Client, error) {
					return &Client{ClientID: 1, ClientUUID: cUUID, TenantID: tenantID}, nil
				}}
			},
			call: func(svc ClientService) error {
				_, err := svc.RotateSecret(context.Background(), cUUID, tenantID, actorUUID, 0)
				return err
			},
		},
	}

	for _, tc := range cases {
		idpRepo := tc.idpRepo
		if idpRepo == nil {
			idpRepo = &mockIdentityProviderRepo{}
		}
		newSvc := func(t *testing.T, events *mockEventService) (ClientService, sqlmock.Sqlmock) {
			gormDB, mock := newMockGormDB(t)
			return newTestClientService(gormDB, tc.clientRepo(), &mockClientURIRepo{}, idpRepo,
				&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
				&mockAPIReader{}, actorRepo(), nil, events), mock
		}

		t.Run(tc.name+" emits "+tc.eventType+" and commits", func(t *testing.T) {
			events := &mockEventService{}
			svc, mock := newSvc(t, events)
			mock.ExpectBegin()
			tc.expectWrites(mock)
			mock.ExpectCommit()

			require.NoError(t, tc.call(svc))
			assert.Equal(t, []string{tc.eventType}, events.emitted)
			assert.NoError(t, mock.ExpectationsWereMet())
		})

		t.Run(tc.name+" emit error rolls back and is returned", func(t *testing.T) {
			events := &mockEventService{emitFn: func(*event.IntegrationEvent) (*event.IntegrationEvent, error) { return nil, errEmit }}
			svc, mock := newSvc(t, events)
			mock.ExpectBegin()
			tc.expectWrites(mock)
			mock.ExpectRollback()

			require.ErrorIs(t, tc.call(svc), errEmit)
			assert.Equal(t, []string{tc.eventType}, events.emitted)
			assert.NoError(t, mock.ExpectationsWereMet(), "the transaction rolls back, never commits")
		})
	}
}
