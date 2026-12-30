package cache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

const (
	// userContextPrefix is the key prefix for cached user context entries.
	userContextPrefix = "user:"

	// jtiDenylistPrefix is the key prefix for revoked access token JTIs.
	jtiDenylistPrefix = "jti:deny:"

	// UserContextTTL is how long a user context entry stays in cache.
	UserContextTTL = 10 * time.Minute

	// userContextGenPrefix prefixes the generation counters an entry is
	// checked against: one global, one per sub, one per tenant (DAT-009).
	userContextGenPrefix = "ucgen:"

	// userContextGenTTL outlives every entry written under an older
	// generation, so a counter that expires (reads as "") can never make
	// such an entry valid again.
	userContextGenTTL = 2 * UserContextTTL
)

// Cache provides typed helpers around a Redis client for user-context
// caching and invalidation.
type Cache struct {
	rdb   *redis.Client
	local localPolicySets // this process's decoded policy sets (IAM-034)
}

// New creates a Cache backed by the given Redis client.
func New(rdb *redis.Client) *Cache {
	return &Cache{rdb: rdb}
}

// ---------------------------------------------------------------------------
// User context — read / write
// ---------------------------------------------------------------------------

// userContextKey builds the Redis key for a user context entry.
func userContextKey(sub, clientID string) string {
	return userContextPrefix + sub + ":" + clientID
}

// cachedUserContext is the stored form of a user context: the context plus
// the generations it was written under. Invalidation bumps a generation (an
// O(1) INCR) instead of SCANning and deleting keys, and only entries of that
// sub or tenant stop matching (DAT-009).
type cachedUserContext struct {
	Gen string               `json:"gen"`
	UC  *authctx.UserContext `json:"uc"`
}

func userContextGenAllKey() string           { return userContextGenPrefix + "all" }
func userContextGenSubKey(sub string) string { return userContextGenPrefix + "sub:" + sub }
func userContextGenTenantKey(id int64) string {
	return userContextGenPrefix + "tenant:" + strconv.FormatInt(id, 10)
}

// userContextGen reads the generations that apply to (sub, tenant). ok is
// false when Redis could not be read, which callers treat as a miss.
func (c *Cache) userContextGen(ctx context.Context, sub string, tenant *authctx.AuthTenant) (string, bool) {
	keys := []string{userContextGenAllKey(), userContextGenSubKey(sub)}
	if tenant != nil {
		keys = append(keys, userContextGenTenantKey(tenant.TenantID))
	}
	vals, err := c.rdb.MGet(ctx, keys...).Result()
	if err != nil {
		return "", false
	}
	parts := make([]string, len(vals))
	for i, v := range vals {
		parts[i], _ = v.(string)
	}
	return strings.Join(parts, "."), true
}

// GetUserContext retrieves a cached user context. Returns nil when the key
// does not exist, cannot be deserialized, or was written under an older
// generation (cache miss).
func (c *Cache) GetUserContext(ctx context.Context, sub, clientID string) *authctx.UserContext {
	ctx, span := otel.Tracer("cache").Start(ctx, "cache.get_user_context")
	defer span.End()
	span.SetAttributes(
		attribute.String("client_id", clientID),
	)

	raw, err := c.rdb.Get(ctx, userContextKey(sub, clientID)).Result()
	if err != nil {
		span.SetStatus(codes.Error, "cache miss")
		return nil
	}
	var entry cachedUserContext
	if err := json.Unmarshal([]byte(raw), &entry); err != nil || entry.UC == nil {
		span.SetStatus(codes.Error, "deserialize failed")
		return nil
	}
	if gen, ok := c.userContextGen(ctx, sub, entry.UC.Tenant); !ok || gen != entry.Gen {
		span.SetStatus(codes.Error, "stale generation")
		return nil
	}
	span.SetStatus(codes.Ok, "")
	return entry.UC
}

// SetUserContext caches a user context entry with the default TTL.
//
// shortcut: the generation is read here, after the caller loaded uc, so an
// invalidation landing between that load and this write is missed until the
// TTL; reading the generation before the load needs a middleware API change.
func (c *Cache) SetUserContext(ctx context.Context, sub, clientID string, uc *authctx.UserContext) {
	ctx, span := otel.Tracer("cache").Start(ctx, "cache.set_user_context")
	defer span.End()
	span.SetAttributes(
		attribute.String("client_id", clientID),
	)

	if uc == nil {
		return
	}
	gen, ok := c.userContextGen(ctx, sub, uc.Tenant)
	if !ok {
		span.SetStatus(codes.Error, "read generation failed")
		return
	}
	data, err := json.Marshal(cachedUserContext{Gen: gen, UC: uc})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "serialize failed")
		return
	}
	_ = c.rdb.Set(ctx, userContextKey(sub, clientID), data, UserContextTTL).Err()
	span.SetStatus(codes.Ok, "")
}

