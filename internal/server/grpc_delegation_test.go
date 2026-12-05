package server

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	authv1 "github.com/maintainerd/maintainerd-auth/internal/platform/gen/go/maintainerd/auth"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/maintainerd/maintainerd-auth/internal/user"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// fakeActorRepo is the narrow grpcActorResolver slice of the user
// repository, so the delegation rules can be exercised without a database.
type fakeActorRepo struct {
	actor    *user.User
	err      error
	lookedUp any
	calls    int
}

func (f *fakeActorRepo) FindByUUID(_ context.Context, id any, _ ...string) (*user.User, error) {
	f.calls++
	f.lookedUp = id
	return f.actor, f.err
}

// actorUser builds a user whose only identity lives in identityTenantID — the
// association ValidateTenantAccess reads to decide tenant membership.
func actorUser(userID int64, userUUID uuid.UUID, identityTenantID int64, identityTenantUUID uuid.UUID, status string) *user.User {
	return &user.User{
		UserID:   userID,
		UserUUID: userUUID,
		TenantID: identityTenantID,
		Email:    "actor@example.com",
		Status:   status,
		UserIdentities: []user.UserIdentity{{
			TenantID: identityTenantID,
			Sub:      userUUID.String(),
			Tenant: &user.Tenant{
				TenantID:    identityTenantID,
				TenantUUID:  identityTenantUUID,
				Name:        "acme",
				DisplayName: "Acme",
			},
		}},
	}
}

