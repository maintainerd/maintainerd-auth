package federation

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// fakeActors answers the acting admin's effective permissions by user id.
type fakeActors struct {
	held map[int64][]string
	err  error
}

func (f fakeActors) EffectivePermissions(_ context.Context, userID, _ int64) ([]shared.PermissionRef, error) {
	if f.err != nil {
		return nil, f.err
	}
	var refs []shared.PermissionRef
	for _, n := range f.held[userID] {
		refs = append(refs, shared.PermissionRef{Name: n})
	}
	return refs, nil
}

func scopeSvc(t *testing.T, clientScopes []string, actors ActorPermissionReader, repo WorkloadIdentityFederationRepository) (WorkloadIdentityFederationService, uuid.UUID) {
	t.Helper()
	clientUUID := uuid.New()
	clients := &fakeClients{byID: map[int64]*shared.WorkloadClientRef{9: {
		ClientID: 9, ClientUUID: clientUUID, TenantID: 4, Status: "active", AllowedScopes: clientScopes,
	}}}
	return newTestWIFService(t, WorkloadIdentityFederationDeps{
		Clients: clients, Actors: actors, Repo: repo, Audiences: allowAudience{},
	}), clientUUID
}

// IAM-044: allowed_scopes is the most a federation may ever grant, so create and
// update refuse a scope the client may not have (400) and an elevated scope the
// acting admin does not hold (403).
func TestWorkloadFederation_CreateRefusesScopesOutsideAuthority(t *testing.T) {
	actors := fakeActors{held: map[int64][]string{42: {"workload-identity-federation:create", "user:read"}}}
	actor := int64(42)

	t.Run("a scope the client does not have is a validation error naming it", func(t *testing.T) {
		svc, clientUUID := scopeSvc(t, []string{"user:read"}, actors, nil)
		_, err := svc.Create(context.Background(), 4, WorkloadIdentityFederationCreateInput{
			ClientUUID: clientUUID, Audience: "orders-api", ActorUserID: &actor,
			AllowedScopes: []string{"user:read", "user:delete"},
		})
		var vErr *apperror.ValidationError
		require.ErrorAs(t, err, &vErr)
		assert.Contains(t, err.Error(), "user:delete")
	})

	t.Run("a scope the client has but the admin does not hold is forbidden", func(t *testing.T) {
		svc, clientUUID := scopeSvc(t, []string{"user:read", "user:delete"}, actors, nil)
		_, err := svc.Create(context.Background(), 4, WorkloadIdentityFederationCreateInput{
			ClientUUID: clientUUID, Audience: "orders-api", ActorUserID: &actor,
			AllowedScopes: []string{"user:read", "user:delete"},
		})
		var fErr *apperror.ForbiddenError
		require.ErrorAs(t, err, &fErr)
		assert.Contains(t, err.Error(), "user:delete")
	})

	t.Run("an unreadable actor permission set fails closed", func(t *testing.T) {
		svc, clientUUID := scopeSvc(t, []string{"user:read"}, fakeActors{err: errors.New("db down")}, nil)
		_, err := svc.Create(context.Background(), 4, WorkloadIdentityFederationCreateInput{
			ClientUUID: clientUUID, Audience: "orders-api", ActorUserID: &actor,
			AllowedScopes: []string{"user:read"},
		})
		var iErr *apperror.InternalError
		require.ErrorAs(t, err, &iErr)
	})

	t.Run("no actor reader fails closed for an elevated scope", func(t *testing.T) {
		svc, clientUUID := scopeSvc(t, []string{"user:read"}, nil, nil)
		_, err := svc.Create(context.Background(), 4, WorkloadIdentityFederationCreateInput{
			ClientUUID: clientUUID, Audience: "orders-api", ActorUserID: &actor,
			AllowedScopes: []string{"user:read"},
		})
		var iErr *apperror.InternalError
		require.ErrorAs(t, err, &iErr)
	})
}

func TestWorkloadFederation_ScopeAuthorityHelper(t *testing.T) {
	ctx := context.Background()
	actor := int64(42)
	svc := &workloadIdentityFederationService{actors: fakeActors{held: map[int64][]string{42: {"user:read"}}}}

	t.Run("held scopes within the client pass", func(t *testing.T) {
		require.NoError(t, svc.assertScopesWithinAuthority(ctx, 4, &actor, []string{"user:read", "openid"}, []string{"user:read", "openid"}, nil))
	})
	t.Run("a non-elevated scope the client has needs no actor lookup", func(t *testing.T) {
		bare := &workloadIdentityFederationService{}
		require.NoError(t, bare.assertScopesWithinAuthority(ctx, 4, &actor, []string{"openid"}, []string{"openid"}, nil))
	})
	t.Run("the gRPC path has no acting user and checks the client only", func(t *testing.T) {
		require.NoError(t, svc.assertScopesWithinAuthority(ctx, 4, nil, []string{"user:delete"}, []string{"user:delete"}, nil))
		require.Error(t, svc.assertScopesWithinAuthority(ctx, 4, nil, []string{"user:read"}, []string{"user:delete"}, nil))
	})
	t.Run("scopes already stored are not re-checked", func(t *testing.T) {
		require.NoError(t, svc.assertScopesWithinAuthority(ctx, 4, &actor, nil, []string{"user:delete"}, []string{"user:delete"}))
	})
}

func TestWorkloadFederation_UpdateRefusesAddedScopesOutsideAuthority(t *testing.T) {
	fedUUID := uuid.New()
	fed := WorkloadIdentityFederation{
		WorkloadIdentityFederationUUID: fedUUID, TenantID: 4, ClientID: 9, Name: "ci",
		IssuerURL: "https://token.actions.githubusercontent.com", Audience: "orders-api", SubjectClaim: "sub",
		AllowedScopes: []string{"user:read"},
	}
	actor := int64(42)
	actors := fakeActors{held: map[int64][]string{42: {"user:read"}}}
	in := func(scopes ...string) WorkloadIdentityFederationUpdateInput {
		return WorkloadIdentityFederationUpdateInput{Name: "ci", IssuerURL: fed.IssuerURL, Audience: fed.Audience, AllowedScopes: scopes, ActorUserID: &actor}
	}

	t.Run("a scope the admin does not hold is forbidden", func(t *testing.T) {
		svc, _ := scopeSvc(t, []string{"user:read", "user:delete"}, actors, &auditWIFRepo{fed: fed})
		_, err := svc.Update(context.Background(), 4, fedUUID, in("user:read", "user:delete"))
		var fErr *apperror.ForbiddenError
		require.ErrorAs(t, err, &fErr)
	})
	t.Run("a scope outside the client is a validation error", func(t *testing.T) {
		svc, _ := scopeSvc(t, []string{"user:read"}, actors, &auditWIFRepo{fed: fed})
		_, err := svc.Update(context.Background(), 4, fedUUID, in("user:read", "user:delete"))
		var vErr *apperror.ValidationError
		require.ErrorAs(t, err, &vErr)
	})
	t.Run("keeping the stored scopes passes", func(t *testing.T) {
		svc, _ := scopeSvc(t, []string{"user:read"}, actors, &auditWIFRepo{fed: fed})
		_, err := svc.Update(context.Background(), 4, fedUUID, in("user:read"))
		require.NoError(t, err)
	})
	t.Run("a federation whose client is gone is not found", func(t *testing.T) {
		svc, _ := scopeSvc(t, nil, actors, &auditWIFRepo{fed: func() WorkloadIdentityFederation { f := fed; f.ClientID = 77; return f }()})
		_, err := svc.Update(context.Background(), 4, fedUUID, in("user:read"))
		require.Error(t, err)
	})
}
