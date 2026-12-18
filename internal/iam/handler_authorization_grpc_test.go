package iam

import (
	"context"
	"testing"

	authv1 "github.com/maintainerd/maintainerd-auth/api/gen/maintainerd/auth/v1"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestAuthorizationGRPCHandler_Authorize(t *testing.T) {
	// The old version of this test asserted the principal came from the request
	// body and never passed a token at all. That is the bug: the body-supplied
	// principal let any valid token probe decisions for any principal, and because
	// the message carries no tenant, TenantID stayed 0 and PolicyBundle rejected
	// every call as "principal bundle unavailable".
	h := NewAuthorizationGRPCHandler(&mockAuthorizationService{
		authorizeFn: func(req AuthzRequest) Decision {
			assert.Equal(t, "auth", req.Principal)
			assert.Equal(t, int64(77), req.TenantID)
			assert.Equal(t, "user:read", req.Action)
			return Decision{Allowed: true, Reason: "matched allow"}
		},
	})
	ctx := middleware.ContextWithJWTClaims(context.Background(), &middleware.JWTClaims{
		Service: "auth", SubjectType: "service", TenantID: 77,
	})

	res, err := h.Authorize(ctx, &authv1.AuthorizeRequest{Principal: "auth", Action: "user:read", Resource: "user:*"})

	require.NoError(t, err)
	assert.True(t, res.Allowed)
	assert.Equal(t, "matched allow", res.Reason)

	// IAM-008: naming another principal is a query the caller must be granted
	// (policy:decision:query on the principal's MRN); never answered about the
	// caller.
	queried := NewAuthorizationGRPCHandler(&mockAuthorizationService{
		authorizeFn: func(req AuthzRequest) Decision {
			if req.Action == permDecisionQuery {
				assert.Equal(t, "auth", req.Principal)
				assert.Equal(t, "mrn:auth:acme::service/billing", req.Resource)
				return Decision{Allowed: req.Resource == "mrn:auth:acme::service/billing"}
			}
			assert.Equal(t, "billing", req.Principal)
			return Decision{Allowed: true, Reason: "matched allow"}
		},
	})
	qctx := middleware.ContextWithJWTClaims(context.Background(), &middleware.JWTClaims{
		Service: "auth", SubjectType: "service", TenantID: 77, ProviderID: "acme",
	})
	res, err = queried.Authorize(qctx, &authv1.AuthorizeRequest{Principal: "billing", Action: "user:read", Resource: "user:*"})
	require.NoError(t, err)
	assert.True(t, res.Allowed)

	denied := NewAuthorizationGRPCHandler(&mockAuthorizationService{
		authorizeFn: func(req AuthzRequest) Decision {
			assert.Equal(t, permDecisionQuery, req.Action, "the target must not be evaluated without the query grant")
			return Decision{}
		},
	})
	_, err = denied.Authorize(qctx, &authv1.AuthorizeRequest{Principal: "impersonated", Action: "user:read", Resource: "user:*"})
	assert.Equal(t, codes.PermissionDenied, status.Code(err))

	// A delegated (act) token never asks about others.
	dctx := middleware.ContextWithJWTClaims(context.Background(), &middleware.JWTClaims{
		Service: "auth", TenantID: 77, ProviderID: "acme", Actor: "auth-client",
	})
	_, err = denied.Authorize(dctx, &authv1.AuthorizeRequest{Principal: "billing", Action: "user:read", Resource: "user:*"})
	assert.Equal(t, codes.PermissionDenied, status.Code(err))
}

func TestAuthorizationGRPCHandler_Authorize_RejectsUnusableTokens(t *testing.T) {
	// Reached only if the handler ignores the token and trusts the body.
	h := NewAuthorizationGRPCHandler(&mockAuthorizationService{
		authorizeFn: func(AuthzRequest) Decision {
			t.Fatal("authorization must not be evaluated without a usable token")
			return Decision{}
		},
	})

	for _, tc := range []struct {
		name   string
		ctx    context.Context
		expect codes.Code
	}{
		{
			name:   "no claims",
			ctx:    context.Background(),
			expect: codes.Unauthenticated,
		},
		{
			// A user token has no service principal to answer for.
			name:   "no principal",
			ctx:    middleware.ContextWithJWTClaims(context.Background(), &middleware.JWTClaims{SubjectType: "user", TenantID: 77}),
			expect: codes.PermissionDenied,
		},
		{
			// Tenant 0 would be evaluated against whichever tenant's policies were
			// found first, so it is refused rather than silently answered.
			name:   "no tenant",
			ctx:    middleware.ContextWithJWTClaims(context.Background(), &middleware.JWTClaims{Service: "auth", SubjectType: "service"}),
			expect: codes.PermissionDenied,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, err := h.Authorize(tc.ctx, &authv1.AuthorizeRequest{Principal: "auth", Action: "user:read", Resource: "user:*"})

			assert.Nil(t, res)
			assert.Equal(t, tc.expect, status.Code(err))
		})
	}
}

