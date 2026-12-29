package client

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/event"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// captureAuditLogger keeps every audit row the service writes. With db set, it
// also notes whether each row was written inside the transaction ctx carries.
type captureAuditLogger struct {
	entries []auditlog.LogEntry
	db      *gorm.DB
	inTx    []bool
}

func (c *captureAuditLogger) Log(ctx context.Context, e auditlog.LogEntry) error {
	c.entries = append(c.entries, e)
	if c.db != nil {
		_, tx := database.Conn(ctx, c.db).Statement.ConnPool.(gorm.TxCommitter)
		c.inTx = append(c.inTx, tx)
	}
	return nil
}

// testAudit is the service's required recorder, capturing into the logger.
func testAudit(t *testing.T) (*auditlog.Recorder, *captureAuditLogger) {
	t.Helper()
	l := &captureAuditLogger{}
	rec, err := auditlog.NewRecorder(l, nil)
	require.NoError(t, err)
	return rec, l
}

// newTestClientService builds the service through its constructor with a
// discarding recorder, for tests that do not look at audit rows.
func newTestClientService(db *gorm.DB, clientRepo ClientRepository, clientURIRepo ClientURIRepository, providers IdentityProviderReader,
	permissions PermissionReader, clientPermissionRepo ClientPermissionRepository, clientAPIRepo ClientAPIRepository,
	clientRoleRepo ClientRoleRepository, roles RoleReader, apis APIReader, actors ActorReader, authEvents authevent.AuthEventService, eventService event.EventService) ClientService {
	rec, err := auditlog.NewRecorder(&captureAuditLogger{}, nil)
	if err != nil {
		panic(err)
	}
	svc, err := NewClientService(ClientServiceDeps{
		DB: db, ClientRepo: clientRepo, ClientURIRepo: clientURIRepo, Providers: providers, Brandings: &mockBrandingReader{},
		Permissions: permissions, ClientPermissionRepo: clientPermissionRepo, ClientAPIRepo: clientAPIRepo,
		ClientRoleRepo: clientRoleRepo, Roles: roles, APIs: apis, Actors: actors,
		AuthEvents: authEvents, EventService: eventService, Audit: rec,
	})
	if err != nil {
		panic(err)
	}
	return svc
}

// withAudit swaps in a capturing recorder on a built service.
func withAudit(t *testing.T, svc ClientService) (ClientService, *captureAuditLogger) {
	t.Helper()
	rec, l := testAudit(t)
	svc.(*clientService).audit = rec
	return svc, l
}

// ARC-002: audit is a required dependency, so a forgotten wiring fails at
// boot instead of silently recording nothing.
func TestNewClientService_RequiresAnAuditRecorder(t *testing.T) {
	_, err := NewClientService(ClientServiceDeps{})
	require.Error(t, err)

	rec, _ := testAudit(t)
	svc, err := NewClientService(ClientServiceDeps{Audit: rec})
	require.NoError(t, err)
	require.Same(t, rec, svc.(*clientService).audit)
}

