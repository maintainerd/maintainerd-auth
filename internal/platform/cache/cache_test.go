package cache

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestCache(t *testing.T) (*Cache, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	return New(rdb), mr
}

// ---------------------------------------------------------------------------
// GetUserContext / SetUserContext
// ---------------------------------------------------------------------------

func TestSetAndGetUserContext(t *testing.T) {
	c, _ := newTestCache(t)
	ctx := context.Background()

	uc := &authctx.UserContext{
		User: &authctx.AuthUser{
			UserUUID: uuid.New(),
			Email:    "alice@example.com",
			Fullname: "Alice Example",
		},
		Tenant: &authctx.AuthTenant{
			TenantID:   42,
			TenantUUID: uuid.New(),
		},
	}

	c.SetUserContext(ctx, "sub1", "client1", uc)

	got := c.GetUserContext(ctx, "sub1", "client1")
	require.NotNil(t, got)
	assert.Equal(t, "alice@example.com", got.User.Email)
	assert.Equal(t, "Alice Example", got.User.Fullname)
	assert.Equal(t, int64(42), got.Tenant.TenantID)
}

func TestGetUserContext_Miss(t *testing.T) {
	c, _ := newTestCache(t)
	ctx := context.Background()

	got := c.GetUserContext(ctx, "nonexistent", "client1")
	assert.Nil(t, got)
}

func TestGetUserContext_CorruptData(t *testing.T) {
	c, mr := newTestCache(t)
	ctx := context.Background()

	// Write garbage data directly
	err := mr.Set(userContextKey("sub1", "client1"), "not-json")
	require.NoError(t, err)

	got := c.GetUserContext(ctx, "sub1", "client1")
	assert.Nil(t, got)
}

func TestSetUserContext_TTL(t *testing.T) {
	c, mr := newTestCache(t)
	ctx := context.Background()

	uc := &authctx.UserContext{User: &authctx.AuthUser{UserUUID: uuid.New(), Email: "bob@example.com"}}
	c.SetUserContext(ctx, "sub1", "client1", uc)

	ttl := mr.TTL(userContextKey("sub1", "client1"))
	assert.Equal(t, UserContextTTL, ttl)
}

// ---------------------------------------------------------------------------
// InvalidateUser
// ---------------------------------------------------------------------------

func TestInvalidateUser(t *testing.T) {
	c, _ := newTestCache(t)
	ctx := context.Background()

	uc := &authctx.UserContext{User: &authctx.AuthUser{UserUUID: uuid.New(), Email: "alice@example.com"}}
	c.SetUserContext(ctx, "sub1", "client1", uc)

	// Also set another key for same sub but different client
	c.SetUserContext(ctx, "sub1", "client2", uc)

	c.InvalidateUser(ctx, "sub1", "client1")

	assert.Nil(t, c.GetUserContext(ctx, "sub1", "client1"), "invalidated key should be nil")
	assert.NotNil(t, c.GetUserContext(ctx, "sub1", "client2"), "other client key should remain")
}

// ---------------------------------------------------------------------------
// InvalidateUserAll
// ---------------------------------------------------------------------------

func TestInvalidateUserAll(t *testing.T) {
	c, _ := newTestCache(t)
	ctx := context.Background()

	uc := &authctx.UserContext{User: &authctx.AuthUser{UserUUID: uuid.New(), Email: "alice@example.com"}}
	c.SetUserContext(ctx, "sub1", "client1", uc)
	c.SetUserContext(ctx, "sub1", "client2", uc)
	c.SetUserContext(ctx, "sub2", "client1", uc)

	c.InvalidateUserAll(ctx, "sub1")

	assert.Nil(t, c.GetUserContext(ctx, "sub1", "client1"))
	assert.Nil(t, c.GetUserContext(ctx, "sub1", "client2"))
	assert.NotNil(t, c.GetUserContext(ctx, "sub2", "client1"), "other sub should remain")
}

// ---------------------------------------------------------------------------
// InvalidateAllUsers
// ---------------------------------------------------------------------------

func TestInvalidateAllUsers(t *testing.T) {
	c, _ := newTestCache(t)
	ctx := context.Background()

	uc := &authctx.UserContext{User: &authctx.AuthUser{UserUUID: uuid.New(), Email: "alice@example.com"}}
	c.SetUserContext(ctx, "sub1", "client1", uc)
	c.SetUserContext(ctx, "sub2", "client2", uc)

	c.InvalidateAllUsers(ctx)

	assert.Nil(t, c.GetUserContext(ctx, "sub1", "client1"))
	assert.Nil(t, c.GetUserContext(ctx, "sub2", "client2"))
}

