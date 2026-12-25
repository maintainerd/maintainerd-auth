package idp

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/event"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// failingEventService records the event it was asked to write and fails the
// write.
type failingEventService struct {
	err       error
	attempted []string
}

func (f *failingEventService) Emit(_ context.Context, e *event.IntegrationEvent) (*event.IntegrationEvent, error) {
	f.attempted = append(f.attempted, e.EventType)
	return nil, f.err
}
func (f *failingEventService) Shutdown() {}

// ADR-0005: the identity event is written in the link/unlink transaction, so a
// failed Emit fails the call and rolls the identity change back.
func TestFederationService_EmitErrorRollsBack(t *testing.T) {
	emitErr := errors.New("outbox down")
	identUUID := uuid.New()
	const userID = int64(7)
	external := UserIdentity{UserIdentityID: 10, UserIdentityUUID: identUUID, TenantID: 1, Provider: "google", UserID: userID}
	withPassword := &mockUserRepo{
		findByIDFn: func(any, ...string) (*User, error) {
			pw := "hash"
			return &User{UserID: userID, Password: &pw}, nil
		},
		findByUUIDFn: func(any, ...string) (*User, error) {
			return &User{UserID: userID, TenantID: 1}, nil
		},
	}

	t.Run("link", func(t *testing.T) {
		gdb, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		events := &failingEventService{err: emitErr}
		created := false
		svc := &federationService{
			audit: noopAudit(t),
			db:    gdb,
			userIdentityRepo: &mockFederationUserIdentityRepo{
				findByTenantAndSubFn: func(int64, string) (*UserIdentity, error) { return nil, nil },
				createFn: func(i *UserIdentity) (*UserIdentity, error) {
					created = true
					i.UserIdentityUUID = identUUID
					return i, nil
				},
			},
			eventService:     events,
			authEventService: &mockAuthEventService{},
		}

		dto, err := svc.attachResolvedIdentity(context.Background(), userID, activeOIDCProvider("idp-1"), "external-sub", IdentityMetadata{})
		require.ErrorIs(t, err, emitErr)
		assert.Contains(t, err.Error(), "failed to link identity")
		assert.Nil(t, dto)
		assert.True(t, created)
		assert.Equal(t, []string{event.EventTypeIdentityLinked}, events.attempted)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	unlinkSvc := func(t *testing.T, events *failingEventService) (*federationService, func() error) {
		gdb, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		return &federationService{
			audit:     noopAudit(t),
			samlStore: newFakeSAMLStore(),
			db:        gdb,
			userRepo:  withPassword,
			userIdentityRepo: &mockFederationUserIdentityRepo{
				findByUserIDFn: func(int64) ([]UserIdentity, error) { return []UserIdentity{external}, nil },
				deleteByIDFn:   func(any) error { return nil },
			},
			eventService:     events,
			authEventService: &mockAuthEventService{},
		}, mock.ExpectationsWereMet
	}

	t.Run("unlink", func(t *testing.T) {
		events := &failingEventService{err: emitErr}
		svc, met := unlinkSvc(t, events)

		err := svc.UnlinkIdentity(context.Background(), userID, identUUID.String())
		require.ErrorIs(t, err, emitErr)
		assert.Contains(t, err.Error(), "failed to unlink identity")
		assert.Equal(t, []string{event.EventTypeIdentityUnlinked}, events.attempted)
		assert.NoError(t, met())
	})

	t.Run("admin unlink", func(t *testing.T) {
		events := &failingEventService{err: emitErr}
		svc, met := unlinkSvc(t, events)

		err := svc.AdminUnlinkIdentity(context.Background(), 1, 42, uuid.New(), identUUID.String())
		require.ErrorIs(t, err, emitErr)
		assert.Contains(t, err.Error(), "failed to unlink identity")
		assert.Equal(t, []string{event.EventTypeIdentityUnlinked}, events.attempted)
		assert.NoError(t, met())
	})
}

// Both link flows (token and redirect) attach through attachResolvedIdentity,
// so each leaves one row in the provider's tenant. The redirect flow used to
// record tenant 0, which no tenant's audit log shows.
func TestFederationService_LinkRecordsInTheTenantsAuditLog(t *testing.T) {
	gdb, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectCommit()
	rec, audit := testAudit(t)
	svc := &federationService{
		audit: rec,
		db:    gdb,
		userIdentityRepo: &mockFederationUserIdentityRepo{
			findByTenantAndSubFn: func(int64, string) (*UserIdentity, error) { return nil, nil },
			createFn:             func(i *UserIdentity) (*UserIdentity, error) { return i, nil },
		},
		authEventService: &mockAuthEventService{},
	}
	_, err := svc.attachResolvedIdentity(context.Background(), 7, activeOIDCProvider("idp-1"), "external-sub", IdentityMetadata{})
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
	require.Len(t, audit.entries, 1)
	e := audit.entries[0]
	assert.Equal(t, "federated_identity.link", e.Action)
	assert.Equal(t, int64(1), e.TenantID)
	assert.Equal(t, "idp-1", e.ResourceID)
	assert.JSONEq(t, `{"after":{"provider":"google","provider_identifier":"idp-1"}}`, e.Changes)
}
