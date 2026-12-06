package oauth

import (
	"cmp"
	"context"
	"fmt"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// fakeAudiences is the client domain's audience rule (ClientAudienceChecker,
// ConsentAudiences) for these tests.
type fakeAudiences struct {
	linked  bool
	err     error
	name    string
	nameErr error
	asked   []string
}

func (f *fakeAudiences) IsClientAudience(_ context.Context, tenantID, clientID int64, target string) (bool, error) {
	f.asked = append(f.asked, fmt.Sprintf("%d/%d/%s", tenantID, clientID, target))
	return f.linked, f.err
}

func (f *fakeAudiences) IsServiceAPI(_ context.Context, tenantID, serviceID int64, identifiers []string) (bool, error) {
	f.asked = append(f.asked, fmt.Sprintf("%d/svc%d/%v", tenantID, serviceID, identifiers))
	return f.linked, f.err
}

func (f *fakeAudiences) APIDisplayName(context.Context, int64, string) (string, error) {
	return f.name, f.nameErr
}

func TestResolveRequestedAudience(t *testing.T) {
	ctx := context.Background()
	client := &Client{ClientID: 10, TenantID: 1}

	t.Run("no audience and no resource means the caller named nothing", func(t *testing.T) {
		aud, oerr := resolveRequestedAudience(ctx, &fakeAudiences{}, client, "", "")
		require.Nil(t, oerr)
		assert.Empty(t, aud)
	})

	t.Run("an API the client is granted resolves", func(t *testing.T) {
		audiences := &fakeAudiences{linked: true}
		aud, oerr := resolveRequestedAudience(ctx, audiences, client, "https://api.example.com", "")
		require.Nil(t, oerr)
		assert.Equal(t, "https://api.example.com", aud)
		assert.Equal(t, []string{"1/10/https://api.example.com"}, audiences.asked)
	})

	t.Run("an API the client is NOT granted is invalid_target", func(t *testing.T) {
		_, oerr := resolveRequestedAudience(ctx, &fakeAudiences{}, client, "https://api.example.com", "")
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_target", oerr.Code)
	})

	// Fails CLOSED: an audience that cannot be verified must never be minted onto
	// a token, because `aud` is what a resource server trusts.
	t.Run("a query error is invalid_target, not a pass", func(t *testing.T) {
		_, oerr := resolveRequestedAudience(ctx, &fakeAudiences{linked: true, err: assert.AnError}, client, "https://api.example.com", "")
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_target", oerr.Code)
	})

	t.Run("a nil checker is invalid_target", func(t *testing.T) {
		_, oerr := resolveRequestedAudience(ctx, nil, client, "https://api.example.com", "")
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_target", oerr.Code)
	})

	t.Run("a nil client is invalid_target", func(t *testing.T) {
		_, oerr := resolveRequestedAudience(ctx, &fakeAudiences{linked: true}, nil, "https://api.example.com", "")
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_target", oerr.Code)
	})

	t.Run("resource must be an absolute URI without a fragment", func(t *testing.T) {
		for _, bad := range []string{"not-a-uri", "https://api.example.com/#frag"} {
			_, oerr := resolveRequestedAudience(ctx, &fakeAudiences{linked: true}, client, "", bad)
			require.NotNil(t, oerr, bad)
			assert.Equal(t, "invalid_target", oerr.Code)
		}
	})

	t.Run("audience and resource may not name different targets", func(t *testing.T) {
		_, oerr := resolveRequestedAudience(ctx, &fakeAudiences{linked: true}, client, "https://a.example.com", "https://b.example.com")
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_target", oerr.Code)
	})
}

func TestResolveClientAudience(t *testing.T) {
	ctx := context.Background()
	t.Run("a linked API resolves", func(t *testing.T) {
		aud, err := ResolveClientAudience(ctx, &fakeAudiences{linked: true}, 1, 10, "", "https://api.example.com")
		require.NoError(t, err)
		assert.Equal(t, "https://api.example.com", aud)
	})
	t.Run("nothing requested is empty", func(t *testing.T) {
		aud, err := ResolveClientAudience(ctx, &fakeAudiences{}, 1, 10, "", "")
		require.NoError(t, err)
		assert.Empty(t, aud)
	})
	t.Run("an unlinked API is a validation error", func(t *testing.T) {
		_, err := ResolveClientAudience(ctx, &fakeAudiences{}, 1, 10, "https://api.example.com", "")
		var appErr *apperror.ValidationError
		require.ErrorAs(t, err, &appErr)
	})
}

// normalizeRequestedTarget is the single parser both token-exchange legs run on
// the caller's `audience`/`resource`. The keyless workload-identity leg reaches
// it in OAuthTokenExchangeHandler.Exchange before the federation exchanger sees a
// target, so the federation domain never parses a raw caller parameter itself.
func TestNormalizeRequestedTarget(t *testing.T) {
	t.Run("naming nothing is not an error", func(t *testing.T) {
		target, oerr := normalizeRequestedTarget("", "")
		require.Nil(t, oerr)
		assert.Empty(t, target)
	})

	t.Run("resource alone becomes the target", func(t *testing.T) {
		target, oerr := normalizeRequestedTarget("", " https://api.example.com ")
		require.Nil(t, oerr)
		assert.Equal(t, "https://api.example.com", target)
	})

	t.Run("audience and a matching resource collapse to one target", func(t *testing.T) {
		target, oerr := normalizeRequestedTarget("https://api.example.com", "https://api.example.com")
		require.Nil(t, oerr)
		assert.Equal(t, "https://api.example.com", target)
	})

	t.Run("conflicting targets are invalid_target", func(t *testing.T) {
		_, oerr := normalizeRequestedTarget("https://a.example.com", "https://b.example.com")
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_target", oerr.Code)
	})

	t.Run("a resource that is not an absolute fragment-free URI is invalid_target", func(t *testing.T) {
		for _, bad := range []string{"not-a-uri", "https://api.example.com/#frag"} {
			_, oerr := normalizeRequestedTarget("", bad)
			require.NotNil(t, oerr, bad)
			assert.Equal(t, "invalid_target", oerr.Code)
		}
	})
}

func TestVerifyClientAudience(t *testing.T) {
	ctx := context.Background()
	t.Run("an API the client is granted verifies", func(t *testing.T) {
		assert.Nil(t, VerifyClientAudience(ctx, &fakeAudiences{linked: true}, 1, 10, "https://api.example.com"))
	})

	t.Run("an API the client is not granted is refused", func(t *testing.T) {
		oerr := VerifyClientAudience(ctx, &fakeAudiences{}, 1, 10, "https://evil.example.com")
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_target", oerr.Code)
		assert.Contains(t, oerr.Description, "not an API this client may request")
	})

	// Fails CLOSED on every "cannot tell": a target nobody checked must not end up
	// in `aud`, because that claim is exactly what a resource server trusts.
	t.Run("a query error is refused, not allowed", func(t *testing.T) {
		oerr := VerifyClientAudience(ctx, &fakeAudiences{linked: true, err: assert.AnError}, 1, 10, "https://api.example.com")
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_target", oerr.Code)
		assert.Contains(t, oerr.Description, "could not be verified")
	})

	t.Run("a nil checker is refused, not allowed", func(t *testing.T) {
		oerr := VerifyClientAudience(ctx, nil, 1, 10, "https://api.example.com")
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_target", oerr.Code)
	})

	t.Run("a blank target is refused rather than read as no restriction", func(t *testing.T) {
		audiences := &fakeAudiences{linked: true}
		oerr := VerifyClientAudience(ctx, audiences, 1, 10, "   ")
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_target", oerr.Code)
		assert.Empty(t, audiences.asked)
	})
}

// The keyless workload-identity audience rule is NOT tested here. It used to be
// (TestResolveWorkloadAudience, against oauth.ResolveWorkloadAudience), but that
// resolver had no caller: the keyless path is decided by
// federation.resolveWorkloadAudience, which admits only the federation's
// registered audience and is covered by internal/federation/workload_audience_test.go.
// The two rules had already drifted — the dead one also admitted any
// client_apis-linked target — so this file was asserting a looser rule than the
// server enforces, which is worse than no test at all. What this package still
// owns for that path is the parameter parsing, covered by
// TestNormalizeRequestedTarget above and by
// TestOAuthTokenExchangeHandler_WorkloadIdentityTargetIsValidated.

// sqlAudiences answers the audience rule with the client domain's queries on a
// test's sqlmock db, so tests that script a whole query sequence keep it.
type sqlAudiences struct{ db *gorm.DB }

// testAPIRow reads apis the way client.API does (soft-delete scoped).
type testAPIRow struct {
	APIID       int64 `gorm:"column:api_id"`
	Name        string
	DisplayName string
	DeletedAt   gorm.DeletedAt
}

func (testAPIRow) TableName() string { return "apis" }

func (a sqlAudiences) IsClientAudience(ctx context.Context, tenantID, clientID int64, target string) (bool, error) {
	var n int64
	err := a.db.WithContext(ctx).Model(&testAPIRow{}).
		Joins("JOIN client_apis ON client_apis.api_id = apis.api_id").
		Where("apis.tenant_id = ? AND apis.identifier = ? AND client_apis.client_id = ?", tenantID, target, clientID).
		Count(&n).Error
	return n > 0, err
}

// UserPermissionNamesForAudience grants nothing; the permission tests use
// fixedPermissions.
func (a sqlAudiences) UserPermissionNamesForAudience(context.Context, int64, int64, int64, string) ([]string, error) {
	return nil, nil
}

// fixedPermissions is a TokenAudiences whose user permissions are names.
type fixedPermissions struct {
	sqlAudiences
	names []string
	err   error
	got   []any
}

func (f *fixedPermissions) UserPermissionNamesForAudience(_ context.Context, userID, tenantID, clientID int64, apiAudience string) ([]string, error) {
	f.got = []any{userID, tenantID, clientID, apiAudience}
	return f.names, f.err
}

func (a sqlAudiences) IsServiceAPI(ctx context.Context, tenantID, serviceID int64, identifiers []string) (bool, error) {
	var n int64
	err := a.db.WithContext(ctx).Model(&testAPIRow{}).
		Where("tenant_id = ? AND service_id = ? AND identifier IN ?", tenantID, serviceID, identifiers).
		Count(&n).Error
	return n > 0, err
}

func (a sqlAudiences) APIDisplayName(ctx context.Context, tenantID int64, identifier string) (string, error) {
	var api testAPIRow
	if err := a.db.WithContext(ctx).Where("tenant_id = ? AND identifier = ?", tenantID, identifier).Limit(1).Find(&api).Error; err != nil {
		return "", err
	}
	return cmp.Or(api.DisplayName, api.Name), nil
}

func TestSubjectTokenAddressedTo_ServiceAPI(t *testing.T) {
	ctx := context.Background()
	serviceID := int64(42)
	id := "my-client"
	client := &Client{ClientID: 10, TenantID: 1, Identifier: &id, ServiceID: &serviceID}
	claims := map[string]any{"aud": "https://orders.example.com"}

	t.Run("an aud that is an API of the requester's service", func(t *testing.T) {
		audiences := &fakeAudiences{linked: true}
		assert.True(t, subjectTokenAddressedTo(ctx, audiences, claims, client))
		assert.Equal(t, []string{"1/svc42/[https://orders.example.com]"}, audiences.asked)
	})
	t.Run("an aud of another service", func(t *testing.T) {
		assert.False(t, subjectTokenAddressedTo(ctx, &fakeAudiences{}, claims, client))
	})
	t.Run("a lookup error fails closed", func(t *testing.T) {
		assert.False(t, subjectTokenAddressedTo(ctx, &fakeAudiences{linked: true, err: assert.AnError}, claims, client))
	})
	t.Run("no checker fails closed", func(t *testing.T) {
		assert.False(t, subjectTokenAddressedTo(ctx, nil, claims, client))
	})
	t.Run("a client with no service never asks", func(t *testing.T) {
		audiences := &fakeAudiences{linked: true}
		assert.False(t, subjectTokenAddressedTo(ctx, audiences, claims, &Client{ClientID: 10, TenantID: 1, Identifier: &id}))
		assert.Empty(t, audiences.asked)
	})
}

// AudienceRule is what federation and idp receive in place of their own copy
// of the rule.
func TestAudienceRule(t *testing.T) {
	ctx := context.Background()
	t.Run("verify passes a linked API and is a nil error, not a typed nil", func(t *testing.T) {
		assert.NoError(t, AudienceRule{Audiences: &fakeAudiences{linked: true}}.VerifyClientAudience(ctx, 1, 10, "https://api.example.com"))
	})
	t.Run("verify refuses an unlinked API as invalid_target", func(t *testing.T) {
		err := AudienceRule{Audiences: &fakeAudiences{}}.VerifyClientAudience(ctx, 1, 10, "https://api.example.com")
		var oerr *apperror.OAuthError
		require.ErrorAs(t, err, &oerr)
		assert.Equal(t, "invalid_target", oerr.Code)
	})
	t.Run("resolve returns the verified target", func(t *testing.T) {
		aud, err := AudienceRule{Audiences: &fakeAudiences{linked: true}}.ResolveAudience(ctx, 1, 10, "https://api.example.com", "")
		require.NoError(t, err)
		assert.Equal(t, "https://api.example.com", aud)
	})
}