// DAT-009: invalidation is a generation bump scoped to one tenant, not a SCAN
// over every tenant's keys.
func TestInvalidateTenant_ScopesToOneTenant(t *testing.T) {
	c, mr := newTestCache(t)
	ctx := context.Background()

	inTenant := func(id int64) *authctx.UserContext {
		return &authctx.UserContext{User: &authctx.AuthUser{UserUUID: uuid.New()}, Tenant: &authctx.AuthTenant{TenantID: id}}
	}
	c.SetUserContext(ctx, "a", "client1", inTenant(1))
	c.SetUserContext(ctx, "b", "client2", inTenant(1))
	c.SetUserContext(ctx, "c", "client1", inTenant(2))

	c.InvalidateTenant(ctx, 1)

	assert.Nil(t, c.GetUserContext(ctx, "a", "client1"))
	assert.Nil(t, c.GetUserContext(ctx, "b", "client2"))
	assert.NotNil(t, c.GetUserContext(ctx, "c", "client1"), "another tenant's users stay cached")
	assert.Equal(t, userContextGenTTL, mr.TTL(userContextGenTenantKey(1)), "the counter expires on its own")

	// A context written after the bump is served again.
	c.SetUserContext(ctx, "a", "client1", inTenant(1))
	assert.NotNil(t, c.GetUserContext(ctx, "a", "client1"))
}

// When a generation counter expires it reads as "" again; every entry written
// before its last bump has expired by then, so none of them comes back.
func TestGenerationExpiryNeverRevivesAnInvalidatedEntry(t *testing.T) {
	c, mr := newTestCache(t)
	ctx := context.Background()
	uc := &authctx.UserContext{User: &authctx.AuthUser{UserUUID: uuid.New()}}

	c.SetUserContext(ctx, "sub1", "client1", uc)
	c.InvalidateUserAll(ctx, "sub1")
	assert.Nil(t, c.GetUserContext(ctx, "sub1", "client1"))

	mr.FastForward(userContextGenTTL)
	assert.False(t, mr.Exists(userContextGenSubKey("sub1")), "counter expired")
	assert.Nil(t, c.GetUserContext(ctx, "sub1", "client1"), "the pre-bump entry expired first")
}

// ---------------------------------------------------------------------------
// Key helpers
// ---------------------------------------------------------------------------

func TestUserContextKeyFor(t *testing.T) {
	assert.Equal(t, "user:sub1:client1", UserContextKeyFor("sub1", "client1"))
}

func TestFormatKey(t *testing.T) {
	assert.Equal(t, "prefix:a:b", FormatKey("prefix", "a", "b"))
	assert.Equal(t, "prefix", FormatKey("prefix"))
}

// ---------------------------------------------------------------------------
// NopInvalidator
// ---------------------------------------------------------------------------

func TestNopInvalidator(t *testing.T) {
	var nop NopInvalidator
	ctx := context.Background()

	// Just ensure no panics
	nop.InvalidateUser(ctx, "sub", "client")
	nop.InvalidateUserAll(ctx, "sub")
	nop.InvalidateTenant(ctx, 1)
	nop.InvalidateAllUsers(ctx)
}

// ---------------------------------------------------------------------------
// DenyJTI / IsJTIDenied
// ---------------------------------------------------------------------------

func TestDenyJTI_Success(t *testing.T) {
	c, mr := newTestCache(t)
	ctx := context.Background()

	err := c.DenyJTI(ctx, "jti-123", time.Hour)
	require.NoError(t, err)

	// Verify the key exists
	assert.True(t, mr.Exists(jtiDenylistKey("jti-123")))
}

func TestDenyJTI_Error(t *testing.T) {
	c, mr := newTestCache(t)
	ctx := context.Background()
	mr.Close()

	err := c.DenyJTI(ctx, "jti-123", time.Hour)
	require.Error(t, err)
}

func TestIsJTIDenied_Denied(t *testing.T) {
	c, _ := newTestCache(t)
	ctx := context.Background()

	err := c.DenyJTI(ctx, "jti-abc", time.Hour)
	require.NoError(t, err)

	denied, err := c.IsJTIDenied(ctx, "jti-abc")
	require.NoError(t, err)
	assert.True(t, denied)
}

func TestIsJTIDenied_NotDenied(t *testing.T) {
	c, _ := newTestCache(t)
	ctx := context.Background()

	denied, err := c.IsJTIDenied(ctx, "jti-never-set")
	require.NoError(t, err)
	assert.False(t, denied)
}

func TestIsJTIDenied_Error(t *testing.T) {
	c, mr := newTestCache(t)
	ctx := context.Background()
	mr.Close()

	denied, err := c.IsJTIDenied(ctx, "jti-err")
	require.Error(t, err)
	assert.False(t, denied)
}

// ---------------------------------------------------------------------------
// SetSession / GetSession / DeleteSession
// ---------------------------------------------------------------------------

func TestSetSession_Success(t *testing.T) {
	c, mr := newTestCache(t)
	ctx := context.Background()

	err := c.SetSession(ctx, "session-key", map[string]string{"challenge": "abc123"}, time.Hour)
	require.NoError(t, err)
	assert.True(t, mr.Exists("session-key"))
}

