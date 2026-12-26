package client

import (
	"context"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	authv1 "github.com/maintainerd/maintainerd-auth/api/gen/maintainerd/auth/v1"
	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// ===========================================================================
// gRPC handler: service binding + the service-principal actor path
// ===========================================================================

// grpcServiceCallerCtx mirrors what the gRPC interceptor installs for a BARE
// service-principal token (e.g. the core orchestrator's client_credentials
// token): verified claims carrying a `svc` name and a tenant, and NO user in
// the auth context — there is no on_behalf_of human to resolve.
func grpcServiceCallerCtx(tenantID int64, serviceName string) context.Context {
	// Like the interceptor, install the principal (and so the request scope), the
	// cross-tenant policy (tenant 2 is root; it allows any target) and a call
	// authorizer whose policy allows any target.
	ctx := middleware.WithAuthContextValue(middleware.ContextWithJWTClaims(context.Background(), &middleware.JWTClaims{
		TenantID: tenantID,
		Service:  serviceName,
		Sub:      serviceName,
	}), &authctx.AuthContext{Tenant: &authctx.AuthTenant{TenantID: tenantID}})
	ctx = middleware.WithCrossTenantPolicy(ctx, middleware.FixedCrossTenantPolicy{RootID: 2}, true)
	return middleware.WithGRPCCallAuthorizer(ctx, middleware.GRPCCallAuthorizer{
		Action:   "client:create",
		Resource: func(context.Context, string) error { return nil },
	})
}

func TestClientGRPCHandler_ServiceBinding(t *testing.T) {
	resolver := &mockClientTenantResolver{} // resolves every tenant to TenantID 1
	tenantUUID := uuid.New()
	svcUUID := uuid.NewString()
	now := time.Now()

	boundResult := ClientServiceDataResult{
		ClientUUID:  uuid.New(),
		Name:        "core-agent",
		DisplayName: "Core Agent Client",
		ClientType:  shared.ClientTypeM2M,
		Status:      "active",
		ServiceUUID: &svcUUID,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	boundCreate := &ClientCreateServiceResult{
		Client:           &boundResult,
		ClientIdentifier: "client-id-123",
		PlaintextSecret:  "secret-123",
	}

	validCreateReq := func() *authv1.CreateClientRequest {
		id := svcUUID
		return &authv1.CreateClientRequest{
			TenantId:    tenantUUID.String(),
			Name:        "core-agent",
			DisplayName: "Core Agent Client",
			ClientType:  shared.ClientTypeM2M,
			Domain:      "svc.example.com",
			Status:      "active",
			ServiceId:   &id,
		}
	}

	t.Run("human actor: the binding travels to the service and the response exposes it", func(t *testing.T) {
		var gotActor ClientActor
		var gotService *string
		svc := &testClientService{
			createFn: func(_ context.Context, _ int64, _, _, _, _ string, _ datatypes.JSON, _ string, _ string, _ *uuid.UUID, _ bool, _ *string, _ *string, _ *bool, _ *bool, actor ClientActor, serviceUUID *string) (*ClientCreateServiceResult, error) {
				gotActor, gotService = actor, serviceUUID
				return boundCreate, nil
			},
		}
		h := NewClientGRPCHandler(resolver, svc)
		res, err := h.CreateClient(grpcCallerCtx(1), validCreateReq())
		require.NoError(t, err)
		require.NotNil(t, gotService)
		assert.Equal(t, svcUUID, *gotService)
		require.NotNil(t, gotActor.UserUUID, "a token naming a user stays attributed to that user")
		assert.Empty(t, gotActor.ServiceName)
		assert.Equal(t, svcUUID, res.Client.GetServiceId(), "the response must expose the binding for get-or-create convergence")
	})

	t.Run("service principal: m2m + service-bound create succeeds with no user attribution", func(t *testing.T) {
		var gotActor ClientActor
		svc := &testClientService{
			createFn: func(_ context.Context, _ int64, _, _, _, _ string, _ datatypes.JSON, _ string, _ string, _ *uuid.UUID, _ bool, _ *string, _ *string, _ *bool, _ *bool, actor ClientActor, _ *string) (*ClientCreateServiceResult, error) {
				gotActor = actor
				return boundCreate, nil
			},
		}
		h := NewClientGRPCHandler(resolver, svc)
		res, err := h.CreateClient(grpcServiceCallerCtx(1, "core"), validCreateReq())
		require.NoError(t, err)
		assert.Nil(t, gotActor.UserUUID, "no user may be fabricated for a machine actor")
		assert.Equal(t, "core", gotActor.ServiceName)
		assert.Equal(t, svcUUID, res.Client.GetServiceId())
	})

	// A lone service token must not be able to mint an UNBOUND credential —
	// the binding is what scopes what the new client can act as.
	t.Run("service principal without a binding is refused with the original error", func(t *testing.T) {
		h := NewClientGRPCHandler(resolver, &testClientService{})
		req := validCreateReq()
		req.ServiceId = nil
		_, err := h.CreateClient(grpcServiceCallerCtx(1, "core"), req)
		assertGRPCErrCode(t, err, codes.PermissionDenied)
		assert.Contains(t, status.Convert(err).Message(), "requires a user principal",
			"the refusal must be the same one the user-actor path always produced")
	})

	// A lone service token must not be able to mint a USER-FACING client either.
	t.Run("service principal with a non-m2m type is refused", func(t *testing.T) {
		h := NewClientGRPCHandler(resolver, &testClientService{})
		req := validCreateReq()
		req.ClientType = shared.ClientTypeSPA
		_, err := h.CreateClient(grpcServiceCallerCtx(1, "core"), req)
		assertGRPCErrCode(t, err, codes.PermissionDenied)
		assert.Contains(t, status.Convert(err).Message(), "requires a user principal")
	})

	// Tenant safety: even a SYSTEM-tenant machine token — which resolveTenant
	// would wave through for a user actor — may not provision clients into
	// another tenant on the bare service-actor path.
	t.Run("service principal from tenant A targeting tenant B is refused", func(t *testing.T) {
		h := NewClientGRPCHandler(resolver, &testClientService{})
		_, err := h.CreateClient(grpcServiceCallerCtx(2, "core"), validCreateReq()) // target resolves to tenant 1
		assertGRPCErrCode(t, err, codes.PermissionDenied)
		assert.Contains(t, status.Convert(err).Message(), "own tenant")
	})

	t.Run("update: an absent service_id means unchanged, an explicit one travels through", func(t *testing.T) {
		var gotService *string
		clientResult := boundResult
		svc := &testClientService{
			updateFn: func(_ context.Context, _ uuid.UUID, _ int64, _, _, _, _ string, _ datatypes.JSON, _ string, _ *uuid.UUID, _ *bool, _ *bool, _ *string, _ *string, _ *bool, _ *bool, _ ClientActor, serviceUUID *string) (*ClientServiceDataResult, error) {
				gotService = serviceUUID
				return &clientResult, nil
			},
		}
		h := NewClientGRPCHandler(resolver, svc)

		base := &authv1.UpdateClientRequest{
			TenantId:    tenantUUID.String(),
			ClientId:    boundResult.ClientUUID.String(),
			Name:        "core-agent",
			DisplayName: "Core Agent Client",
			ClientType:  shared.ClientTypeM2M,
			Domain:      "svc.example.com",
			Status:      "active",
		}
		_, err := h.UpdateClient(grpcCallerCtx(1), base)
		require.NoError(t, err)
		assert.Nil(t, gotService, "an absent field must reach the service as nil (= unchanged)")

		id := svcUUID
		base.ServiceId = &id
		_, err = h.UpdateClient(grpcCallerCtx(1), base)
		require.NoError(t, err)
		require.NotNil(t, gotService)
		assert.Equal(t, svcUUID, *gotService)
	})

	// An explicit empty string means "unbind" — a human may do that; a bare
	// service token may not strip the binding that scopes its own credential.
	t.Run("update: an empty service_id as a service principal is refused", func(t *testing.T) {
		h := NewClientGRPCHandler(resolver, &testClientService{})
		empty := ""
		_, err := h.UpdateClient(grpcServiceCallerCtx(1, "core"), &authv1.UpdateClientRequest{
			TenantId:    tenantUUID.String(),
			ClientId:    boundResult.ClientUUID.String(),
			Name:        "core-agent",
			DisplayName: "Core Agent Client",
			ClientType:  shared.ClientTypeM2M,
			Domain:      "svc.example.com",
			Status:      "active",
			ServiceId:   &empty,
		})
		assertGRPCErrCode(t, err, codes.PermissionDenied)
	})

	t.Run("toClientProto exposes the binding and omits it when unbound", func(t *testing.T) {
		proto := toClientProto(&boundResult)
		assert.Equal(t, svcUUID, proto.GetServiceId())

		unbound := boundResult
		unbound.ServiceUUID = nil
		assert.Nil(t, toClientProto(&unbound).ServiceId, "an unbound client must not report a binding")
	})
}

// ===========================================================================
// Service layer: the service-actor rules are enforced again (defense in depth)
// ===========================================================================

func serviceActorIdpRepo(tenantID int64) *mockIdentityProviderReader {
	return &mockIdentityProviderReader{
		findByUUIDFn: func(_ any, _ ...string) (*IdentityProvider, error) {
			return &IdentityProvider{IdentityProviderID: 1, TenantID: tenantID}, nil
		},
	}
}

func TestClientService_Create_ServiceActor(t *testing.T) {
	tenantID := int64(1)
	serviceUUID := uuid.New()

	newSvc := func(t *testing.T, clientRepo *mockClientRepo) (ClientService, sqlmock.Sqlmock) {
		gormDB, mock := newMockGormDB(t)
		// The user repo would fabricate an actor if consulted; returning nil
		// proves the service-actor path never looks a user up.
		userRepo := &mockActorReader{findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return nil, nil }}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, serviceActorIdpRepo(tenantID),
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, userRepo, nil, nil)
		return svc, mock
	}

	t.Run("refuses a non-m2m client", func(t *testing.T) {
		svc, mock := newSvc(t, &mockClientRepo{})
		mock.ExpectBegin()
		mock.ExpectRollback()
		id := serviceUUID.String()
		_, err := svc.Create(context.Background(), tenantID, "test", "Test", shared.ClientTypeSPA, "example.com", nil, "active", uuid.New().String(), nil, true, nil, nil, nil, nil, shared.ServiceActor("core"), &id)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "m2m client bound to a service")
	})

	t.Run("refuses a missing binding", func(t *testing.T) {
		svc, mock := newSvc(t, &mockClientRepo{})
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.Create(context.Background(), tenantID, "test", "Test", shared.ClientTypeM2M, "example.com", nil, "active", uuid.New().String(), nil, true, nil, nil, nil, nil, shared.ServiceActor("core"), nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "m2m client bound to a service")
	})

	// Fail closed: a zero actor is neither a user nor a service.
	t.Run("refuses an empty actor entirely", func(t *testing.T) {
		svc, mock := newSvc(t, &mockClientRepo{})
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.Create(context.Background(), tenantID, "test", "Test", shared.ClientTypeM2M, "example.com", nil, "active", uuid.New().String(), nil, true, nil, nil, nil, nil, ClientActor{}, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "requires an acting principal")
	})

	t.Run("creates a bound m2m client with NULL user attribution", func(t *testing.T) {
		created := clientWithIDP(tenantID)
		created.ClientType = shared.ClientTypeM2M
		clientRepo := &mockClientRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Client, error) { return created, nil },
		}
		svc, mock := newSvc(t, clientRepo)
		// resolveServiceBinding: iam answers the same tenant's active service.
		svc.(*clientService).services = activeService(t, serviceUUID, tenantID, false)
		mock.ExpectBegin()
		// The IdP connection rows carry NULL created_by/updated_by: there is no
		// user behind the mutation and none may be invented.
		mock.ExpectQuery(`SELECT \* FROM "client_identity_providers" WHERE \(client_id = \$1 AND identity_provider_id = \$2 AND deleted_at IS NULL\).*LIMIT \$3`).
			WithArgs(int64(1), int64(1), 1).
			WillReturnError(gorm.ErrRecordNotFound)
		mock.ExpectQuery(`INSERT INTO "client_identity_providers"`).
			WithArgs(sqlmock.AnyArg(), int64(1), int64(1), int64(1), true, true, 0, false, nil, nil, sqlmock.AnyArg(), sqlmock.AnyArg(), nil).
			WillReturnRows(sqlmock.NewRows([]string{"client_identity_provider_id"}).AddRow(int64(1)))
		mock.ExpectCommit()

		id := serviceUUID.String()
		res, err := svc.Create(context.Background(), tenantID, "core-agent", "Core Agent Client", shared.ClientTypeM2M, "svc.example.com", nil, "active", uuid.New().String(), nil, true, nil, nil, nil, nil, shared.ServiceActor("core"), &id)
		require.NoError(t, err)
		require.NotNil(t, res)
		require.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestClientService_Update_ServiceActor(t *testing.T) {
	tenantID := int64(1)
	cUUID := uuid.New()

	boundServiceID := int64(7)
	boundClient := func() *Client {
		c := clientWithIDP(tenantID)
		c.ClientType = shared.ClientTypeM2M
		c.ServiceID = &boundServiceID
		return c
	}

	newSvc := func(t *testing.T, clientRepo *mockClientRepo) (ClientService, sqlmock.Sqlmock) {
		gormDB, mock := newMockGormDB(t)
		userRepo := &mockActorReader{findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return nil, nil }}
		svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, serviceActorIdpRepo(tenantID),
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, userRepo, nil, nil)
		return svc, mock
	}

	t.Run("refuses changing the type away from m2m", func(t *testing.T) {
		clientRepo := &mockClientRepo{findByUUIDFn: func(_ any, _ ...string) (*Client, error) { return boundClient(), nil }}
		svc, mock := newSvc(t, clientRepo)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.Update(context.Background(), cUUID, tenantID, "test", "Test Name", shared.ClientTypeTraditional, "ex.com", nil, "active", nil, nil, nil, nil, nil, nil, nil, shared.ServiceActor("core"), nil, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "away from m2m")
	})

	t.Run("refuses unbinding via an explicit empty string", func(t *testing.T) {
		clientRepo := &mockClientRepo{findByUUIDFn: func(_ any, _ ...string) (*Client, error) { return boundClient(), nil }}
		svc, mock := newSvc(t, clientRepo)
		mock.ExpectBegin()
		mock.ExpectRollback()
		empty := ""
		_, err := svc.Update(context.Background(), cUUID, tenantID, "test", "Test Name", shared.ClientTypeM2M, "ex.com", nil, "active", nil, nil, nil, nil, nil, nil, nil, shared.ServiceActor("core"), nil, &empty)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "cannot unbind")
	})

	t.Run("refuses updating an UNBOUND client with no binding in the request", func(t *testing.T) {
		unbound := clientWithIDP(tenantID)
		unbound.ClientType = shared.ClientTypeM2M
		clientRepo := &mockClientRepo{findByUUIDFn: func(_ any, _ ...string) (*Client, error) { return unbound, nil }}
		svc, mock := newSvc(t, clientRepo)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.Update(context.Background(), cUUID, tenantID, "test", "Test Name", shared.ClientTypeM2M, "ex.com", nil, "active", nil, nil, nil, nil, nil, nil, nil, shared.ServiceActor("core"), nil, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "bound to a service")
	})

	t.Run("keeps an already-bound client updatable with the binding omitted", func(t *testing.T) {
		clientRepo := &mockClientRepo{findByUUIDFn: func(_ any, _ ...string) (*Client, error) { return boundClient(), nil }}
		svc, mock := newSvc(t, clientRepo)
		mock.ExpectBegin()
		mock.ExpectCommit()
		res, err := svc.Update(context.Background(), cUUID, tenantID, "test", "Test Name", shared.ClientTypeM2M, "ex.com", nil, "active", nil, nil, nil, nil, nil, nil, nil, shared.ServiceActor("core"), nil, nil)
		require.NoError(t, err)
		assert.NotNil(t, res)
	})
}

