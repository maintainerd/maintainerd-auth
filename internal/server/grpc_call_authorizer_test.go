package server

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/iam"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/maintainerd/maintainerd-auth/internal/tenant"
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

type namedTenantService struct{ tenant.TenantService }

func (namedTenantService) GetByUUID(_ context.Context, id uuid.UUID) (*tenant.TenantServiceDataResult, error) {
	return &tenant.TenantServiceDataResult{TenantID: 5, TenantUUID: id, Name: "acme"}, nil
}

// IAM-013: a cross-tenant call is decided on the TARGET tenant's MRN with the
// call's own action, so a policy scoped to mrn:auth:acme::* reaches acme only.
func TestGRPCCallAuthorizer_AsksAboutTheTarget(t *testing.T) {
	acmeUUID := uuid.New()
	shared.SetTenantRefResolver(staticServerTenantRef{id: 5, id2uuid: acmeUUID})
	t.Cleanup(func() { shared.SetTenantRefResolver(nil) })
	claims := &middleware.JWTClaims{Service: "core", TenantID: 1}
	acmeMRN := "mrn:auth:acme::tenant/" + acmeUUID.String()

	var asked []iam.AuthzRequest
	app := &Application{TenantService: namedTenantService{}, AuthorizationService: recordingAuthz{
		asked:   &asked,
		allowed: func(r iam.AuthzRequest) bool { return r.Resource == acmeMRN },
	}}
	a := grpcCallAuthorizer(app, claims, "role:update")

	assert.NoError(t, a.Tenant(context.Background(), 5))
	assert.Equal(t, iam.AuthzRequest{Principal: "core", Action: "role:update", Resource: acmeMRN, TenantID: 1}, asked[0])

	err := a.Resource(context.Background(), "mrn:auth:other::tenant/x")
	assert.Equal(t, codes.PermissionDenied, status.Code(err))

	assert.Equal(t, codes.PermissionDenied, status.Code(a.Tenant(context.Background(), 99)), "an unresolvable tenant fails closed")
}
