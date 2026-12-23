package federation

import (
	"context"
	"errors"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubPermResolver struct {
	perms []string
	err   error
	aud   string
}

func (s *stubPermResolver) ResolvePermissions(_ context.Context, _ int64, audience string) ([]string, error) {
	s.aud = audience
	return s.perms, s.err
}

// IAM-021: a WIF token for a service-bound client must carry the same principal
// claims a client_credentials token for that client does — `svc` and the
// audience-scoped `permissions` — or it can use no part of the IAM model.
func TestWorkloadPrincipal(t *testing.T) {
	serviceID := int64(5)

	t.Run("service-bound client gets svc and permissions", func(t *testing.T) {
		perms := &stubPermResolver{perms: []string{"orders:read"}}
		svc := &workloadIdentityFederationService{services: fakeServiceNames{names: map[[2]int64]string{{4, 5}: "orders"}}, perms: perms}

		name, granted, err := svc.workloadPrincipal(context.Background(), &shared.WorkloadClientRef{ClientID: 9, TenantID: 4, ServiceID: &serviceID}, "orders-api")
		require.NoError(t, err)
		assert.Equal(t, "orders", name)
		assert.Equal(t, []string{"orders:read"}, granted)
		assert.Equal(t, "orders-api", perms.aud)
	})

	t.Run("unbound client has no svc", func(t *testing.T) {
		svc := &workloadIdentityFederationService{perms: &stubPermResolver{}}
		name, _, err := svc.workloadPrincipal(context.Background(), &shared.WorkloadClientRef{ClientID: 9, TenantID: 4}, "orders-api")
		require.NoError(t, err)
		assert.Empty(t, name)
	})

	t.Run("resolver failure is an error, not an empty grant", func(t *testing.T) {
		svc := &workloadIdentityFederationService{perms: &stubPermResolver{err: errors.New("db down")}}
		_, _, err := svc.workloadPrincipal(context.Background(), &shared.WorkloadClientRef{ClientID: 9, TenantID: 4}, "orders-api")
		assert.Error(t, err)
	})

	t.Run("a service that no longer resolves leaves svc empty", func(t *testing.T) {
		svc := &workloadIdentityFederationService{services: fakeServiceNames{}, perms: &stubPermResolver{}}
		name, _, err := svc.workloadPrincipal(context.Background(), &shared.WorkloadClientRef{ClientID: 9, TenantID: 4, ServiceID: &serviceID}, "orders-api")
		require.NoError(t, err)
		assert.Empty(t, name)
	})

	t.Run("a service read failure is an error", func(t *testing.T) {
		svc := &workloadIdentityFederationService{services: fakeServiceNames{err: errors.New("db down")}}
		_, _, err := svc.workloadPrincipal(context.Background(), &shared.WorkloadClientRef{ClientID: 9, TenantID: 4, ServiceID: &serviceID}, "orders-api")
		assert.Error(t, err)
	})

	t.Run("a bound client with no service reader fails closed", func(t *testing.T) {
		svc := &workloadIdentityFederationService{}
		_, _, err := svc.workloadPrincipal(context.Background(), &shared.WorkloadClientRef{ClientID: 9, TenantID: 4, ServiceID: &serviceID}, "orders-api")
		assert.Error(t, err)
	})
}
