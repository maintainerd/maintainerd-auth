package oauth

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/cache"
)

// clientAssertionReplayStore is the SHARED store that makes a client assertion
// single-use across replicas (OAU-029). Set from the composition root; nil
// falls back to the in-process guard.
var clientAssertionReplayStore cache.JTIDenylister

// SetClientAssertionReplayStore wires the shared replay store. Mirrors
// SetLogoutTokenReplayStore: Redis is already the shared JTI denylist.
func SetClientAssertionReplayStore(store cache.JTIDenylister) { clientAssertionReplayStore = store }

// rememberClientAssertion records a client assertion's jti and reports whether
// it was unused. RFC 7523 §3 point 7: a jti may authenticate exactly once.
//
// The key carries the client, so two clients' jti values never collide, and the
// entry lives until the assertion itself stops being accepted (exp + skew), so
// no tail of its validity is left open to a replay. Fails CLOSED on a store
// error, as logout tokens do.
func rememberClientAssertion(ctx context.Context, clientID int64, jti string, exp, now time.Time) bool {
	if jti == "" {
		return false
	}
	key := fmt.Sprintf("client_assertion:%d:%s", clientID, jti)
	until := exp.Add(assertionClockSkew)
	if clientAssertionReplayStore == nil {
		return assertionReplayGuard.remember(key, now, until)
	}
	seen, err := clientAssertionReplayStore.IsJTIDenied(ctx, key)
	if err != nil || seen {
		return false
	}
	return clientAssertionReplayStore.DenyJTI(ctx, key, until.Sub(now)) == nil
}

// clientAssertionReplayGuard is the per-process fallback used when no shared
// store is wired (tests, single-replica setups without Redis).
type clientAssertionReplayGuard struct {
	mu   sync.Mutex
	seen map[string]time.Time
}

var assertionReplayGuard = &clientAssertionReplayGuard{seen: map[string]time.Time{}}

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
