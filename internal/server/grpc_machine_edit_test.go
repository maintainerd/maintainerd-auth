package server

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/iam"
	authv1 "github.com/maintainerd/maintainerd-auth/internal/platform/gen/go/maintainerd/auth"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// policyGRPCAuthz decides with the real evaluator over fixed documents, so the
// interceptor is exercised against an actual control policy.
type policyGRPCAuthz struct {
	mockGRPCAuthz
	docs []iam.PolicyDocument
}

func (p policyGRPCAuthz) Authorize(_ context.Context, req iam.AuthzRequest) iam.Decision {
	return iam.Evaluate(p.docs, req)
}

// machineEditToken mints core's control token: bare, or delegated by a user
// (RFC 8693 act) at the given acr.
func machineEditToken(t *testing.T, tenantUUID uuid.UUID, delegatingUser, acr string) context.Context {
	t.Helper()
	extra := map[string]any{"tenant_id": tenantUUID.String()}
	sub := "svc-core"
	var authTime time.Time
	if delegatingUser != "" {
		sub = delegatingUser
		extra[grpcActClaim] = map[string]any{"sub": "client-1"}
		authTime = time.Now()
	}
	tok, err := jwt.GenerateAccessTokenWithOptions(sub, "read", "https://auth.example.com", "client-1", "client-1", "provider-1", &jwt.AccessTokenOptions{
		Service: "core", SubjectType: "service", ACR: acr, AuthTime: authTime, ExtraClaims: extra,
	})
	require.NoError(t, err)
	return metadata.NewIncomingContext(context.Background(), metadata.Pairs("authorization", "Bearer "+tok))
}

func isStepUpDenial(err error) bool {
	return status.Code(err) == codes.PermissionDenied && strings.Contains(status.Convert(err).Message(), "step-up")
}

// ECO-036: every step-up method, for a bare service token and a delegated one.
// The always list refuses both without acr=2; the delegated list refuses only
// the delegated token, and lets the bare one through to its policy.
func TestGRPCStepUp_EveryMethodForBareAndDelegatedTokens(t *testing.T) {
	initServerTestJWTKeys(t)
	withSystemControlPlane(t)
	tenantUUID := uuid.New()
	app := &Application{AuthorizationService: mockGRPCAuthz{allowed: true}, TenantRefs: staticServerTenantRef{id: 1, id2uuid: tenantUUID}}
	user := uuid.NewString()
	call := func(method, delegatingUser string) error {
		_, err := authenticateAndAuthorizeGRPC(machineEditToken(t, tenantUUID, delegatingUser, jwt.ACRLevel1), app, newGRPCLimiter(10, time.Minute), method)
		return err
	}
	for method := range grpcStepUpMethods {
		assert.True(t, isStepUpDenial(call(method, "")), "%s: a bare token must still step up", method)
		assert.True(t, isStepUpDenial(call(method, user)), "%s: a delegated token must step up", method)
	}
	for method := range grpcDelegatedStepUpMethods {
		assert.False(t, isStepUpDenial(call(method, "")), "%s: a bare token is judged by its policy", method)
		assert.True(t, isStepUpDenial(call(method, user)), "%s: a delegated token must step up", method)
	}
}

// ECO-036 acceptance through the interceptor, with the real default policy:
// core edits what it provisioned without step-up, and is refused destruction,
// an action its policy lacks, and the same edit as a delegated user without
// step-up.
func TestGRPCMachineEditsFollowTheControlPolicy(t *testing.T) {
	initServerTestJWTKeys(t)
	withSystemControlPlane(t)
	tenantUUID := uuid.New()
	newApp := func(docs ...iam.PolicyDocument) *Application {
		return &Application{AuthorizationService: policyGRPCAuthz{docs: docs}, TenantRefs: staticServerTenantRef{id: 1, id2uuid: tenantUUID}}
	}
	def := newApp(defaultControlPolicy()...)
	call := func(app *Application, method, delegatingUser, acr string) error {
		_, err := authenticateAndAuthorizeGRPC(machineEditToken(t, tenantUUID, delegatingUser, acr), app, newGRPCLimiter(10, time.Minute), method)
		return err
	}
	apiSvc := authv1.APIService_ServiceDesc.ServiceName

	for _, name := range []string{"UpdateAPI", "SetAPIStatus"} {
		assert.NoError(t, call(def, grpcMethod(apiSvc, name), "", jwt.ACRLevel1), name)
	}
	assert.NoError(t, call(def, grpcMethod(authv1.PolicyService_ServiceDesc.ServiceName, "UpdatePolicy"), "", jwt.ACRLevel1))
	assert.NoError(t, call(def, grpcMethod(authv1.ServiceService_ServiceDesc.ServiceName, "SetServiceStatus"), "", jwt.ACRLevel1))

	for _, m := range []string{
		grpcMethod(apiSvc, "DeleteAPI"),
		grpcMethod(authv1.PermissionService_ServiceDesc.ServiceName, "DeletePermission"),
		grpcMethod(authv1.PolicyService_ServiceDesc.ServiceName, "DeletePolicy"),
		grpcMethod(authv1.ServiceService_ServiceDesc.ServiceName, "DeleteService"),
		grpcMethod(authv1.ServiceService_ServiceDesc.ServiceName, "RemoveServicePolicy"),
	} {
		err := call(def, m, "", jwt.ACRLevel1)
		assert.Equal(t, codes.PermissionDenied, status.Code(err), m)
		assert.False(t, isStepUpDenial(err), "%s: refused by the policy, not by step-up", m)
	}

	readOnly := newApp(iam.PolicyDocument{Version: "v1", Statement: []iam.PolicyStatement{
		{Effect: "allow", Action: []string{"api:read"}, Resource: []string{"*"}},
	}})
	assert.Equal(t, codes.PermissionDenied, status.Code(call(readOnly, grpcMethod(apiSvc, "UpdateAPI"), "", jwt.ACRLevel1)), "a lesser grant")

	// An owner who grants api:delete explicitly lets core delete without step-up.
	deleter := newApp(iam.PolicyDocument{Version: "v1", Statement: []iam.PolicyStatement{
		{Effect: "allow", Action: []string{"api:delete"}, Resource: []string{"*"}},
	}})
	assert.NoError(t, call(deleter, grpcMethod(apiSvc, "DeleteAPI"), "", jwt.ACRLevel1))

	assert.True(t, isStepUpDenial(call(def, grpcMethod(apiSvc, "UpdateAPI"), uuid.NewString(), jwt.ACRLevel1)), "a delegated user still steps up")
	assert.True(t, isStepUpDenial(call(def, grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "DeleteTenant"), "", jwt.ACRLevel1)), "tenant destruction")
}
