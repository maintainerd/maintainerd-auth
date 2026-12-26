package webhook

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
)

// The per-tenant endpoint cap holds for every caller of the service, and a
// count that fails refuses the create.
func TestWebhookEndpointService_CreateCap(t *testing.T) {
	for name, tc := range map[string]struct {
		count   int64
		err     error
		kind    apperror.Kind
		creates bool
	}{
		"one below the cap": {count: maxEndpointsPerTenant - 1, creates: true},
		"at the cap":        {count: maxEndpointsPerTenant, kind: apperror.KindTooManyRequests},
		"count fails":       {err: errors.New("db down"), kind: apperror.KindUnavailable},
	} {
		t.Run(name, func(t *testing.T) {
			created := false
			repo := &mockWebhookEndpointRepo{
				countByTenantIDFn: func(int64) (int64, error) { return tc.count, tc.err },
				createFn: func(ep *WebhookEndpoint) (*WebhookEndpoint, error) {
					created = true
					return ep, nil
				},
			}
			rec, _ := testAudit(t)
			svc := must(NewWebhookEndpointService(repo, rec))
			_, err := svc.Create(context.Background(), testTenantID, "https://example.com/hook", true, nil, nil, "", "active")
			assert.Equal(t, tc.creates, created)
			if tc.creates {
				require.NoError(t, err)
				return
			}
			assert.Equal(t, tc.kind, apperror.Classify(err).Kind)
		})
	}
}