func TestSetSession_MarshalError(t *testing.T) {
	c, _ := newTestCache(t)
	ctx := context.Background()

	// Passing an un-marshalable value (channel) causes json.Marshal to fail.
	err := c.SetSession(ctx, "bad-key", make(chan int), time.Hour)
	require.Error(t, err)
}

func TestGetSession_Success(t *testing.T) {
	c, _ := newTestCache(t)
	ctx := context.Background()

	type testData struct {
		Challenge string `json:"challenge"`
	}
	err := c.SetSession(ctx, "get-key", testData{Challenge: "xyz"}, time.Hour)
	require.NoError(t, err)

	var result testData
	err = c.GetSession(ctx, "get-key", &result)
	require.NoError(t, err)
	assert.Equal(t, "xyz", result.Challenge)
}

func TestGetSession_Miss(t *testing.T) {
	c, _ := newTestCache(t)
	ctx := context.Background()

	var result map[string]string
	err := c.GetSession(ctx, "nonexistent-key", &result)
	assert.ErrorIs(t, err, redis.Nil)
}

func TestDeleteSession_Success(t *testing.T) {
	c, mr := newTestCache(t)
	ctx := context.Background()

	err := c.SetSession(ctx, "del-key", "data", time.Hour)
	require.NoError(t, err)
	assert.True(t, mr.Exists("del-key"))

	err = c.DeleteSession(ctx, "del-key")
	require.NoError(t, err)
	assert.False(t, mr.Exists("del-key"))
}

// ---------------------------------------------------------------------------
// NopJTIDenylister
// ---------------------------------------------------------------------------

func TestNopJTIDenylister(t *testing.T) {
	var nop NopJTIDenylister
	ctx := context.Background()

	err := nop.DenyJTI(ctx, "any-jti", time.Hour)
	require.NoError(t, err)

	denied, err := nop.IsJTIDenied(ctx, "any-jti")
	require.NoError(t, err)
	assert.False(t, denied)
}

// ---------------------------------------------------------------------------
// invalidation — Redis unreachable
// ---------------------------------------------------------------------------

func TestInvalidateAllUsers_RedisClosed(t *testing.T) {
	c, mr := newTestCache(t)
	ctx := context.Background()

	// Set some data, then close Redis so SCAN fails.
	uc := &authctx.UserContext{User: &authctx.AuthUser{UserUUID: uuid.New(), Email: "alice@example.com"}}
	c.SetUserContext(ctx, "sub1", "client1", uc)

	mr.Close()
	// Should not panic when Redis is unreachable.
	c.InvalidateAllUsers(ctx)
}

// IDP-027: single-use markers and one-time codes need atomic primitives.
func TestSetSessionNXAndGetDelSession(t *testing.T) {
	c, _ := newTestCache(t)
	ctx := context.Background()

	stored, err := c.SetSessionNX(ctx, "k", "v1", time.Minute)
	require.NoError(t, err)
	assert.True(t, stored)
	stored, err = c.SetSessionNX(ctx, "k", "v2", time.Minute)
	require.NoError(t, err)
	assert.False(t, stored, "a second SET NX must not overwrite")

	var got string
	require.NoError(t, c.GetDelSession(ctx, "k", &got))
	assert.Equal(t, "v1", got)
	assert.ErrorIs(t, c.GetDelSession(ctx, "k", &got), redis.Nil, "the key is gone after one read")
}

// D3: policy sets live under one version; every invalidation retires them.
func TestPolicySets(t *testing.T) {
	c, mr := newTestCache(t)
	ctx := context.Background()

	gen, ok := c.PolicySetGeneration(ctx)
	require.True(t, ok)
	c.SetPolicySet(ctx, gen, "7:user:u", []byte(`{"version":"v1"}`), time.Minute)
	raw, hit := c.GetPolicySet(ctx, gen, "7:user:u")
	require.True(t, hit)
	assert.JSONEq(t, `{"version":"v1"}`, string(raw))
	_, hit = c.GetPolicySet(ctx, gen, "7:user:other")
	assert.False(t, hit)

	for name, bump := range map[string]func(){
		"InvalidatePolicySets": func() { c.InvalidatePolicySets(ctx) },
		"InvalidateUserAll":    func() { c.InvalidateUserAll(ctx, "sub") },
		"InvalidateTenant":     func() { c.InvalidateTenant(ctx, 7) },
		"InvalidateAllUsers":   func() { c.InvalidateAllUsers(ctx) },
	} {
		before, _ := c.PolicySetGeneration(ctx)
		bump()
		after, ok := c.PolicySetGeneration(ctx)
		require.True(t, ok)
		assert.NotEqual(t, before, after, name)
	}
	assert.Zero(t, mr.TTL(policySetGenKey), "the version never expires")

	mr.FastForward(2 * time.Minute)
	_, hit = c.GetPolicySet(ctx, gen, "7:user:u")
	assert.False(t, hit, "the TTL expires an entry")

	mr.Close()
	_, ok = c.PolicySetGeneration(ctx)
	assert.False(t, ok, "Redis down reports not-ok so callers read the database")
}
