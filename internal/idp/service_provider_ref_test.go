package idp

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestIdentityProviderService_IdentifierExists(t *testing.T) {
	cases := []struct {
		name   string
		found  *IdentityProvider
		err    error
		exists bool
	}{
		{"found", &IdentityProvider{IdentityProviderID: 3}, nil, true},
		{"miss", nil, nil, false},
		{"read error", nil, assert.AnError, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockIdentityProviderRepo{findByIdentifierFn: func(identifier string) (*IdentityProvider, error) {
				assert.Equal(t, "p", identifier)
				return tc.found, tc.err
			}}
			ok, err := (&identityProviderService{idpRepo: repo}).IdentifierExists(context.Background(), "p")
			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.exists, ok)
		})
	}
}

// The repository answers gorm.ErrRecordNotFound for a tenant with no default;
// the port answers 0 so the caller reports its own not-found.
func TestIdentityProviderService_DefaultProviderID(t *testing.T) {
	cases := []struct {
		name   string
		found  *IdentityProvider
		err    error
		wantID int64
		wantEr error
	}{
		{"found", &IdentityProvider{IdentityProviderID: 5}, nil, 5, nil},
		{"none", &IdentityProvider{}, gorm.ErrRecordNotFound, 0, nil},
		{"read error", &IdentityProvider{}, assert.AnError, 0, assert.AnError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockIdentityProviderRepo{findDefaultByTenantIDFn: func(tenantID int64) (*IdentityProvider, error) {
				assert.Equal(t, int64(9), tenantID)
				return tc.found, tc.err
			}}
			id, err := (&identityProviderService{idpRepo: repo}).DefaultProviderID(context.Background(), 9)
			if tc.wantEr != nil {
				require.ErrorIs(t, err, tc.wantEr)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tc.wantID, id)
		})
	}
}

// A provider of another tenant is never surfaced (uuid.Nil), so a user's
// identity list cannot name it.
func TestIdentityProviderService_ProviderLabel(t *testing.T) {
	own := uuid.New()
	cases := []struct {
		name     string
		found    *IdentityProvider
		err      error
		wantUUID uuid.UUID
		wantName string
	}{
		{"own tenant", &IdentityProvider{IdentityProviderUUID: own, TenantID: 9, Name: "Built-in"}, nil, own, "Built-in"},
		{"other tenant", &IdentityProvider{IdentityProviderUUID: uuid.New(), TenantID: 10, Name: "Other"}, nil, uuid.Nil, ""},
		{"miss", nil, nil, uuid.Nil, ""},
		{"read error", nil, assert.AnError, uuid.Nil, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockIdentityProviderRepo{findByIDFn: func(id any, preloads ...string) (*IdentityProvider, error) {
				assert.Equal(t, int64(5), id)
				assert.Empty(t, preloads)
				return tc.found, tc.err
			}}
			u, name, err := (&identityProviderService{idpRepo: repo}).ProviderLabel(context.Background(), 9, 5)
			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.wantUUID, u)
			assert.Equal(t, tc.wantName, name)
		})
	}
}

// A client links only to a provider of its own tenant; another tenant's
// provider answers like a miss, and the read never loads the secret columns.
func TestIdentityProviderService_ProviderInTenant(t *testing.T) {
	cases := []struct {
		name     string
		found    *IdentityProvider
		err      error
		wantID   int64
		wantName string
	}{
		{"own tenant", &IdentityProvider{IdentityProviderID: 5, TenantID: 9, Name: "google"}, nil, 5, "google"},
		{"other tenant", &IdentityProvider{IdentityProviderID: 6, TenantID: 10, Name: "other"}, nil, 0, ""},
		{"miss", nil, nil, 0, ""},
		{"read error", nil, assert.AnError, 0, ""},
	}
	providerUUID := uuid.New()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockIdentityProviderRepo{findByUUIDSafeFn: func(id any, preloads ...string) (*IdentityProvider, error) {
				assert.Equal(t, providerUUID, id)
				assert.Empty(t, preloads)
				return tc.found, tc.err
			}}
			id, name, err := (&identityProviderService{idpRepo: repo}).ProviderInTenant(context.Background(), providerUUID, 9)
			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.wantID, id)
			assert.Equal(t, tc.wantName, name)
		})
	}
}

// A new client without a requested provider connects to the tenant's active
// built-in maintainerd provider; an inactive one, or an external provider
// marked system, is not used.
func TestIdentityProviderService_BuiltInProviderID(t *testing.T) {
	builtIn := func(provider, status string) *IdentityProvider {
		return &IdentityProvider{IdentityProviderID: 5, Provider: provider, Status: status, IsSystem: true}
	}
	cases := []struct {
		name   string
		found  *IdentityProvider
		err    error
		wantID int64
	}{
		{"active built-in", builtIn(shared.IDPProviderMaintainerd, shared.StatusActive), nil, 5},
		{"inactive built-in", builtIn(shared.IDPProviderMaintainerd, shared.StatusInactive), nil, 0},
		{"system provider of another kind", builtIn("google", shared.StatusActive), nil, 0},
		{"none", nil, nil, 0},
		{"read error", nil, assert.AnError, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockIdentityProviderRepo{findSystemByTenantIDFn: func(tenantID int64) (*IdentityProvider, error) {
				assert.Equal(t, int64(9), tenantID)
				return tc.found, tc.err
			}}
			id, err := (&identityProviderService{idpRepo: repo}).BuiltInProviderID(context.Background(), 9)
			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.wantID, id)
		})
	}
}

func TestIdentityProviderService_ProviderIsSystem(t *testing.T) {
	cases := []struct {
		name               string
		found              *IdentityProvider
		err                error
		wantSystem, wantOK bool
	}{
		{"built-in", &IdentityProvider{TenantID: 9, IsSystem: true}, nil, true, true},
		{"external", &IdentityProvider{TenantID: 9}, nil, false, true},
		{"other tenant", &IdentityProvider{TenantID: 10, IsSystem: true}, nil, false, false},
		{"miss", nil, nil, false, false},
		{"read error", nil, assert.AnError, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockIdentityProviderRepo{findByIDFn: func(id any, preloads ...string) (*IdentityProvider, error) {
				assert.Equal(t, int64(5), id)
				assert.Empty(t, preloads)
				return tc.found, tc.err
			}}
			isSystem, found, err := (&identityProviderService{idpRepo: repo}).ProviderIsSystem(context.Background(), 9, 5)
			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.wantSystem, isSystem)
			assert.Equal(t, tc.wantOK, found)
		})
	}
}

func TestIdentityProviderService_ProviderDisplayName(t *testing.T) {
	for name, tc := range map[string]struct {
		found *IdentityProvider
		err   error
		want  string
	}{
		"found":        {found: &IdentityProvider{TenantID: 9, DisplayName: "Acme staff"}, want: "Acme staff"},
		"other tenant": {found: &IdentityProvider{TenantID: 10, DisplayName: "Not yours"}},
		"miss":         {},
		"read error":   {err: assert.AnError},
	} {
		repo := &mockIdentityProviderRepo{findByIDFn: func(any, ...string) (*IdentityProvider, error) { return tc.found, tc.err }}
		got, err := (&identityProviderService{idpRepo: repo}).ProviderDisplayName(context.Background(), 9, 5)
		require.ErrorIs(t, err, tc.err, name)
		assert.Equal(t, tc.want, got, name)
	}
}