func TestGRPCAuthContext_Delegation(t *testing.T) {
	const callerTenantID = int64(7)
	callerTenantUUID := uuid.New()

	caller := func(delegatedUser string, tenantID int64) *grpcCaller {
		return &grpcCaller{
			claims: &middleware.JWTClaims{
				Sub:         "svc-core",
				Service:     "core",
				SubjectType: "service",
				TenantID:    tenantID,
				TenantUUID:  callerTenantUUID,
			},
			delegatedUser: delegatedUser,
		}
	}

	t.Run("no delegation still populates the tenant", func(t *testing.T) {
		auth, err := grpcAuthContext(context.Background(), &fakeActorRepo{}, caller("", callerTenantID))
		require.NoError(t, err)
		require.NotNil(t, auth.Tenant)
		assert.Equal(t, callerTenantID, auth.Tenant.TenantID)
		assert.Equal(t, callerTenantUUID, auth.Tenant.TenantUUID)
		// Fails closed: no signed actor, no user on the context.
		assert.Nil(t, auth.User)
	})

	t.Run("a signed actor in the caller's tenant is resolved", func(t *testing.T) {
		actorUUID := uuid.New()
		repo := &fakeActorRepo{actor: actorUser(42, actorUUID, callerTenantID, callerTenantUUID, shared.StatusActive)}

		auth, err := grpcAuthContext(context.Background(), repo, caller(actorUUID.String(), callerTenantID))
		require.NoError(t, err)
		require.NotNil(t, auth.User)
		assert.Equal(t, int64(42), auth.User.UserID)
		assert.Equal(t, actorUUID, auth.User.UserUUID)
		assert.Equal(t, actorUUID, repo.lookedUp)
		// The identity's tenant record is richer than the claim-derived one.
		require.NotNil(t, auth.Tenant)
		assert.Equal(t, "Acme", auth.Tenant.DisplayName)
		assert.Equal(t, callerTenantUUID, auth.Tenant.TenantUUID)
	})

	// The original hole: the actor is both the audit attribution AND the subject
	// of the handlers' tenant-access checks, so naming a victim in another tenant
	// satisfied the check. Moving the actor into the signed token does not remove
	// that risk on its own — the tenant boundary is what does.
	t.Run("an actor in another tenant is refused", func(t *testing.T) {
		actorUUID := uuid.New()
		repo := &fakeActorRepo{actor: actorUser(42, actorUUID, 99, uuid.New(), shared.StatusActive)}

		_, err := grpcAuthContext(context.Background(), repo, caller(actorUUID.String(), callerTenantID))
		assert.Equal(t, codes.PermissionDenied, status.Code(err))
		assert.Contains(t, status.Convert(err).Message(), "does not belong to this token's tenant")
	})

	t.Run("a deactivated actor is refused", func(t *testing.T) {
		actorUUID := uuid.New()
		repo := &fakeActorRepo{actor: actorUser(42, actorUUID, callerTenantID, callerTenantUUID, "inactive")}

		_, err := grpcAuthContext(context.Background(), repo, caller(actorUUID.String(), callerTenantID))
		assert.Equal(t, codes.PermissionDenied, status.Code(err))
		assert.Contains(t, status.Convert(err).Message(), "is not active")
	})

	t.Run("an unknown actor is refused", func(t *testing.T) {
		_, err := grpcAuthContext(context.Background(), &fakeActorRepo{}, caller(uuid.NewString(), callerTenantID))
		assert.Equal(t, codes.PermissionDenied, status.Code(err))
		assert.Contains(t, status.Convert(err).Message(), "does not exist")
	})

	t.Run("a delegated sub that is not a UUID is refused", func(t *testing.T) {
		repo := &fakeActorRepo{}
		_, err := grpcAuthContext(context.Background(), repo, caller("not-a-uuid", callerTenantID))
		assert.Equal(t, codes.PermissionDenied, status.Code(err))
		assert.Zero(t, repo.calls)
	})

	// Without a tenant on the token there is no boundary to check the actor
	// against, which is precisely the state the takeover exploited.
	t.Run("a delegated tenant-less token is refused", func(t *testing.T) {
		repo := &fakeActorRepo{}
		_, err := grpcAuthContext(context.Background(), repo, caller(uuid.NewString(), 0))
		assert.Equal(t, codes.PermissionDenied, status.Code(err))
		assert.Contains(t, status.Convert(err).Message(), "must be tenant-bound")
		assert.Zero(t, repo.calls)
	})

	t.Run("an unresolvable actor fails closed rather than running unattributed", func(t *testing.T) {
		_, err := grpcAuthContext(context.Background(), nil, caller(uuid.NewString(), callerTenantID))
		assert.Equal(t, codes.Internal, status.Code(err))

		repo := &fakeActorRepo{err: errors.New("db down")}
		_, err = grpcAuthContext(context.Background(), repo, caller(uuid.NewString(), callerTenantID))
		assert.Equal(t, codes.Internal, status.Code(err))
	})
}

