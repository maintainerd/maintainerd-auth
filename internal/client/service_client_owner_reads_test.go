package client

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The client reads providers and themes through idp and branding (ADR-0005);
// these pin the answers the old raw reads gave.

func TestResolveInitialIdentityProvider(t *testing.T) {
	ctx := context.Background()
	own := uuid.New()
	providers := &mockIdentityProviderReader{
		findByUUIDFn: func(id any, _ ...string) (*IdentityProvider, error) {
			if id == own {
				return &IdentityProvider{IdentityProviderID: 3, TenantID: 1}, nil
			}
			return &IdentityProvider{IdentityProviderID: 4, TenantID: 2}, nil
		},
	}

	t.Run("requested provider of the tenant", func(t *testing.T) {
		id, err := (&clientService{providers: providers}).resolveInitialIdentityProvider(ctx, 1, " "+own.String()+" ")
		require.NoError(t, err)
		assert.Equal(t, int64(3), id)
	})
	t.Run("another tenant's provider answers like a missing one", func(t *testing.T) {
		_, err := (&clientService{providers: providers}).resolveInitialIdentityProvider(ctx, 1, uuid.NewString())
		assert.EqualError(t, err, "identity provider not found")
	})
	t.Run("invalid uuid", func(t *testing.T) {
		_, err := (&clientService{providers: providers}).resolveInitialIdentityProvider(ctx, 1, "nope")
		var v *apperror.ValidationError
		require.ErrorAs(t, err, &v)
	})
	t.Run("no uuid uses the built-in provider", func(t *testing.T) {
		svc := &clientService{providers: &mockIdentityProviderReader{builtInFn: func(tenantID int64) (int64, error) {
			assert.Equal(t, int64(1), tenantID)
			return 9, nil
		}}}
		id, err := svc.resolveInitialIdentityProvider(ctx, 1, "")
		require.NoError(t, err)
		assert.Equal(t, int64(9), id)
	})
	t.Run("no built-in provider", func(t *testing.T) {
		_, err := (&clientService{providers: &mockIdentityProviderReader{}}).resolveInitialIdentityProvider(ctx, 1, "")
		var nf *apperror.NotFoundError
		require.ErrorAs(t, err, &nf)
		assert.EqualError(t, err, "system identity provider not found")
	})
	t.Run("built-in read error is returned", func(t *testing.T) {
		svc := &clientService{providers: &mockIdentityProviderReader{builtInFn: func(int64) (int64, error) { return 0, assert.AnError }}}
		_, err := svc.resolveInitialIdentityProvider(ctx, 1, "")
		require.ErrorIs(t, err, assert.AnError)
	})
}

func TestResolveBrandingID(t *testing.T) {
	ctx := context.Background()
	theme := uuid.New()

	t.Run("found", func(t *testing.T) {
		svc := &clientService{brandings: &mockBrandingReader{brandingIDFn: func(id uuid.UUID, tenantID int64) (int64, error) {
			assert.Equal(t, theme, id)
			assert.Equal(t, int64(1), tenantID)
			return 8, nil
		}}}
		id, err := svc.resolveBrandingID(ctx, 1, theme)
		require.NoError(t, err)
		assert.Equal(t, int64(8), *id)
	})
	t.Run("miss", func(t *testing.T) {
		_, err := (&clientService{brandings: &mockBrandingReader{}}).resolveBrandingID(ctx, 1, theme)
		var nf *apperror.NotFoundError
		require.ErrorAs(t, err, &nf)
		assert.EqualError(t, err, "branding not found")
	})
	t.Run("read error", func(t *testing.T) {
		svc := &clientService{brandings: &mockBrandingReader{brandingIDFn: func(uuid.UUID, int64) (int64, error) { return 0, assert.AnError }}}
		_, err := svc.resolveBrandingID(ctx, 1, theme)
		require.ErrorIs(t, err, assert.AnError)
	})
}

// Without the preloaded relation the guard asks idp, and fails closed on a
// miss or an error.
func TestIsBuiltInConnection_ResolvesThroughIDP(t *testing.T) {
	ctx := context.Background()
	conn := &ClientIdentityProvider{TenantID: 1, IdentityProviderID: 5}
	reader := func(p *IdentityProvider, err error) *mockIdentityProviderReader {
		return &mockIdentityProviderReader{findByIDFn: func(id int64) (*IdentityProvider, error) {
			assert.Equal(t, int64(5), id)
			return p, err
		}}
	}
	cases := []struct {
		name    string
		reader  *mockIdentityProviderReader
		want    bool
		wantErr error
	}{
		{"built-in", reader(&IdentityProvider{TenantID: 1, IsSystem: true}, nil), true, nil},
		{"external", reader(&IdentityProvider{TenantID: 1}, nil), false, nil},
		{"miss fails closed", reader(nil, nil), true, nil},
		{"error fails closed", reader(nil, assert.AnError), true, assert.AnError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := (&clientService{providers: tc.reader}).isBuiltInConnection(ctx, conn)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tc.want, got)
		})
	}
}

// A provider filter that is not a uuid lists nothing, as the old lookup did.
func TestClientService_Get_InvalidProviderFilterListsNothing(t *testing.T) {
	bad := "not-a-uuid"
	svc := buildClientService(t, &mockClientRepo{}, &mockIdentityProviderReader{}, &mockActorReader{})
	res, err := svc.Get(context.Background(), ClientServiceGetFilter{TenantID: 1, IdentityProviderUUID: &bad})
	require.NoError(t, err)
	assert.Empty(t, res.Data)
}
