package server

import (
	"context"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/iam"
	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type recordingAuthz struct {
	iam.ServiceAuthorizationService
	allowed func(iam.AuthzRequest) bool
	asked   *[]iam.AuthzRequest
}

func (r recordingAuthz) Authorize(_ context.Context, req iam.AuthzRequest) iam.Decision {
	*r.asked = append(*r.asked, req)
	return iam.Decision{Allowed: r.allowed(req)}
}

// IAM-013: a call is decided on its concrete target with the call's own
// action. Another tenant as the target is the cross-tenant rule's (MTN-004),
// which reads the call's action from Action.
func TestGRPCCallAuthorizer_AsksAboutTheTarget(t *testing.T) {
	claims := &middleware.JWTClaims{Service: "core", TenantID: 1}
	target := "mrn:auth:acme::permission/x"

	var asked []iam.AuthzRequest
	app := &Application{AuthorizationService: recordingAuthz{
		asked:   &asked,
		allowed: func(r iam.AuthzRequest) bool { return r.Resource == target },
	}}
	a := grpcCallAuthorizer(app, claims, "role:update")

	assert.Equal(t, "role:update", a.Action)
	assert.NoError(t, a.Resource(context.Background(), target))
	assert.Equal(t, iam.AuthzRequest{Principal: "core", Action: "role:update", Resource: target, TenantID: 1}, asked[0])
	assert.Equal(t, codes.PermissionDenied, status.Code(a.Resource(context.Background(), "mrn:auth:other::permission/x")))
}

// ECO-037: ActionOn asks about another action (api:read on what a create
// collided with), bounded by a delegating user like the call itself.
func TestGRPCCallAuthorizer_ActionOn(t *testing.T) {
	claims := &middleware.JWTClaims{Service: "core", TenantID: 1}
	var asked []iam.AuthzRequest
	app := &Application{AuthorizationService: recordingAuthz{
		asked:   &asked,
		allowed: func(r iam.AuthzRequest) bool { return r.Action == "api:read" },
	}}
	a := grpcCallAuthorizer(app, claims, "api:create")
	ctx := middleware.WithGRPCCallAuthorizer(context.Background(), a)

	assert.True(t, middleware.GRPCMayPerform(ctx, "api:read", "mrn:auth:acme::api/x"))
	assert.Equal(t, "api:read", asked[len(asked)-1].Action)
	assert.False(t, middleware.GRPCMayPerform(ctx, "api:delete", "mrn:auth:acme::api/x"))
	assert.False(t, middleware.GRPCMayPerform(context.Background(), "api:read", "mrn:auth:acme::api/x"), "no authorizer, no answer")

	user := middleware.WithAuthContextValue(ctx, &authctx.AuthContext{User: &authctx.AuthUser{}})
	assert.False(t, middleware.GRPCMayPerform(user, "api:read", "mrn:auth:acme::api/x"), "the delegating user does not hold api:read")

	unavailable := &Application{AuthorizationService: unavailableAuthz{}}
	assert.Equal(t, codes.Unavailable, status.Code(grpcCallAuthorizer(unavailable, claims, "api:create").ActionOn(context.Background(), "api:read", "x")))
}

type unavailableAuthz struct {
	iam.ServiceAuthorizationService
}

func (unavailableAuthz) Authorize(context.Context, iam.AuthzRequest) iam.Decision {
	return iam.Decision{Unavailable: true}
}