func TestGRPCInterceptors_AuthContextAndActorGate(t *testing.T) {
	const callerTenantID = int64(7)

	// serviceToken mints the control-plane's own credential, or, with a user UUID,
	// the RFC 8693 delegated token token exchange mints: sub = the user, act =
	// {"sub": <actor client>}, svc = the actor service.
	serviceToken := func(t *testing.T, tenantUUID uuid.UUID, delegatingUser string) string {
		t.Helper()
		extra := map[string]any{"tenant_id": tenantUUID.String()}
		sub := "svc-core"
		if delegatingUser != "" {
			sub = delegatingUser
			extra[grpcActClaim] = map[string]any{"sub": "client-1"}
		}
		token, err := jwt.GenerateAccessTokenWithOptions(sub, "read", "https://auth.example.com", "client-1", "client-1", "provider-1", &jwt.AccessTokenOptions{
			Service:     "core",
			SubjectType: "service",
			ACR:         jwt.ACRLevel2,
			ExtraClaims: extra,
		})
		require.NoError(t, err)
		return token
	}

	// The resolver the server installs on every call (ARC-003): on the
	// Application for the interceptor, on the ctx for direct claim parsing.
	var refs shared.TenantRefResolver
	withTenantResolver := func(t *testing.T) uuid.UUID {
		t.Helper()
		tenantUUID := uuid.New()
		refs = staticServerTenantRef{id: callerTenantID, id2uuid: tenantUUID}
		return tenantUUID
	}
	refsCtx := func() context.Context { return shared.WithTenantRefs(context.Background(), refs) }

	t.Run("the tenant claim reaches handlers as an AuthContext", func(t *testing.T) {
		initServerTestJWTKeys(t)
		tenantUUID := withTenantResolver(t)
		const method = "/test.Service/OpenWithTenant"
		grpcServicePermissions[method] = ""
		t.Cleanup(func() { delete(grpcServicePermissions, method) })

		ctx := metadata.NewIncomingContext(context.Background(),
			metadata.Pairs("authorization", "Bearer "+serviceToken(t, tenantUUID, "")))

		authCtx, err := authenticateAndAuthorizeGRPC(ctx, &Application{TenantRefs: refs}, newGRPCLimiter(2, time.Minute), method)
		require.NoError(t, err)
		auth := middleware.AuthFromContext(authCtx)
		require.NotNil(t, auth.Tenant)
		assert.Equal(t, callerTenantID, auth.Tenant.TenantID)
		assert.Equal(t, tenantUUID, auth.Tenant.TenantUUID)
	})

	// The whole mutation surface returned PermissionDenied with no hint of what
	// an operator had to change; the message now names the missing claim.
	// AddTenantMember is the probe: actor-required and not step-up gated, so the
	// actor gate is what answers. (SetRoleStatus is actor-required too, but its
	// step-up gate answers first since IAM-019.)
	t.Run("an actor-required method names the missing act claim", func(t *testing.T) {
		initServerTestJWTKeys(t)
		// RoleService is core-provisioning, so the actor gate is only reachable on
		// the ecosystem's system instance now; a regular instance refuses the RPC
		// outright before any token is examined.
		withSystemControlPlane(t)
		tenantUUID := withTenantResolver(t)
		method := grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "AddTenantMember")

		ctx := metadata.NewIncomingContext(context.Background(),
			metadata.Pairs("authorization", "Bearer "+serviceToken(t, tenantUUID, "")))

		_, err := authenticateAndAuthorizeGRPC(ctx,
			&Application{AuthorizationService: mockGRPCAuthz{allowed: true}, TenantRefs: refs}, newGRPCLimiter(2, time.Minute), method)
		require.Error(t, err)
		assert.Equal(t, codes.PermissionDenied, status.Code(err))
		assert.Contains(t, status.Convert(err).Message(), grpcActClaim)
		assert.Contains(t, status.Convert(err).Message(), "token exchange")
		assert.Contains(t, status.Convert(err).Message(), method)
	})

	// Every actor-required RPC must also be a classified method, or the
	// default-deny branch would reject it before the actor gate is ever reached.
	t.Run("every actor-required method is a classified method", func(t *testing.T) {
		for method := range grpcActorRequiredMethods {
			_, classified := grpcServicePermissions[method]
			assert.True(t, classified, "%s is actor-required but not in grpcServicePermissions", method)
		}
	})

	// Role WIRING is service-principal-allowed; role DESTRUCTION is not. Every
	// maintainerd service ships its own roles/permissions and the orchestrator
	// (a service principal that can never carry on_behalf_of) provisions them,
	// so the four wiring RPCs must NOT be actor-gated at the interceptor — the
	// iam handlers pin a bare service token to its own tenant instead. The two
	// destructive RPCs, and all tenant methods, stay human-only.
	t.Run("role wiring escapes the actor gate, role destruction does not", func(t *testing.T) {
		roleMethod := func(name string) string {
			return grpcMethod(authv1.RoleService_ServiceDesc.ServiceName, name)
		}
		for _, wiring := range []string{"CreateRole", "UpdateRole", "AddRolePermissions", "RemoveRolePermission"} {
			_, gated := grpcActorRequiredMethods[roleMethod(wiring)]
			assert.False(t, gated, "%s is role wiring and must be reachable by a service principal", wiring)
		}
		for _, destructive := range []string{"SetRoleStatus", "DeleteRole"} {
			_, gated := grpcActorRequiredMethods[roleMethod(destructive)]
			assert.True(t, gated, "%s is role destruction and must stay human-only", destructive)
		}
		for _, tenantMethod := range []string{"DeleteTenant", "AddTenantMember", "UpdateTenantMemberRole", "RemoveTenantMember"} {
			_, gated := grpcActorRequiredMethods[grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, tenantMethod)]
			assert.True(t, gated, "TenantService/%s must stay human-only", tenantMethod)
		}
	})

	t.Run("the delegating user is read off the signed act token", func(t *testing.T) {
		initServerTestJWTKeys(t)
		tenantUUID := withTenantResolver(t)
		actorUUID := uuid.NewString()

		ctx := metadata.NewIncomingContext(refsCtx(),
			metadata.Pairs("authorization", "Bearer "+serviceToken(t, tenantUUID, actorUUID)))

		caller, err := grpcVerifiedCaller(ctx)
		require.NoError(t, err)
		assert.Equal(t, actorUUID, caller.delegatedUser)
		assert.Equal(t, "client-1", caller.claims.Actor)
		assert.Equal(t, callerTenantID, caller.claims.TenantID)
	})

	// The actor named in act must be the client presenting the token.
	t.Run("an act naming another client is refused", func(t *testing.T) {
		initServerTestJWTKeys(t)
		tenantUUID := withTenantResolver(t)
		token, err := jwt.GenerateAccessTokenWithOptions(uuid.NewString(), "read", "https://auth.example.com", "client-1", "client-1", "provider-1", &jwt.AccessTokenOptions{
			Service: "core", SubjectType: "service",
			ExtraClaims: map[string]any{"tenant_id": tenantUUID.String(), grpcActClaim: map[string]any{"sub": "someone-else"}},
		})
		require.NoError(t, err)
		_, err = grpcVerifiedCaller(metadata.NewIncomingContext(refsCtx(), metadata.Pairs("authorization", "Bearer "+token)))
		assert.Equal(t, codes.Unauthenticated, status.Code(err))
	})

	// IAM-019: the custom on_behalf_of claim is retired. A token carrying it is
	// an ordinary service token with no human actor.
	t.Run("a legacy on_behalf_of claim no longer names an actor", func(t *testing.T) {
		initServerTestJWTKeys(t)
		tenantUUID := withTenantResolver(t)
		token, err := jwt.GenerateAccessTokenWithOptions("svc-core", "read", "https://auth.example.com", "client-1", "client-1", "provider-1", &jwt.AccessTokenOptions{
			Service: "core", SubjectType: "service",
			ExtraClaims: map[string]any{"tenant_id": tenantUUID.String(), "on_behalf_of": uuid.NewString()},
		})
		require.NoError(t, err)
		caller, err := grpcVerifiedCaller(metadata.NewIncomingContext(refsCtx(), metadata.Pairs("authorization", "Bearer "+token)))
		require.NoError(t, err)
		assert.Empty(t, caller.delegatedUser)
	})

	// A metadata header is caller-controlled, so honouring one would just move
	// the forged-actor hole one hop out of the request body.
	t.Run("an on-behalf-of metadata header is ignored", func(t *testing.T) {
		initServerTestJWTKeys(t)
		tenantUUID := withTenantResolver(t)

		ctx := metadata.NewIncomingContext(refsCtx(), metadata.Pairs(
			"authorization", "Bearer "+serviceToken(t, tenantUUID, ""),
			"on_behalf_of", uuid.NewString(),
			"x-on-behalf-of", uuid.NewString(),
		))

		caller, err := grpcVerifiedCaller(ctx)
		require.NoError(t, err)
		assert.Empty(t, caller.delegatedUser)
	})

	// RFC 8693: the delegated token never exceeds its delegator. The PDP allows
	// the actor service; the user must also hold the method's permission.
	t.Run("a delegated call is bounded by the delegating user's permissions", func(t *testing.T) {
		initServerTestJWTKeys(t)
		tenantUUID := withTenantResolver(t)
		const method = "/test.Service/Delegated"
		grpcServicePermissions[method] = "tenant:read"
		t.Cleanup(func() { delete(grpcServicePermissions, method) })

		userUUID := uuid.New()
		withPerms := func(perms ...string) *user.User {
			u := actorUser(42, userUUID, callerTenantID, tenantUUID, shared.StatusActive)
			role := &user.Role{TenantID: callerTenantID, Status: shared.StatusActive}
			for _, p := range perms {
				role.RolePermissions = append(role.RolePermissions, user.RolePermission{Permission: user.Permission{Name: p, Status: shared.StatusActive}})
			}
			u.UserRoles = []user.UserRole{{Role: role}}
			return u
		}
		call := func(u *user.User) error {
			ctx := metadata.NewIncomingContext(context.Background(),
				metadata.Pairs("authorization", "Bearer "+serviceToken(t, tenantUUID, userUUID.String())))
			app := &Application{AuthorizationService: mockGRPCAuthz{allowed: true}, UserRepo: fakeUserRepository{actor: u}, TenantRefs: refs}
			_, err := authenticateAndAuthorizeGRPC(ctx, app, newGRPCLimiter(5, time.Minute), method)
			return err
		}

		err := call(withPerms("user:read"))
		assert.Equal(t, codes.PermissionDenied, status.Code(err))
		assert.Contains(t, status.Convert(err).Message(), "delegating user does not hold")
		require.NoError(t, call(withPerms("tenant:read")))
	})
}