// Transport parity with the REST twin: a resource claiming the MRN scheme that
// cannot be parsed is refused as InvalidArgument and never reaches the
// evaluator, where falling through to legacy matching could glob-match it.
func TestAuthorizationGRPCHandler_Authorize_RefusesMalformedMRNResource(t *testing.T) {
	h := NewAuthorizationGRPCHandler(&mockAuthorizationService{
		authorizeFn: func(AuthzRequest) Decision {
			t.Fatal("a malformed MRN resource must not reach the evaluator")
			return Decision{}
		},
	})
	ctx := middleware.ContextWithJWTClaims(context.Background(), &middleware.JWTClaims{
		Service: "auth", SubjectType: "service", TenantID: 77,
	})

	res, err := h.Authorize(ctx, &authv1.AuthorizeRequest{Action: "storage:read", Resource: "mrn:storage:acme"})

	assert.Nil(t, res)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

// IAM-031: the runtime home of the bundle answers exactly like the deprecated
// ServiceService twin: the caller's own bundle, its tenant from the token.
func TestAuthorizationGRPCHandler_GetMyPolicyBundle(t *testing.T) {
	serviceCtx := middleware.ContextWithJWTClaims(context.Background(), &middleware.JWTClaims{
		Service: "billing", SubjectType: "service", ClientID: "client-1", TenantID: 7,
	})
	bundleFor := func(t *testing.T) *mockAuthorizationService {
		return &mockAuthorizationService{policyBundleFn: func(identity ServiceIdentity) (*PolicyBundle, string, error) {
			assert.Equal(t, ServiceIdentity{ServiceName: "billing", ClientID: "client-1", TenantID: 7}, identity)
			return &PolicyBundle{Service: "billing", Version: "v7"}, `"v7"`, nil
		}}
	}

	t.Run("the caller's own bundle", func(t *testing.T) {
		resp, err := NewAuthorizationGRPCHandler(bundleFor(t)).GetMyPolicyBundle(serviceCtx, &authv1.AuthorizationServiceGetMyPolicyBundleRequest{})
		require.NoError(t, err)
		assert.Equal(t, "billing", resp.GetBundle().GetService())
		assert.Equal(t, `"v7"`, resp.GetEtag())
		assert.False(t, resp.GetNotModified())
	})

	t.Run("a matching etag carries no bundle; a stale one does", func(t *testing.T) {
		h := NewAuthorizationGRPCHandler(bundleFor(t))
		resp, err := h.GetMyPolicyBundle(serviceCtx, &authv1.AuthorizationServiceGetMyPolicyBundleRequest{IfNoneMatch: `"v7"`})
		require.NoError(t, err)
		assert.True(t, resp.GetNotModified())
		assert.Nil(t, resp.GetBundle())

		resp, err = h.GetMyPolicyBundle(serviceCtx, &authv1.AuthorizationServiceGetMyPolicyBundleRequest{IfNoneMatch: `"v6"`})
		require.NoError(t, err)
		assert.False(t, resp.GetNotModified())
		assert.NotNil(t, resp.GetBundle())
	})

	t.Run("denied: no token, a user token, a delegated token", func(t *testing.T) {
		h := NewAuthorizationGRPCHandler(&mockAuthorizationService{policyBundleFn: func(ServiceIdentity) (*PolicyBundle, string, error) {
			t.Fatal("an identity that is not the service's own reached the bundle")
			return nil, "", nil
		}})
		for name, ctx := range map[string]context.Context{
			"no token": context.Background(),
			"user":     middleware.ContextWithJWTClaims(context.Background(), &middleware.JWTClaims{Sub: "user-1", TenantID: 7}),
			// A delegated token's authority is bounded by its user, which a bundle cannot express.
			"delegated": middleware.ContextWithJWTClaims(context.Background(), &middleware.JWTClaims{
				Service: "billing", SubjectType: "service", ClientID: "client-1", TenantID: 7, Actor: "client-1",
			}),
		} {
			_, err := h.GetMyPolicyBundle(ctx, &authv1.AuthorizationServiceGetMyPolicyBundleRequest{})
			assert.Equal(t, codes.Unauthenticated, status.Code(err), name)
		}
	})

	t.Run("a missing PDP or a service error fails closed", func(t *testing.T) {
		_, err := NewAuthorizationGRPCHandler(nil).GetMyPolicyBundle(serviceCtx, &authv1.AuthorizationServiceGetMyPolicyBundleRequest{})
		assert.Equal(t, codes.Internal, status.Code(err))

		_, err = NewAuthorizationGRPCHandler(&mockAuthorizationService{policyBundleFn: func(ServiceIdentity) (*PolicyBundle, string, error) {
			return nil, "", apperror.NewForbidden("this token is not bound to a tenant")
		}}).GetMyPolicyBundle(serviceCtx, &authv1.AuthorizationServiceGetMyPolicyBundleRequest{})
		assert.Equal(t, codes.PermissionDenied, status.Code(err))
	})
}
