package tenant

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The user domain resolves a tenant uuid and the system tenant to ids through
// these two calls (ADR-0005); a miss is 0, not an error.
func TestTenantService_TenantIDs(t *testing.T) {
	cases := []struct {
		name   string
		tenant *Tenant
		err    error
		wantID int64
	}{
		{"found", &Tenant{TenantID: 7}, nil, 7},
		{"miss", nil, nil, 0},
		{"read error", nil, assert.AnError, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			want := uuid.New()
			repo := &mockTenantRepo{
				findByUUIDFn: func(id any, preloads ...string) (*Tenant, error) {
					assert.Equal(t, want, id)
					assert.Empty(t, preloads)
					return tc.tenant, tc.err
				},
				findSystemFn: func() (*Tenant, error) { return tc.tenant, tc.err },
			}
			svc := &tenantService{tenantRepo: repo}

			id, err := svc.TenantIDByUUID(context.Background(), want)
			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.wantID, id)

			id, err = svc.SystemTenantID(context.Background())
			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.wantID, id)
		})
	}
}
