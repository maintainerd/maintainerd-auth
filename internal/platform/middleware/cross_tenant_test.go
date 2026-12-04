package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
)

type recordingCrossTenantPolicy struct {
	root  int64
	err   error
	deny  error
	asked *[]CrossTenantPrincipal
}

func (p recordingCrossTenantPolicy) RootTenantID(context.Context) (int64, error) {
	return p.root, p.err
}

func (p recordingCrossTenantPolicy) AllowOnTenant(_ context.Context, pr CrossTenantPrincipal, _ string, _ int64) error {
	if p.asked != nil {
		*p.asked = append(*p.asked, pr)
	}
	return p.deny
}

const (
	ctRoot, ctA, ctB int64 = 1, 10, 20
)

// caller builds what the transports build: the principal (and so the scope)
// from the verified credential, the claims, and the installed policy.
func caller(tenantID int64, user *authctx.AuthUser, claims *JWTClaims, p CrossTenantPolicy, mutating bool) context.Context {
	ctx := context.Background()
	if claims != nil {
		ctx = ContextWithJWTClaims(ctx, claims)
	}
	auth := &authctx.AuthContext{User: user}
	if tenantID != 0 {
		auth.Tenant = &authctx.AuthTenant{TenantID: tenantID}
	}
	ctx = WithAuthContextValue(ctx, auth)
	if p != nil {
		ctx = WithCrossTenantPolicy(ctx, p, mutating)
	}
	return ctx
}

func admin(perms ...string) *authctx.AuthUser {
	var ps []authctx.AuthPermission
	for _, p := range perms {
		ps = append(ps, authctx.AuthPermission{Name: p})
	}
	return &authctx.AuthUser{UserID: 7, UserUUID: uuid.New(), Roles: []authctx.AuthRole{{Name: "r", Permissions: ps}}}
}

// MTN-004: one rule decides every cross-tenant call, and it fails closed.
func TestAuthorizeCrossTenant(t *testing.T) {
	allow := recordingCrossTenantPolicy{root: ctRoot}
	svc := &JWTClaims{Service: "core"}
	fresh := &JWTClaims{ACR: jwt.ACRLevel2, AuthTime: time.Now().Unix()}
	stale := &JWTClaims{ACR: "1", AuthTime: time.Now().Unix()}

	cases := []struct {
		name   string
		ctx    context.Context
		target int64
		ok     bool
	}{
		{"no principal", context.Background(), ctA, false},
		{"zero target", caller(ctRoot, nil, svc, allow, false), 0, false},
		{"own tenant needs no grant", caller(ctA, nil, nil, nil, false), ctA, true},
		{"regular tenant on another tenant", caller(ctA, nil, svc, allow, false), ctB, false},
		{"root service the policy allows", caller(ctRoot, nil, svc, allow, false), ctA, true},
		{"root service the policy denies", caller(ctRoot, nil, svc, recordingCrossTenantPolicy{root: ctRoot, deny: errors.New("no")}, false), ctA, false},
		{"no policy installed", caller(ctRoot, nil, svc, nil, false), ctA, false},
		{"root tenant unknown", caller(ctRoot, nil, svc, recordingCrossTenantPolicy{}, false), ctA, false},
		{"root lookup fails", caller(ctRoot, nil, svc, recordingCrossTenantPolicy{root: ctRoot, err: errors.New("db")}, false), ctA, false},
		{"root user without the permission", caller(ctRoot, admin("tenant:read"), &JWTClaims{}, allow, false), ctA, false},
		{"root user reads with the permission", caller(ctRoot, admin("tenant:update"), &JWTClaims{}, allow, false), ctA, true},
		{"root user changes state without step-up", caller(ctRoot, admin("tenant:update"), stale, allow, true), ctA, false},
		{"root user changes state with fresh step-up", caller(ctRoot, admin("tenant:update"), fresh, allow, true), ctA, true},
		{"root service changes state (PDP only)", caller(ctRoot, nil, svc, allow, true), ctA, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, err := AuthorizeCrossTenant(tc.ctx, "tenant:update", tc.target)
			if !tc.ok {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			s := tenancy.FromContext(ctx)
			require.NotNil(t, s)
			assert.Equal(t, tc.target, s.TenantID)
			assert.Equal(t, tc.target != s.ActorTenant, s.CrossTenant)
		})
	}

	// TST-013: a regular tenant naming another tenant gets the 404 a missing
	// tenant gets, not a 403 that confirms it exists.
	t.Run("a regular tenant naming another tenant gets not found", func(t *testing.T) {
		_, err := AuthorizeCrossTenant(caller(ctA, nil, svc, allow, false), "tenant:update", ctB)
		var notFound *apperror.NotFoundError
		require.ErrorAs(t, err, &notFound)
		// The same error tenantService.GetByUUID returns for a missing tenant.
		assert.Equal(t, apperror.NewNotFound("tenant not found"), err)
	})

	t.Run("the PDP is asked as the service, else the user", func(t *testing.T) {
		var asked []CrossTenantPrincipal
		p := recordingCrossTenantPolicy{root: ctRoot, asked: &asked}
		_, err := AuthorizeCrossTenant(caller(ctRoot, nil, svc, p, false), "tenant:update", ctA)
		require.NoError(t, err)
		u := admin("tenant:update")
		_, err = AuthorizeCrossTenant(caller(ctRoot, u, &JWTClaims{}, p, false), "tenant:update", ctA)
		require.NoError(t, err)
		assert.Equal(t, []CrossTenantPrincipal{{Service: "core", TenantID: ctRoot}, {UserUUID: u.UserUUID, TenantID: ctRoot}}, asked)
	})
}

// MTN-013: a granted cross-tenant call names its target on the audit trail, so
// the gRPC audit interceptor and the REST backstop log it in that tenant.
func TestAuthorizeCrossTenant_NamesTheTargetOnTheAuditTrail(t *testing.T) {
	ctx, trail := WithAuditTrail(caller(ctRoot, nil, &JWTClaims{Service: "core"}, recordingCrossTenantPolicy{root: ctRoot}, false))
	_, err := AuthorizeCrossTenant(ctx, "tenant:update", ctA)
	require.NoError(t, err)
	assert.Equal(t, ctA, trail.Target())
}

func TestRootITOn(t *testing.T) {
	allow := recordingCrossTenantPolicy{root: ctRoot}
	granted, err := AuthorizeCrossTenant(caller(ctRoot, nil, &JWTClaims{Service: "core"}, allow, false), "tenant:update", ctA)
	require.NoError(t, err)
	assert.True(t, RootITOn(granted, ctA), "granted cross-tenant scope")
	assert.False(t, RootITOn(granted, ctB), "another tenant than the granted one")
	assert.True(t, RootITOn(caller(ctRoot, nil, nil, allow, false), ctRoot), "root on the root tenant")
	assert.False(t, RootITOn(caller(ctA, nil, nil, allow, false), ctA), "a regular tenant on itself")
}

func TestRequireRootTenant(t *testing.T) {
	ok := RequireRootTenant(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	serve := func(ctx context.Context) int {
		rr := httptest.NewRecorder()
		ok.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/", nil).WithContext(ctx))
		return rr.Code
	}
	allow := recordingCrossTenantPolicy{root: ctRoot}
	assert.Equal(t, http.StatusOK, serve(caller(ctRoot, nil, nil, allow, false)))
	assert.Equal(t, http.StatusForbidden, serve(caller(ctA, nil, nil, allow, false)), "a regular tenant holding the permission")
	assert.Equal(t, http.StatusForbidden, serve(caller(ctRoot, nil, nil, nil, false)), "no policy installed")
}