// fakeUserRepository satisfies user.UserRepository for the interceptor; only
// FindByUUID is used.
type fakeUserRepository struct {
	user.UserRepository
	actor *user.User
}

func (f fakeUserRepository) FindByUUID(context.Context, any, ...string) (*user.User, error) {
	return f.actor, nil
}

// A nil AuthorizationService used to SKIP the policy decision entirely and let
// the RPC run, so a mis-wired instance served its whole permission-gated gRPC
// surface with no policy check at all. Inverted: it now denies.
func TestGRPCInterceptors_MissingPDPFailsClosed(t *testing.T) {
	initServerTestJWTKeys(t)
	tenantUUID := uuid.New()
	refs := staticServerTenantRef{id: 7, id2uuid: tenantUUID}

	const method = "/test.Service/NeedsPDP"
	grpcServicePermissions[method] = "tenant:read"
	t.Cleanup(func() { delete(grpcServicePermissions, method) })

	token, err := jwt.GenerateAccessTokenWithOptions("svc-core", "read", "https://auth.example.com", "client-1", "client-1", "provider-1", &jwt.AccessTokenOptions{
		Service:     "core",
		SubjectType: "service",
		ExtraClaims: map[string]any{"tenant_id": tenantUUID.String()},
	})
	require.NoError(t, err)
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("authorization", "Bearer "+token))

	_, err = authenticateAndAuthorizeGRPC(ctx, &Application{TenantRefs: refs}, newGRPCLimiter(2, time.Minute), method)
	require.Error(t, err)
	assert.Equal(t, codes.Internal, status.Code(err))
	assert.True(t, strings.Contains(status.Convert(err).Message(), "authorization service unavailable"))

	// And the handler must never run.
	handlerRan := false
	interceptor := grpcAuthUnaryInterceptor(&Application{TenantRefs: refs}, newGRPCLimiter(2, time.Minute))
	_, err = interceptor(ctx, nil, &grpc.UnaryServerInfo{FullMethod: method}, func(context.Context, any) (any, error) {
		handlerRan = true
		return "ok", nil
	})
	require.Error(t, err)
	assert.False(t, handlerRan)
}
