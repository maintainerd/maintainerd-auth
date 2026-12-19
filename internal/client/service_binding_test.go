package client

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Binding a client to a service is what makes its tokens carry the `svc` claim, and
// `svc` is the principal the policy bundle and the gRPC authorizer resolve. It is a
// privilege grant, so the client type is a security rule, not a preference.
func TestResolveServiceBinding_OnlyM2MClientsMayActAsAService(t *testing.T) {
	serviceUUID := uuid.NewString()

	for _, clientType := range []string{
		shared.ClientTypeSPA,         // public: ships its credential in readable code
		shared.ClientTypeMobile,      // public: same
		shared.ClientTypeTraditional, // a user-facing app, not a machine principal
	} {
		_, err := (&clientService{}).resolveServiceBinding(context.Background(), 1, clientType, &serviceUUID)
		require.Error(t, err, clientType)
		assert.Contains(t, err.Error(), "only an m2m client")
	}
}

func TestResolveServiceBinding_NoBindingRequested(t *testing.T) {
	// nil means "unchanged"; an empty string means "unbind". Neither reads the
	// service, so a service with no ServiceReader proves no lookup happens.
	got, err := (&clientService{}).resolveServiceBinding(context.Background(), 1, shared.ClientTypeSPA, nil)
	require.NoError(t, err)
	assert.Nil(t, got)

	empty := ""
	got, err = (&clientService{}).resolveServiceBinding(context.Background(), 1, shared.ClientTypeM2M, &empty)
	require.NoError(t, err)
	assert.Nil(t, got, "an empty service_id unbinds rather than erroring")
}

func TestResolveServiceBinding_RejectsAMalformedUUID(t *testing.T) {
	bad := "not-a-uuid"
	_, err := (&clientService{}).resolveServiceBinding(context.Background(), 1, shared.ClientTypeM2M, &bad)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "valid UUID")
}

// The binding resolves through iam.ServiceService (ADR-0005); a miss, a read
// error, an inactive service and a missing reader each refuse the binding.
func TestResolveServiceBinding_ResolvesThroughIAM(t *testing.T) {
	serviceUUID := uuid.New()
	requested := serviceUUID.String()
	bind := func(services ServiceReader) (*shared.ServiceRef, error) {
		svc := &clientService{services: services}
		return svc.resolveServiceBinding(context.Background(), 9, shared.ClientTypeM2M, &requested)
	}
	reader := func(ref *shared.ServiceRef, err error) *mockGrantAuthorityRepo {
		return &mockGrantAuthorityRepo{serviceInTenantFn: func(id uuid.UUID, tenantID int64) (*shared.ServiceRef, error) {
			assert.Equal(t, serviceUUID, id)
			assert.Equal(t, int64(9), tenantID)
			return ref, err
		}}
	}

	got, err := bind(reader(&shared.ServiceRef{ServiceID: 4, Status: shared.StatusActive, IsSystem: true}, nil))
	require.NoError(t, err)
	assert.Equal(t, &shared.ServiceRef{ServiceID: 4, Status: shared.StatusActive, IsSystem: true}, got)

	_, err = bind(reader(nil, nil))
	var notFound *apperror.NotFoundError
	assert.ErrorAs(t, err, &notFound, "a miss, or another tenant's service, is not found")

	readErr := errors.New("db down")
	_, err = bind(reader(nil, readErr))
	assert.ErrorIs(t, err, readErr)

	_, err = bind(reader(&shared.ServiceRef{ServiceID: 4, Status: "inactive"}, nil))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not active")

	_, err = bind(nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "could not resolve the service")
}

func TestServiceUUIDForClient(t *testing.T) {
	assert.Nil(t, serviceUUIDForClient(nil))
	assert.Nil(t, serviceUUIDForClient(&Client{}), "an unbound client reports no service")

	id := int64(7)
	svcUUID := uuid.New()
	got := serviceUUIDForClient(&Client{
		ServiceID: &id,
		Service:   &boundService{ServiceID: id, ServiceUUID: svcUUID},
	})
	require.NotNil(t, got)
	assert.Equal(t, svcUUID.String(), *got)

	// Bound but not preloaded: report absent rather than leaking the internal id.
	assert.Nil(t, serviceUUIDForClient(&Client{ServiceID: &id}))
}