// ARC-002: the service writes the client audit rows the handler used to, so
// every transport is audited; a refused or failed call writes none.
func TestClientService_RecordsAudit(t *testing.T) {
	cUUID, actorUUID, roleUUID := uuid.New(), uuid.New(), uuid.New()
	tenantID := int64(1)

	t.Run("set_status records the new status", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) { return clientWithIDP(tenantID), nil },
		}
		svc, rows := withAudit(t, newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, actorReader(tenantID), nil, nil))
		rows.db = gormDB
		_, err := svc.SetStatusByUUID(context.Background(), cUUID, tenantID, "inactive", actorUUID)
		require.NoError(t, err)
		require.Len(t, rows.entries, 1)
		// ADR-0005: the row is written inside the status change's transaction.
		assert.Equal(t, []bool{true}, rows.inTx)
		e := rows.entries[0]
		assert.Equal(t, tenantID, e.TenantID)
		assert.Equal(t, "set_status", e.Action)
		assert.Equal(t, "client", e.ResourceType)
		assert.Equal(t, cUUID.String(), e.ResourceID)
		assert.JSONEq(t, `{"before":{"status":"active"},"after":{"status":"inactive"}}`, e.Changes)
		assert.Equal(t, "success", e.Outcome)
	})

	t.Run("a failed set_status records nothing", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		clientRepo := &mockClientRepo{
			findByUUIDFn:     func(_ any, _ ...string) (*Client, error) { return clientWithIDP(tenantID), nil },
			createOrUpdateFn: func(_ *Client) (*Client, error) { return nil, errors.New("save err") },
		}
		svc, rows := withAudit(t, newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, actorReader(tenantID), nil, nil))
		_, err := svc.SetStatusByUUID(context.Background(), cUUID, tenantID, "inactive", actorUUID)
		require.Error(t, err)
		assert.Empty(t, rows.entries)
	})

	t.Run("set_logo records the logo before and after, and empty takes it away", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		saved := clientWithIDP(tenantID)
		old := "https://example.com/old.png"
		saved.LogoURI = &old
		clientRepo := &mockClientRepo{findByUUIDFn: func(_ any, _ ...string) (*Client, error) { return saved, nil }}
		svc, rows := withAudit(t, newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, actorReader(tenantID), nil, nil))
		res, err := svc.SetLogo(context.Background(), cUUID, tenantID, "", actorUUID)
		require.NoError(t, err)
		assert.Nil(t, saved.LogoURI)
		assert.Empty(t, res.LogoURI)
		require.Len(t, rows.entries, 1)
		assert.Equal(t, "set_logo", rows.entries[0].Action)
		assert.JSONEq(t, `{"before":{"logo_uri":"https://example.com/old.png"},"after":{"logo_uri":null}}`, rows.entries[0].Changes)
	})

	t.Run("set_logo refuses the application of the platform itself", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		system := clientWithIDP(tenantID)
		system.IsSystem = true
		clientRepo := &mockClientRepo{findByUUIDFn: func(_ any, _ ...string) (*Client, error) { return system, nil }}
		svc, rows := withAudit(t, newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, actorReader(tenantID), nil, nil))
		_, err := svc.SetLogo(context.Background(), cUUID, tenantID, "https://example.com/logo.png", actorUUID)
		require.Error(t, err)
		assert.Empty(t, rows.entries)
	})

	t.Run("create_uri names the URI just written", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		clientRepo := &mockClientRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Client, error) {
				return &Client{ClientID: 1, TenantID: tenantID}, nil
			},
		}
		uriUUID := uuid.New()
		uriRepo := &mockClientURIRepo{createOrUpdateFn: func(u *ClientURI) (*ClientURI, error) {
			u.ClientURIUUID = uriUUID
			return u, nil
		}}
		svc, rows := withAudit(t, newTestClientService(gormDB, clientRepo, uriRepo, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, actorReader(tenantID), nil, nil))
		rows.db = gormDB
		_, err := svc.CreateURI(context.Background(), cUUID, tenantID, "https://cb.test", shared.ClientURITypeRedirect, actorUUID)
		require.NoError(t, err)
		require.Len(t, rows.entries, 1)
		assert.Equal(t, []bool{true}, rows.inTx)
		e := rows.entries[0]
		assert.Equal(t, "create", e.Action)
		assert.Equal(t, "client_uri", e.ResourceType)
		assert.Equal(t, uriUUID.String(), e.ResourceID)
		assert.Contains(t, e.Changes, `"uri":"https://cb.test"`)
	})

	inTenantClient := &mockClientRepo{
		findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Client, error) {
			return &Client{ClientID: 10, TenantID: tenantID}, nil
		},
	}
	roleIn := func(tenant int64) *mockRoleReader {
		return &mockRoleReader{findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
			return &Role{RoleID: 20, TenantID: tenant}, nil
		}}
	}
	roleSvc := func(roles *mockRoleReader, clientRoles *mockClientRoleRepo) (ClientService, *captureAuditLogger) {
		gormDB, _ := newMockGormDB(t)
		return withAudit(t, withGrantAuthority(newTestClientService(gormDB, inTenantClient, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, clientRoles, roles,
			&mockAPIReader{}, actorReader(tenantID), nil, nil), &mockGrantAuthorityRepo{}))
	}

	t.Run("assign_role and remove_role record the role", func(t *testing.T) {
		svc, rows := roleSvc(roleIn(tenantID), &mockClientRoleRepo{
			assignRoleFn: func(int64, int64, *int64) (*ClientRole, error) { return &ClientRole{}, nil },
		})
		_, err := svc.AssignClientRole(context.Background(), cUUID, roleUUID, tenantID, actorUUID)
		require.NoError(t, err)
		require.NoError(t, svc.RemoveClientRole(context.Background(), cUUID, roleUUID, tenantID, actorUUID))
		require.Len(t, rows.entries, 2)
		assert.Equal(t, "assign_role", rows.entries[0].Action)
		assert.Equal(t, "remove_role", rows.entries[1].Action)
		for _, e := range rows.entries {
			assert.Equal(t, cUUID.String(), e.ResourceID)
			assert.JSONEq(t, `{"after":{"role_id":"`+roleUUID.String()+`"}}`, e.Changes)
		}
	})

	// IAM-035: a deactivated role cannot be assigned to a client.
	t.Run("an inactive role is refused and nothing is assigned or recorded", func(t *testing.T) {
		assigned := false
		inactive := roleIn(tenantID)
		inactive.inactive = true
		svc, rows := roleSvc(inactive, &mockClientRoleRepo{
			assignRoleFn: func(int64, int64, *int64) (*ClientRole, error) { assigned = true; return &ClientRole{}, nil },
		})
		_, err := svc.AssignClientRole(context.Background(), cUUID, roleUUID, tenantID, actorUUID)
		var verr *apperror.ValidationError
		require.ErrorAs(t, err, &verr)
		assert.False(t, assigned)
		assert.Empty(t, rows.entries)
	})

	t.Run("an unreadable role status fails closed", func(t *testing.T) {
		broken := roleIn(tenantID)
		broken.activeErr = errors.New("db")
		svc, _ := roleSvc(broken, &mockClientRoleRepo{})
		_, err := svc.AssignClientRole(context.Background(), cUUID, roleUUID, tenantID, actorUUID)
		require.Error(t, err)
	})

	t.Run("a refused or failed role change records nothing", func(t *testing.T) {
		svc, rows := roleSvc(roleIn(99), &mockClientRoleRepo{})
		_, err := svc.AssignClientRole(context.Background(), cUUID, roleUUID, tenantID, actorUUID)
		require.Error(t, err)
		require.Error(t, svc.RemoveClientRole(context.Background(), cUUID, roleUUID, tenantID, actorUUID))

		svc2, rows2 := roleSvc(roleIn(tenantID), &mockClientRoleRepo{
			assignRoleFn: func(int64, int64, *int64) (*ClientRole, error) { return nil, errors.New("db") },
			removeRoleFn: func(int64, int64) error { return errors.New("db") },
		})
		_, err = svc2.AssignClientRole(context.Background(), cUUID, roleUUID, tenantID, actorUUID)
		require.Error(t, err)
		require.Error(t, svc2.RemoveClientRole(context.Background(), cUUID, roleUUID, tenantID, actorUUID))
		assert.Empty(t, rows.entries)
		assert.Empty(t, rows2.entries)
	})
}
