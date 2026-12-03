package app

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/iam"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/maintainerd/maintainerd-auth/internal/tenant"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type crossTenantRef struct {
	id int64
	u  uuid.UUID
}

func (r crossTenantRef) TenantUUIDByID(_ context.Context, id int64) (uuid.UUID, bool) {
	if id != r.id {
		return uuid.Nil, false
	}
	return r.u, true
}
func (r crossTenantRef) TenantIDByUUID(_ context.Context, u uuid.UUID) (int64, bool) {
	return r.id, u == r.u
}

type crossTenants struct {
	tenant.TenantService
	acme uuid.UUID
}

func (c crossTenants) GetSystem(context.Context) (*tenant.TenantServiceDataResult, error) {
	return &tenant.TenantServiceDataResult{TenantID: 1, IsSystem: true}, nil
}
func (c crossTenants) GetByUUID(_ context.Context, id uuid.UUID) (*tenant.TenantServiceDataResult, error) {
	if id != c.acme {
		return nil, apperror.NewNotFound("tenant")
	}
	return &tenant.TenantServiceDataResult{TenantID: 5, TenantUUID: id, Name: "acme"}, nil
}

type askedPDP struct {
	iam.ServiceAuthorizationService
	asked *[]iam.AuthzRequest
	allow bool
}

func (p askedPDP) Authorize(_ context.Context, r iam.AuthzRequest) iam.Decision {
	*p.asked = append(*p.asked, r)
	return iam.Decision{Allowed: p.allow}
}

// MTN-004: the cross-tenant PDP question is the call's action on the TARGET
// tenant's MRN, asked as the credential's service, else its user.
func TestCrossTenantPolicy_AsksAboutTheTargetTenant(t *testing.T) {
	acme := uuid.New()
	shared.SetTenantRefResolver(crossTenantRef{id: 5, u: acme})
	t.Cleanup(func() { shared.SetTenantRefResolver(nil) })
	acmeMRN := "mrn:auth:acme::tenant/" + acme.String()
	ctx := context.Background()

	var asked []iam.AuthzRequest
	p := newCrossTenantPolicy(crossTenants{acme: acme}, askedPDP{asked: &asked, allow: true})
	root, err := p.RootTenantID(ctx)
	require.NoError(t, err)
	assert.Equal(t, int64(1), root)

	require.NoError(t, p.AllowOnTenant(ctx, middleware.CrossTenantPrincipal{Service: "core", TenantID: 1}, "role:update", 5))
	assert.Equal(t, iam.AuthzRequest{Principal: "core", Action: "role:update", Resource: acmeMRN, TenantID: 1}, asked[0])

	user := uuid.New()
	require.NoError(t, p.AllowOnTenant(ctx, middleware.CrossTenantPrincipal{UserUUID: user, TenantID: 1}, "tenant:update", 5))
	assert.Equal(t, iam.AuthzRequest{Principal: user.String(), PrincipalType: iam.PrincipalTypeUser, Action: "tenant:update", Resource: acmeMRN, TenantID: 1}, asked[1])

	t.Run("denied by policy", func(t *testing.T) {
		deny := newCrossTenantPolicy(crossTenants{acme: acme}, askedPDP{asked: &asked})
		assert.Error(t, deny.AllowOnTenant(ctx, middleware.CrossTenantPrincipal{Service: "core", TenantID: 1}, "role:update", 5))
	})
	t.Run("unresolvable tenant fails closed", func(t *testing.T) {
		assert.Error(t, p.AllowOnTenant(ctx, middleware.CrossTenantPrincipal{Service: "core", TenantID: 1}, "role:update", 99))
	})
	t.Run("no PDP fails closed", func(t *testing.T) {
		assert.Error(t, newCrossTenantPolicy(crossTenants{acme: acme}, nil).AllowOnTenant(ctx, middleware.CrossTenantPrincipal{Service: "core", TenantID: 1}, "role:update", 5))
	})
}