// ---------------------------------------------------------------------------
// JTI denylist — access token revocation
// ---------------------------------------------------------------------------

// jtiDenylistKey builds the Redis key for a denied JTI.
func jtiDenylistKey(jti string) string {
	return jtiDenylistPrefix + jti
}

// DenyJTI adds a JTI to the denylist with the given TTL.
// Call this when an access token is explicitly revoked.
func (c *Cache) DenyJTI(ctx context.Context, jti string, ttl time.Duration) error {
	ctx, span := otel.Tracer("cache").Start(ctx, "cache.deny_jti")
	defer span.End()

	if err := c.rdb.Set(ctx, jtiDenylistKey(jti), "1", ttl).Err(); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "jti deny failed")
		return err
	}
	span.SetStatus(codes.Ok, "")
	return nil
}

// IsJTIDenied reports whether a JTI has been revoked. Returns false on Redis
// errors so that a cache outage does not break token validation.
func (c *Cache) IsJTIDenied(ctx context.Context, jti string) (bool, error) {
	ctx, span := otel.Tracer("cache").Start(ctx, "cache.is_jti_denied")
	defer span.End()

	result, err := c.rdb.Exists(ctx, jtiDenylistKey(jti)).Result()
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "jti check failed")
		return false, err
	}
	denied := result > 0
	span.SetStatus(codes.Ok, "")
	return denied, nil
}

// ClaimJTI records a single-use identifier and reports whether this call was the
// first to do so. Checking and recording are one step (SET NX): done as two,
// requests sent at the same moment all read "unused" and are all accepted.
func (c *Cache) ClaimJTI(ctx context.Context, jti string, ttl time.Duration) (bool, error) {
	ctx, span := otel.Tracer("cache").Start(ctx, "cache.claim_jti")
	defer span.End()

	first, err := c.rdb.SetNX(ctx, jtiDenylistKey(jti), "1", ttl).Result()
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "jti claim failed")
		return false, err
	}
	span.SetStatus(codes.Ok, "")
	return first, nil
}

// refreshReplayPrefix keys the token set minted when a refresh JTI was consumed,
// held only for the rotation-overlap window so an in-window concurrent retry can be
// answered idempotently (RFC 9700 §4.14.2) instead of being mistaken for a replay.
const refreshReplayPrefix = "rtreplay:"

func refreshReplayKey(jti string) string { return refreshReplayPrefix + jti }

// StoreRefreshReplay caches the opaque token-set payload for a consumed refresh JTI
// for the given (short) TTL. Best-effort: an error only means the idempotent replay
// is unavailable, never a security downgrade — the reuse guard falls back to
// revoke-on-reuse when no payload is found.
func (c *Cache) StoreRefreshReplay(ctx context.Context, jti string, payload []byte, ttl time.Duration) error {
	if c == nil || c.rdb == nil || jti == "" || ttl <= 0 {
		return nil
	}
	return c.rdb.Set(ctx, refreshReplayKey(jti), payload, ttl).Err()
}

// GetRefreshReplay returns the cached token-set payload for a consumed refresh JTI
// while it is still inside the overlap window; found is false on miss.
func (c *Cache) GetRefreshReplay(ctx context.Context, jti string) (payload []byte, found bool, err error) {
	if c == nil || c.rdb == nil || jti == "" {
		return nil, false, nil
	}
	val, err := c.rdb.Get(ctx, refreshReplayKey(jti)).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return val, true, nil
}

// ---------------------------------------------------------------------------
// Invalidation
// ---------------------------------------------------------------------------

// InvalidateUser removes the cached context for a specific user + client pair.
func (c *Cache) InvalidateUser(ctx context.Context, sub, clientID string) {
	ctx, span := otel.Tracer("cache").Start(ctx, "cache.invalidate_user")
	defer span.End()
	span.SetAttributes(
		attribute.String("client_id", clientID),
	)

	_ = c.rdb.Del(ctx, userContextKey(sub, clientID)).Err()
	span.SetStatus(codes.Ok, "")
}

// InvalidateUserAll invalidates every cached context of the given sub (across
// all client IDs) by bumping the sub's generation.
func (c *Cache) InvalidateUserAll(ctx context.Context, sub string) {
	ctx, span := otel.Tracer("cache").Start(ctx, "cache.invalidate_user_all")
	defer span.End()

	c.bumpGeneration(ctx, userContextGenSubKey(sub))
	span.SetStatus(codes.Ok, "")
}

