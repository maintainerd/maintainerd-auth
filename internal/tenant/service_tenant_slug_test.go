package tenant

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// An invite link names the tenant by its slug; the system tenant's link has no
// subdomain, so IsSystem travels with it.
func TestTenantService_TenantSlug(t *testing.T) {
	cases := []struct {
		name       string
		tenant     *Tenant
		err        error
		wantName   string
		wantSystem bool
	}{
		{"tenant", &Tenant{TenantID: 7, Name: "acme"}, nil, "acme", false},
		{"system tenant", &Tenant{TenantID: 1, Name: "system", IsSystem: true}, nil, "system", true},
		{"miss", nil, nil, "", false},
		{"read error", nil, assert.AnError, "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockTenantRepo{findByIDFn: func(id any, preloads ...string) (*Tenant, error) {
				assert.Equal(t, int64(7), id)
				assert.Empty(t, preloads)
				return tc.tenant, tc.err
			}}
			name, isSystem, err := (&tenantService{tenantRepo: repo}).TenantSlug(context.Background(), 7)
			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.wantName, name)
			assert.Equal(t, tc.wantSystem, isSystem)
		})
	}
}
