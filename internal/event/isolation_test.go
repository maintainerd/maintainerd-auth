package event

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// stubEventTypeRepo answers FindByUUID only; the services under test call
// nothing else before the tenant check.
type stubEventTypeRepo struct {
	EventTypeRepository
	et *EventType
}

func (s stubEventTypeRepo) FindByUUID(context.Context, any, ...string) (*EventType, error) {
	return s.et, nil
}

// MTN-020: an event type of another tenant answers exactly like one that does
// not exist. It was a 403 "does not belong to your tenant", which confirmed the
// UUID exists elsewhere on the platform.
func TestEventTypeLookups_CrossTenantLooksMissing(t *testing.T) {
	foreign := &EventType{EventTypeID: 9, TenantID: 2, IsActive: true}
	id := uuid.NewString()

	t.Run("event route create", func(t *testing.T) {
		_, crossTenant := must(NewEventRouteService(nil, nil, stubEventTypeRepo{et: foreign}, nil, discardAudit())).Create(t.Context(), 1, id)
		_, missing := must(NewEventRouteService(nil, nil, stubEventTypeRepo{}, nil, discardAudit())).Create(t.Context(), 1, id)
		assertLooksMissing(t, crossTenant, missing)
	})
	t.Run("tenant event type config", func(t *testing.T) {
		_, crossTenant := must(NewTenantEventTypeConfigService(nil, nil, stubEventTypeRepo{et: foreign}, nil, discardAudit())).SetEnabled(t.Context(), 1, uuid.NewString(), id, true)
		_, missing := must(NewTenantEventTypeConfigService(nil, nil, stubEventTypeRepo{}, nil, discardAudit())).SetEnabled(t.Context(), 1, uuid.NewString(), id, true)
		assertLooksMissing(t, crossTenant, missing)
	})
}

func assertLooksMissing(t *testing.T, crossTenant, missing error) {
	t.Helper()
	require.Error(t, crossTenant)
	var notFound *apperror.NotFoundError
	assert.ErrorAs(t, crossTenant, &notFound)
	assert.Equal(t, missing.Error(), crossTenant.Error())
}
