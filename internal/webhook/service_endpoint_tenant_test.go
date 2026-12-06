package webhook

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// unscopedTrapRepo answers the scoped lookup with a miss and the unscoped one
// with another tenant's endpoint, so a service that fell back to FindByUUID
// would act on (or return) a foreign row.
type unscopedTrapRepo struct {
	*mockWebhookEndpointRepo
	unscoped, writes int
}

func (r *unscopedTrapRepo) FindByUUID(context.Context, any, ...string) (*WebhookEndpoint, error) {
	r.unscoped++
	return &WebhookEndpoint{WebhookEndpointUUID: testResourceUUID, TenantID: 999, URL: "https://foreign.example/hook"}, nil
}

func (r *unscopedTrapRepo) UpdateByUUID(_ context.Context, _, data any) (*WebhookEndpoint, error) {
	r.writes++
	return nil, nil
}

func (r *unscopedTrapRepo) DeleteByUUID(context.Context, any) error {
	r.writes++
	return nil
}

// TestWebhookEndpointService_ScopedMissIsNotFound (TST-013 case 8): when the
// tenant-scoped lookup misses, every by-id operation answers NotFound, never
// consults the unscoped FindByUUID and writes nothing.
func TestWebhookEndpointService_ScopedMissIsNotFound(t *testing.T) {
	ops := map[string]func(WebhookEndpointService) (*WebhookEndpointServiceDataResult, error){
		"GetByUUID": func(s WebhookEndpointService) (*WebhookEndpointServiceDataResult, error) {
			return s.GetByUUID(context.Background(), testTenantID, testResourceUUID)
		},
		"Update": func(s WebhookEndpointService) (*WebhookEndpointServiceDataResult, error) {
			return s.Update(context.Background(), testTenantID, testResourceUUID, "https://example.com/hook", true, true, nil, nil, "", "active")
		},
		"UpdateStatus": func(s WebhookEndpointService) (*WebhookEndpointServiceDataResult, error) {
			return s.UpdateStatus(context.Background(), testTenantID, testResourceUUID, "inactive")
		},
		"Delete": func(s WebhookEndpointService) (*WebhookEndpointServiceDataResult, error) {
			return s.Delete(context.Background(), testTenantID, testResourceUUID)
		},
	}
	for name, op := range ops {
		t.Run(name, func(t *testing.T) {
			var scopedTenant int64
			repo := &unscopedTrapRepo{mockWebhookEndpointRepo: &mockWebhookEndpointRepo{
				findByUUIDAndTenantFn: func(id uuid.UUID, tid int64) (*WebhookEndpoint, error) {
					scopedTenant = tid
					return nil, nil
				},
			}}
			got, err := op(must(NewWebhookEndpointService(repo, discardAudit())))
			require.Error(t, err)
			var nf *apperror.NotFoundError
			assert.ErrorAs(t, err, &nf)
			assert.Nil(t, got)
			assert.Equal(t, testTenantID, scopedTenant, "the scoped lookup gets the caller's tenant")
			assert.Zero(t, repo.unscoped, "no fallback to the unscoped FindByUUID")
			assert.Zero(t, repo.writes, "nothing is written after a scoped miss")
		})
	}
}
