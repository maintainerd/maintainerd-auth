package idp

import (
	"context"
	"testing"

	"github.com/google/uuid"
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