// The human unbind stays a human capability: an explicit empty string clears the
// binding (resolveServiceBinding returns nil for it), which is what the console
// sends to detach a credential from its service.
func TestClientService_Update_HumanUnbindsWithEmptyString(t *testing.T) {
	tenantID := int64(1)
	cUUID := uuid.New()
	actorUUID := uuid.New()

	boundServiceID := int64(7)
	c := clientWithIDP(tenantID)
	c.ClientType = shared.ClientTypeM2M
	c.ServiceID = &boundServiceID

	var saved *Client
	clientRepo := &mockClientRepo{
		findByUUIDFn: func(_ any, _ ...string) (*Client, error) { return c, nil },
		createOrUpdateFn: func(e *Client) (*Client, error) {
			saved = e
			return e, nil
		},
	}
	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectCommit()
	svc := newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, serviceActorIdpRepo(tenantID),
		&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
		&mockAPIReader{}, actorReader(tenantID), nil, nil)

	empty := ""
	_, err := svc.Update(context.Background(), cUUID, tenantID, "test", "Test Name", shared.ClientTypeM2M, "ex.com", nil, "active", nil, nil, nil, nil, nil, nil, nil, shared.UserActor(actorUUID), nil, &empty)
	require.NoError(t, err)
	require.NotNil(t, saved)
	assert.Nil(t, saved.ServiceID, "an explicit empty string must clear the binding")
}

