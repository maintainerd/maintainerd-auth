package oauth

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/cache"
)

// ClientAssertionReplay makes a client assertion single-use (RFC 7523 §3 point
// 7, OAU-029). Build one per process and hand the same value to every service
// that authenticates clients, so a jti spent at one endpoint is spent at all.
type ClientAssertionReplay struct {
	// store is the SHARED store that makes an assertion single-use across
	// replicas; nil falls back to the per-process guard.
	store cache.JTIDenylister
	local *clientAssertionReplayGuard
	// keys are the clients' jwks_uri documents, shared by the same services.
	keys *clientKeySets
}

// NewClientAssertionReplay returns the replay check over store. A nil store
// keeps the per-process guard only (tests, single replica without Redis).
func NewClientAssertionReplay(store cache.JTIDenylister) *ClientAssertionReplay {
	return &ClientAssertionReplay{store: store, local: &clientAssertionReplayGuard{seen: map[string]time.Time{}}, keys: newClientKeySets()}
}

// remember records a client assertion's jti and reports whether it was unused.
//
// The key carries the client, so two clients' jti values never collide, and the
// entry lives until the assertion itself stops being accepted (exp + skew), so
// no tail of its validity is left open to a replay. Fails CLOSED on a store
// error, as logout tokens do, and when no replay check was wired at all.
func (r *ClientAssertionReplay) remember(ctx context.Context, clientID int64, jti string, exp, now time.Time) bool {
	if r == nil || jti == "" {
		return false
	}
	key := fmt.Sprintf("client_assertion:%d:%s", clientID, jti)
	until := exp.Add(assertionClockSkew)
	if r.store == nil {
		return r.local.remember(key, now, until)
	}
	seen, err := r.store.IsJTIDenied(ctx, key)
	if err != nil || seen {
		return false
	}
	return r.store.DenyJTI(ctx, key, until.Sub(now)) == nil
}

// clientAssertionReplayGuard is the per-process fallback used when no shared
// store is wired.
type clientAssertionReplayGuard struct {
	mu   sync.Mutex
	seen map[string]time.Time
}

// remember records key until the given time and reports whether it was unused.
func (g *clientAssertionReplayGuard) remember(key string, now, until time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()

	// Sweep here rather than on a timer: the map only grows on authentication, so
	// the write path is exactly where the expired entries are worth dropping.
	for seenKey, expiresAt := range g.seen {
		if !expiresAt.After(now) {
			delete(g.seen, seenKey)
		}
	}

	if expiresAt, ok := g.seen[key]; ok && expiresAt.After(now) {
		return false
	}

	g.seen[key] = until
	return true
}