// InvalidateTenant invalidates every cached context of one tenant's users, for
// a change that can affect any of them (a client, provider or tenant edit).
func (c *Cache) InvalidateTenant(ctx context.Context, tenantID int64) {
	ctx, span := otel.Tracer("cache").Start(ctx, "cache.invalidate_tenant")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", tenantID))

	c.bumpGeneration(ctx, userContextGenTenantKey(tenantID))
	span.SetStatus(codes.Ok, "")
}

// InvalidateAllUsers invalidates every user-context cache entry.
func (c *Cache) InvalidateAllUsers(ctx context.Context) {
	ctx, span := otel.Tracer("cache").Start(ctx, "cache.invalidate_all_users")
	defer span.End()

	c.bumpGeneration(ctx, userContextGenAllKey())
	span.SetStatus(codes.Ok, "")
}

// bumpGeneration increments a generation counter and refreshes its TTL. A
// user's cached context changing (role assignment, membership, status) can
// change their resolved policy set too, so it also retires every cached set.
func (c *Cache) bumpGeneration(ctx context.Context, key string) {
	pipe := c.rdb.TxPipeline()
	pipe.Incr(ctx, key)
	pipe.Expire(ctx, key, userContextGenTTL)
	pipe.Incr(ctx, policySetGenKey)
	_, _ = pipe.Exec(ctx)
	c.local.purge()
}

// ---------------------------------------------------------------------------
// Policy sets — the PDP's resolved policies per principal (D3)
// ---------------------------------------------------------------------------

// policySetGenKey is the one version every cached policy set is keyed under.
// It never expires: an expired counter would read as an old value again.
//
// shortcut: one deployment-wide version, so an IAM change in any tenant
// refreshes every tenant's cached sets; move to per-tenant counters if IAM
// churn shows up as PDP database load.
const policySetGenKey = "pdp:gen"

func policySetKey(gen, key string) string { return "pdp:set:" + gen + ":" + key }

// PolicySetGeneration returns the current policy-set version. ok is false when
// Redis could not be read; callers then skip the cache.
func (c *Cache) PolicySetGeneration(ctx context.Context) (string, bool) {
	gen, err := c.rdb.Get(ctx, policySetGenKey).Result()
	if errors.Is(err, redis.Nil) {
		return "0", true
	}
	return gen, err == nil
}

// GetPolicySet returns the policy set cached under gen, if any.
func (c *Cache) GetPolicySet(ctx context.Context, gen, key string) ([]byte, bool) {
	raw, err := c.rdb.Get(ctx, policySetKey(gen, key)).Bytes()
	return raw, err == nil
}

// SetPolicySet caches a policy set under gen. Errors are dropped: the cache is
// an optimisation and a failed write only costs the next reader a DB read.
func (c *Cache) SetPolicySet(ctx context.Context, gen, key string, raw []byte, ttl time.Duration) {
	_ = c.rdb.Set(ctx, policySetKey(gen, key), raw, ttl).Err()
}

// InvalidatePolicySets retires every cached policy set (a policy document,
// role-policy or service-policy change).
func (c *Cache) InvalidatePolicySets(ctx context.Context) {
	_ = c.rdb.Incr(ctx, policySetGenKey).Err()
	c.local.purge()
}

// ---------------------------------------------------------------------------
// Invalidator interface — consumed by services
// ---------------------------------------------------------------------------

// Invalidator is the subset of Cache that services use to invalidate cached
// data after mutations. Keeping this as an interface allows services to be
// tested without a real Redis connection.
type Invalidator interface {
	// InvalidateUser removes the cache entry for a specific sub + clientID.
	InvalidateUser(ctx context.Context, sub, clientID string)
	// InvalidateUserAll removes all cache entries for the given sub.
	InvalidateUserAll(ctx context.Context, sub string)
	// InvalidateTenant invalidates the cached contexts of one tenant's users.
	InvalidateTenant(ctx context.Context, tenantID int64)
	// InvalidateAllUsers removes every user-context cache entry.
	InvalidateAllUsers(ctx context.Context)
}

// Compile-time check that *Cache satisfies Invalidator.
var _ Invalidator = (*Cache)(nil)

// NopInvalidator is a no-op Invalidator for use in tests or when caching is
// disabled.
type NopInvalidator struct{}

func (NopInvalidator) InvalidateUser(context.Context, string, string) {}
func (NopInvalidator) InvalidateUserAll(context.Context, string)      {}
func (NopInvalidator) InvalidateTenant(context.Context, int64)        {}
func (NopInvalidator) InvalidateAllUsers(context.Context)             {}

// Compile-time check.
var _ Invalidator = NopInvalidator{}

