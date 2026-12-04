package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/cache"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newMiniredisClient starts an in-process Redis and returns a client pointing at it.
func newMiniredisClient(t *testing.T) (*miniredis.Miniredis, *redis.Client) {
	t.Helper()
	mr, err := miniredis.Run()
	require.NoError(t, err)
	t.Cleanup(mr.Close)
	cli := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	return mr, cli
}

// ---------------------------------------------------------------------------
// Mock: UserRepository (middleware package scope)
// ---------------------------------------------------------------------------

// mockContextProvider implements UserContextProvider with ctx support.
type mockContextProvider struct {
	findFn    func(sub, cID string) (*authctx.UserContext, error)
	sessionFn func(sessionUUID uuid.UUID, userID int64) error
}

func (m *mockContextProvider) ValidateAndTouch(_ context.Context, sessionUUID uuid.UUID, userID int64) error {
	if m.sessionFn != nil {
		return m.sessionFn(sessionUUID, userID)
	}
	return nil
}

func (m *mockContextProvider) FindBySubAndClientID(_ context.Context, sub, cID string) (*authctx.UserContext, error) {
	if m.findFn != nil {
		return m.findFn(sub, cID)
	}
	return nil, nil
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// newFakeCache returns a Cache backed by an unreachable Redis so every
// cache operation fails immediately, exercising the database-fallback path.
func newFakeCache() *cache.Cache {
	rdb := redis.NewClient(&redis.Options{
		Addr:        "localhost:0",
		DialTimeout: 20 * time.Millisecond,
		ReadTimeout: 20 * time.Millisecond,
	})
	return cache.New(rdb)
}

// withJWTContext injects sub and clientID into the request context as a
// JWTClaims struct, simulating what JWTAuthMiddleware does at runtime.
func withJWTContext(r *http.Request, sub, clientID string) *http.Request {
	return WithJWTClaims(r, &JWTClaims{Sub: sub, ClientID: clientID, SessionID: uuid.NewString()})
}

// ---------------------------------------------------------------------------
// Tests
// ---------------------------------------------------------------------------

func TestUserContextMiddleware(t *testing.T) {
	const sub = "user-sub-123"
	const clientID = "client-abc"
	userUUID := uuid.New()

	cases := []struct {
		name              string
		findBySubClientID func(sub, cID string) (*authctx.UserContext, error)
		wantStatus        int
		checkContext      func(t *testing.T, captured *authctx.AuthUser)
	}{
		{
			name: "user found -> context populated -> 200",
			findBySubClientID: func(_, _ string) (*authctx.UserContext, error) {
				return &authctx.UserContext{User: &authctx.AuthUser{UserID: 1, UserUUID: userUUID}}, nil
			},
			wantStatus: http.StatusOK,
			checkContext: func(t *testing.T, captured *authctx.AuthUser) {
				require.NotNil(t, captured)
				assert.Equal(t, userUUID, captured.UserUUID)
			},
		},
		{
			name:              "nil context -> 401",
			findBySubClientID: func(_, _ string) (*authctx.UserContext, error) { return nil, nil },
			wantStatus:        http.StatusUnauthorized,
		},
		{
			name: "context with nil user -> 401",
			findBySubClientID: func(_, _ string) (*authctx.UserContext, error) {
				return &authctx.UserContext{}, nil
			},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name: "db error -> 500",
			findBySubClientID: func(_, _ string) (*authctx.UserContext, error) {
				return nil, errors.New("db error")
			},
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var captured *authctx.AuthUser
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				captured = AuthFromRequest(r).User
				w.WriteHeader(http.StatusOK)
			})

			repo := &mockContextProvider{findFn: tc.findBySubClientID}
			mw := UserContextMiddleware(repo, newFakeCache())

			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req = withJWTContext(req, sub, clientID)
			rr := httptest.NewRecorder()
			mw(next).ServeHTTP(rr, req)

			assert.Equal(t, tc.wantStatus, rr.Code)
			if tc.checkContext != nil {
				tc.checkContext(t, captured)
			}
		})
	}
}

func TestUserContextMiddleware_CacheHit(t *testing.T) {
	const sub = "user-sub-cache"
	const clientID = "client-cache"
	userUUID := uuid.New()

	// Seed through the cache itself: entries carry the invalidation generation
	// they were written under (DAT-009), so a raw JSON value is a miss.
	_, redisCli := newMiniredisClient(t)
	appCache := cache.New(redisCli)
	appCache.SetUserContext(context.Background(), sub, clientID, &authctx.UserContext{User: &authctx.AuthUser{UserUUID: userUUID}})

	var captured *authctx.AuthUser
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured = AuthFromRequest(r).User
		w.WriteHeader(http.StatusOK)
	})

	mw := UserContextMiddleware(&mockContextProvider{}, appCache)
	req := withJWTContext(httptest.NewRequest(http.MethodGet, "/", nil), sub, clientID)
	rr := httptest.NewRecorder()
	mw(next).ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	require.NotNil(t, captured)
	assert.Equal(t, userUUID, captured.UserUUID)
}

