package security

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"sync"
	"time"
)

// Bounds of the verified-secret cache (OAU-039). The TTL bounds how long a
// process holds proof of a secret; the size bounds its memory.
const (
	verifiedSecretTTL        = 5 * time.Minute
	verifiedSecretMaxEntries = 10_000
)

// verifiedSecretCache remembers which client secret last verified against a
// stored hash, so a client re-presenting it skips the ~300 ms bcrypt (OAU-039).
// The database keeps the salted bcrypt hash; this holds only
// HMAC-SHA-256(per-process random key, hash, secret), written after a
// successful slow check, so a wrong secret is never cached.
// Keyed by the stored hash (unique per client and secret): rotation writes a
// new hash, and the caller checks grace, revocation and client status on the
// row it just read, so a stale secret never verifies on any replica.
//
// shortcut: per replica, so a client's first request on each replica pays
// bcrypt once per TTL; share it only if that shows up in load tests.
type verifiedSecretCache struct {
	key     []byte
	now     func() time.Time
	mu      sync.Mutex
	entries map[string]verifiedSecret
}

type verifiedSecret struct {
	mac     []byte
	expires time.Time
}

var verifiedSecrets = newVerifiedSecretCache()

func newVerifiedSecretCache() *verifiedSecretCache {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		panic("security: no randomness for the client-secret cache key: " + err.Error())
	}
	return &verifiedSecretCache{key: key, now: time.Now, entries: map[string]verifiedSecret{}}
}

func (c *verifiedSecretCache) mac(hash, secret string) []byte {
	m := hmac.New(sha256.New, c.key)
	_, _ = m.Write([]byte(hash))
	_, _ = m.Write([]byte{0})
	_, _ = m.Write([]byte(secret))
	return m.Sum(nil)
}

// verified reports whether secret is the one that last verified against hash
// within the TTL. The MAC comparison is constant-time.
func (c *verifiedSecretCache) verified(hash, secret string) bool {
	c.mu.Lock()
	e, ok := c.entries[hash]
	c.mu.Unlock()
	if !ok || !c.now().Before(e.expires) {
		return false
	}
	return hmac.Equal(e.mac, c.mac(hash, secret))
}

// remember records a secret that has just verified against hash.
func (c *verifiedSecretCache) remember(hash, secret string) {
	e := verifiedSecret{mac: c.mac(hash, secret), expires: c.now().Add(verifiedSecretTTL)}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.entries) >= verifiedSecretMaxEntries {
		c.entries = map[string]verifiedSecret{} // full: start over, the next request per client re-verifies
	}
	c.entries[hash] = e
}