// IAM-025: binding a client to a service hands it the service's whole policy
// bundle, so a human may only bind to a non-system service whose allow actions
// they already hold. Service principals are covered by the PDP (tests above).
func TestClientService_Create_HumanServiceBindingContainment(t *testing.T) {
	const tenantID = int64(1)
	serviceUUID := uuid.New()
	actorUUID := uuid.New()

	newSvc := func(t *testing.T, held []string, docs [][]byte, isSystem bool) (ClientService, sqlmock.Sqlmock) {
		gormDB, mock := newMockGormDB(t)
		svc := newTestClientService(gormDB, &mockClientRepo{}, &mockClientURIRepo{}, serviceActorIdpRepo(tenantID),
			&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
			&mockAPIReader{}, actorReader(tenantID), nil, nil)
		return withGrantAuthority(svc, &mockGrantAuthorityRepo{
			actorPermissionNamesFn: func(int64, int64) ([]string, error) { return held, nil },
			servicePolicyDocsFn: func(serviceID int64) ([][]byte, error) {
				assert.Equal(t, int64(7), serviceID)
				return docs, nil
			},
			serviceInTenantFn: activeService(t, serviceUUID, tenantID, isSystem).serviceInTenantFn,
		}), mock
	}
	expectService := func(mock sqlmock.Sqlmock) {
		mock.ExpectBegin()
		mock.ExpectRollback()
	}
	create := func(svc ClientService) error {
		id := serviceUUID.String()
		_, err := svc.Create(context.Background(), tenantID, "minted", "Minted", shared.ClientTypeM2M, "svc.example.com", nil, "active", uuid.New().String(), nil, true, nil, nil, nil, nil, shared.UserActor(actorUUID), &id)
		return err
	}

	t.Run("refuses a system service such as the control service", func(t *testing.T) {
		svc, mock := newSvc(t, nil, nil, true)
		expectService(mock)
		err := create(svc)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "system service")
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("refuses a service whose policy allows an action the actor lacks", func(t *testing.T) {
		svc, mock := newSvc(t, []string{"client:create"},
			[][]byte{[]byte(`{"version":"v1","statement":[{"effect":"allow","action":["tenant:delete"],"resource":["*"]}]}`)}, false)
		expectService(mock)
		err := create(svc)
		require.Error(t, err)
		assert.Contains(t, err.Error(), `"tenant:delete"`)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("allows a service whose policy the actor already holds", func(t *testing.T) {
		svc, _ := newSvc(t, []string{"tenant:delete"},
			[][]byte{[]byte(`{"version":"v1","statement":[{"effect":"allow","action":["tenant:delete"],"resource":["*"]}]}`)}, false)
		actorID := int64(9)
		err := svc.(*clientService).assertServiceBindingWithinActorAuthority(context.Background(), &actorID, tenantID, &shared.ServiceRef{ServiceID: 7})
		require.NoError(t, err)
	})
}

// activeService fakes iam.ServiceService answering tenantID's active service 7.
func activeService(t *testing.T, serviceUUID uuid.UUID, tenantID int64, isSystem bool) *mockGrantAuthorityRepo {
	return &mockGrantAuthorityRepo{serviceInTenantFn: func(id uuid.UUID, tenant int64) (*shared.ServiceRef, error) {
		assert.Equal(t, serviceUUID, id)
		assert.Equal(t, tenantID, tenant)
		return &shared.ServiceRef{ServiceID: 7, Status: shared.StatusActive, IsSystem: isSystem}, nil
	}}
}

// ===========================================================================
// Granting a service client its API and permissions (ECO-043)
// ===========================================================================

func TestClientGRPCHandler_GrantActor(t *testing.T) {
	tenantUUID, clientUUID, apiUUID, permUUID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	svc := &testClientService{
		addClientAPIsFn: func(context.Context, int64, uuid.UUID, []uuid.UUID) error { return nil },
		addClientAPIPermissionsFn: func(context.Context, int64, uuid.UUID, uuid.UUID, []uuid.UUID) error {
			return nil
		},
	}
	h := NewClientGRPCHandler(&mockClientTenantResolver{}, svc) // resolves every tenant to TenantID 1

	for name, call := range map[string]func(context.Context) error{
		"AddClientAPIs": func(ctx context.Context) error {
			_, err := h.AddClientAPIs(ctx, &authv1.AddClientAPIsRequest{TenantId: tenantUUID, ClientId: clientUUID, ApiIds: []string{apiUUID}})
			return err
		},
		"AddClientAPIPermissions": func(ctx context.Context) error {
			_, err := h.AddClientAPIPermissions(ctx, &authv1.AddClientAPIPermissionsRequest{TenantId: tenantUUID, ClientId: clientUUID, ApiId: apiUUID, PermissionIds: []string{permUUID}})
			return err
		},
	} {
		t.Run(name+": a service principal acts as itself", func(t *testing.T) {
			svc.grantActor = ClientActor{}
			require.NoError(t, call(grpcServiceCallerCtx(1, "core")))
			assert.Equal(t, shared.ServiceActor("core"), svc.grantActor)
		})
		t.Run(name+": a delegated user stays the actor", func(t *testing.T) {
			svc.grantActor = ClientActor{}
			user := uuid.New()
			require.NoError(t, call(grpcCallerCtxAs(1, user)))
			assert.Equal(t, shared.UserActor(user), svc.grantActor)
		})
		t.Run(name+": a service principal of another tenant is refused", func(t *testing.T) {
			svc.grantActor = ClientActor{}
			err := call(grpcServiceCallerCtx(2, "core"))
			assertGRPCErrCode(t, err, codes.PermissionDenied)
			assert.Contains(t, status.Convert(err).Message(), "own tenant")
			assert.Equal(t, ClientActor{}, svc.grantActor, "the service layer is never reached")
		})
	}
}

func TestClientService_Grants_ServiceActor(t *testing.T) {
	const tenantID = int64(1)
	cUUID, apiUUID, permUUID := uuid.New(), uuid.New(), uuid.New()
	boundServiceID := int64(7)
	target := func(edit func(*Client)) *Client {
		c := &Client{ClientID: 1, TenantID: tenantID, ClientType: shared.ClientTypeM2M, ServiceID: &boundServiceID, Tenant: &Tenant{TenantID: tenantID, Name: "acme"}}
		if edit != nil {
			edit(c)
		}
		return c
	}

	// build returns the service and the number of grant rows it wrote.
	build := func(t *testing.T, c *Client, commits bool) (ClientService, *int) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		if commits {
			mock.ExpectCommit()
		} else {
			mock.ExpectRollback()
		}
		written := 0
		clientRepo := &mockClientRepo{findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Client, error) { return c, nil }}
		caRepo := &mockClientAPIRepo{
			findByClientUUIDAndAPIUUIDFn: func(_, _ uuid.UUID) (*ClientAPI, error) { return &ClientAPI{ClientAPIID: 1}, nil },
			createFn:                     func(ca *ClientAPI) (*ClientAPI, error) { written++; return ca, nil },
		}
		cpRepo := &mockClientPermissionRepo{createFn: func(cp *ClientPermission) (*ClientPermission, error) { written++; return cp, nil }}
		permRepo := &mockPermissionReader{findByUUIDFn: func(any, ...string) (*Permission, error) {
			return &Permission{PermissionID: 1, TenantID: tenantID, Name: "storage:object:read"}, nil
		}}
		apiRepo := &mockAPIReader{findByUUIDFn: func(any, ...string) (*API, error) { return &API{APIID: 1, TenantID: tenantID}, nil }}
		// No user exists: a service principal must never be resolved to one.
		noUser := &mockActorReader{findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return nil, nil }}
		return newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
			permRepo, cpRepo, caRepo, &mockClientRoleRepo{}, &mockRoleReader{}, apiRepo, noUser, nil, nil), &written
	}
	addAPIs := func(ctx context.Context, svc ClientService, actor ClientActor) error {
		return svc.AddClientAPIs(ctx, tenantID, cUUID, []uuid.UUID{apiUUID}, actor)
	}
	addPermissions := func(ctx context.Context, svc ClientService, actor ClientActor) error {
		return svc.AddClientAPIPermissions(ctx, tenantID, cUUID, apiUUID, []uuid.UUID{permUUID}, actor)
	}
	grants := map[string]func(context.Context, ClientService, ClientActor) error{"APIs": addAPIs, "permissions": addPermissions}
	allowAll := grpcServiceCallerCtx(tenantID, "core")

	for name, grant := range grants {
		t.Run(name+": the service client is granted", func(t *testing.T) {
			svc, written := build(t, target(nil), true)
			require.NoError(t, grant(allowAll, svc, shared.ServiceActor("core")))
			assert.Equal(t, 1, *written)
		})
		for label, tc := range map[string]struct {
			client *Client
			want   string
		}{
			"a login client":        {target(func(c *Client) { c.ClientType = shared.ClientTypeSPA }), "m2m client bound to a service"},
			"an unbound m2m client": {target(func(c *Client) { c.ServiceID = nil }), "m2m client bound to a service"},
			"a system client":       {target(func(c *Client) { c.IsSystem = true }), "system auth client"},
			"another tenant's":      {nil, "not found"},
		} {
			t.Run(name+": refused for "+label, func(t *testing.T) {
				svc, written := build(t, tc.client, false)
				require.ErrorContains(t, grant(allowAll, svc, shared.ServiceActor("core")), tc.want)
				assert.Zero(t, *written)
			})
		}
		t.Run(name+": refused with no principal", func(t *testing.T) {
			svc, written := build(t, target(nil), false)
			require.ErrorContains(t, grant(allowAll, svc, ClientActor{}), "acting principal")
			assert.Zero(t, *written)
		})
	}

	// A client's permissions reach its tokens, so the grant is bounded by the
	// service's own policy, one permission at a time (IAM-013).
	t.Run("permissions: the policy is asked about each permission", func(t *testing.T) {
		var asked []string
		ctx := middleware.WithGRPCCallAuthorizer(allowAll, middleware.GRPCCallAuthorizer{
			Action: "client:api:permission:create",
			Resource: func(_ context.Context, res string) error {
				asked = append(asked, res)
				return status.Error(codes.PermissionDenied, "no")
			},
		})
		svc, written := build(t, target(nil), false)
		require.ErrorContains(t, addPermissions(ctx, svc, shared.ServiceActor("core")), `may not grant "storage:object:read"`)
		assert.Equal(t, []string{"mrn:auth:acme::permission/storage:object:read"}, asked)
		assert.Zero(t, *written)
	})
	t.Run("permissions: no authorizer fails closed", func(t *testing.T) {
		svc, written := build(t, target(nil), false)
		require.ErrorContains(t, addPermissions(context.Background(), svc, shared.ServiceActor("core")), "its policy does not allow it")
		assert.Zero(t, *written)
	})
}