// TestUserContextMiddleware_PopulatesTenant verifies the middleware propagates
// the tenant (and other context fields) resolved by the provider into the
// request AuthContext, so downstream tenant-scoped handlers can read it.
func TestUserContextMiddleware_PopulatesTenant(t *testing.T) {
	const sub = "user-sub-identity"
	const clientID = "my-client-id"
	userUUID := uuid.New()
	tenantUUID := uuid.New()

	resolved := &authctx.UserContext{
		User:   &authctx.AuthUser{UserUUID: userUUID},
		Tenant: &authctx.AuthTenant{TenantID: 42, TenantUUID: tenantUUID},
	}

	var capturedTenant *authctx.AuthTenant
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedTenant = AuthFromRequest(r).Tenant
		w.WriteHeader(http.StatusOK)
	})

	repo := &mockContextProvider{
		findFn: func(_, _ string) (*authctx.UserContext, error) { return resolved, nil },
	}
	mw := UserContextMiddleware(repo, newFakeCache())
	req := withJWTContext(httptest.NewRequest(http.MethodGet, "/", nil), sub, clientID)
	rr := httptest.NewRecorder()
	mw(next).ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	require.NotNil(t, capturedTenant)
	assert.Equal(t, int64(42), capturedTenant.TenantID)
	assert.Equal(t, tenantUUID, capturedTenant.TenantUUID)
}

// MTN-003: a still-valid credential of a suspended or deactivated tenant is
// refused on every authenticated route, from the database and from the cache.
// Before, only the pre-auth gate looked at the tenant, so existing tokens kept
// the whole management API.
func TestUserContextMiddleware_RefusesNonActiveTenant(t *testing.T) {
	const sub, clientID = "sub-mtn003", "console"
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	serve := func(mw func(http.Handler) http.Handler) *httptest.ResponseRecorder {
		rr := httptest.NewRecorder()
		mw(ok).ServeHTTP(rr, withJWTContext(httptest.NewRequest(http.MethodGet, "/", nil), sub, clientID))
		return rr
	}
	for _, status := range []string{"suspended", "inactive", "pending"} {
		uc := &authctx.UserContext{
			User:   &authctx.AuthUser{UserID: 1, Status: "active"},
			Tenant: &authctx.AuthTenant{TenantID: 7, Status: status},
		}
		t.Run(status+" from the database", func(t *testing.T) {
			rr := serve(UserContextMiddleware(&mockContextProvider{findFn: func(_, _ string) (*authctx.UserContext, error) { return uc, nil }}, newFakeCache()))
			assert.Equal(t, http.StatusForbidden, rr.Code)
			assert.Contains(t, rr.Body.String(), "tenant_unavailable")
		})
		t.Run(status+" from the cache", func(t *testing.T) {
			_, redisCli := newMiniredisClient(t)
			appCache := cache.New(redisCli)
			appCache.SetUserContext(context.Background(), sub, clientID, uc)
			assert.Equal(t, http.StatusForbidden, serve(UserContextMiddleware(&mockContextProvider{}, appCache)).Code)
		})
	}

	t.Run("active tenant passes", func(t *testing.T) {
		uc := &authctx.UserContext{User: &authctx.AuthUser{UserID: 1}, Tenant: &authctx.AuthTenant{TenantID: 7, Status: "active"}}
		rr := serve(UserContextMiddleware(&mockContextProvider{findFn: func(_, _ string) (*authctx.UserContext, error) { return uc, nil }}, newFakeCache()))
		assert.Equal(t, http.StatusOK, rr.Code)
	})
}

// MTN-005: the user context writes the request's one tenant scope, from the
// credential's client tenant, and refuses a token whose tenant_id claim names
// another tenant, from the database and from the cache.
func TestUserContextMiddleware_TenantScope(t *testing.T) {
	const sub, clientID = "sub-mtn005", "console"
	tenantUUID := uuid.New()
	uc := &authctx.UserContext{
		User:   &authctx.AuthUser{UserID: 1, Status: "active"},
		Tenant: &authctx.AuthTenant{TenantID: 7, TenantUUID: tenantUUID, Status: "active"},
	}
	var got *tenancy.Scope
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = tenancy.FromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	})
	serve := func(mw func(http.Handler) http.Handler, claim uuid.UUID) *httptest.ResponseRecorder {
		got = nil
		rr := httptest.NewRecorder()
		req := WithJWTClaims(httptest.NewRequest(http.MethodGet, "/", nil), &JWTClaims{Sub: sub, ClientID: clientID, TenantUUID: claim, SessionID: uuid.NewString()})
		mw(next).ServeHTTP(rr, req)
		return rr
	}
	fromDB := UserContextMiddleware(&mockContextProvider{findFn: func(_, _ string) (*authctx.UserContext, error) { return uc, nil }}, newFakeCache())

	t.Run("matching claim writes the scope", func(t *testing.T) {
		rr := serve(fromDB, tenantUUID)
		require.Equal(t, http.StatusOK, rr.Code)
		require.NotNil(t, got)
		assert.Equal(t, tenancy.Scope{TenantID: 7, TenantUUID: tenantUUID, Status: "active", ActorTenant: 7}, *got)
	})
	t.Run("claim naming another tenant is refused", func(t *testing.T) {
		rr := serve(fromDB, uuid.New())
		assert.Equal(t, http.StatusUnauthorized, rr.Code)
		assert.Nil(t, got)
	})
	t.Run("claim naming another tenant is refused from the cache", func(t *testing.T) {
		_, redisCli := newMiniredisClient(t)
		appCache := cache.New(redisCli)
		appCache.SetUserContext(context.Background(), sub, clientID, uc)
		assert.Equal(t, http.StatusUnauthorized, serve(UserContextMiddleware(&mockContextProvider{}, appCache), uuid.New()).Code)
	})
	t.Run("dropping the principal drops the scope", func(t *testing.T) {
		r := WithAuthContext(httptest.NewRequest(http.MethodGet, "/", nil), &authctx.AuthContext{Tenant: uc.Tenant})
		r = WithAuthContext(r, &authctx.AuthContext{})
		assert.Nil(t, tenancy.FromContext(r.Context()))
	})
}