// JTIDenylister is the interface consumed by JWT validation and token
// revocation to manage the access-token denylist.
type JTIDenylister interface {
	// DenyJTI adds the JTI to the denylist for the given TTL.
	DenyJTI(ctx context.Context, jti string, ttl time.Duration) error
	// IsJTIDenied reports whether the JTI has been revoked.
	IsJTIDenied(ctx context.Context, jti string) (bool, error)
	// ClaimJTI records the JTI and reports whether it was unused, in one step.
	ClaimJTI(ctx context.Context, jti string, ttl time.Duration) (bool, error)
}

// Compile-time check that *Cache satisfies JTIDenylister.
var _ JTIDenylister = (*Cache)(nil)

// NopJTIDenylister is a no-op JTIDenylister for use in tests.
type NopJTIDenylister struct{}

func (NopJTIDenylister) DenyJTI(context.Context, string, time.Duration) error { return nil }
func (NopJTIDenylister) IsJTIDenied(context.Context, string) (bool, error)    { return false, nil }
func (NopJTIDenylister) ClaimJTI(context.Context, string, time.Duration) (bool, error) {
	return true, nil
}

// RefreshReplayStore caches the token set minted for a consumed refresh JTI so an
// in-window concurrent retry (RFC 9700 §4.14.2) can be answered idempotently rather
// than being mistaken for a replay attack. *Cache implements it; backends that don't
// (e.g. NopJTIDenylister) simply skip idempotent replay and fall back to strict
// revoke-on-reuse.
type RefreshReplayStore interface {
	StoreRefreshReplay(ctx context.Context, jti string, payload []byte, ttl time.Duration) error
	GetRefreshReplay(ctx context.Context, jti string) (payload []byte, found bool, err error)
}

// Compile-time check that *Cache satisfies RefreshReplayStore.
var _ RefreshReplayStore = (*Cache)(nil)

// Compile-time check.
var _ JTIDenylister = NopJTIDenylister{}

// ---------------------------------------------------------------------------
// Generic JSON session storage (used by WebAuthn ceremony sessions)
// ---------------------------------------------------------------------------

// SetSession serializes value to JSON and stores it under key with TTL.
func (c *Cache) SetSession(ctx context.Context, key string, value any, ttl time.Duration) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return c.rdb.Set(ctx, key, data, ttl).Err()
}

// GetSession retrieves the key from Redis and deserializes it into dest.
// Returns redis.Nil when the key does not exist.
func (c *Cache) GetSession(ctx context.Context, key string, dest any) error {
	raw, err := c.rdb.Get(ctx, key).Result()
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(raw), dest)
}

// DeleteSession removes a session key from Redis.
func (c *Cache) DeleteSession(ctx context.Context, key string) error {
	return c.rdb.Del(ctx, key).Err()
}

// SetSessionNX stores value under key only when key is absent (Redis SET NX)
// and reports whether it stored it. Single-use markers use it so two
// concurrent requests cannot both see "absent" (IDP-027).
func (c *Cache) SetSessionNX(ctx context.Context, key string, value any, ttl time.Duration) (bool, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return false, err
	}
	return c.rdb.SetNX(ctx, key, data, ttl).Result()
}

// GetDelSession reads key into dest and deletes it in one step (Redis GETDEL),
// so a one-time code is redeemed at most once. Returns redis.Nil when absent.
func (c *Cache) GetDelSession(ctx context.Context, key string, dest any) error {
	raw, err := c.rdb.GetDel(ctx, key).Result()
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(raw), dest)
}

// WebAuthnSessionStore is the interface used by WebAuthnService to persist
// ceremony session data (challenge, user ID) between Begin and Finish calls.
type WebAuthnSessionStore interface {
	SetSession(ctx context.Context, key string, value any, ttl time.Duration) error
	GetSession(ctx context.Context, key string, dest any) error
	DeleteSession(ctx context.Context, key string) error
}

// Compile-time check that *Cache satisfies WebAuthnSessionStore.
var _ WebAuthnSessionStore = (*Cache)(nil)

// ---------------------------------------------------------------------------
// Key helpers (exported for middleware)
// ---------------------------------------------------------------------------

// UserContextKeyFor returns the Redis key for a given sub and clientID.
// Exported so the middleware can set/get using the same key scheme.
func UserContextKeyFor(sub, clientID string) string {
	return userContextKey(sub, clientID)
}

// FormatKey builds a namespaced cache key. General-purpose helper for future
// cache entries beyond user context.
func FormatKey(prefix string, parts ...string) string {
	key := prefix
	for _, p := range parts {
		key += fmt.Sprintf(":%s", p)
	}
	return key
}
