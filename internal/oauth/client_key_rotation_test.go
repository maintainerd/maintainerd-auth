package oauth

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// rotatingJWKS serves *doc as a client's jwks_uri and counts the reads.
func rotatingJWKS(t *testing.T, doc *atomic.Pointer[[]byte]) (state *ClientAssertionReplay, uri string, reads *atomic.Int64) {
	t.Helper()
	reads = &atomic.Int64{}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reads.Add(1)
		_, _ = w.Write(*doc.Load())
	}))
	t.Cleanup(srv.Close)
	u, err := url.Parse(srv.URL)
	require.NoError(t, err)
	state = NewClientAssertionReplay(nil)
	state.keys.http = srv.Client()
	state.keys.http.Transport.(*http.Transport).DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, u.Host)
	}
	return state, "https://keys.example.com:" + u.Port() + "/jwks.json", reads
}

// OAU-045: a client that rotates its key signs with the new one at once. The
// key set used to stay cached for five minutes whatever it lacked, so every
// assertion in that time was refused.
func TestFindClientJWK_ReadsTheKeySetAgainAfterARotation(t *testing.T) {
	before, after := []byte(buildRSAPublicKeyJWK(t, genRSAKey(t), "old")), []byte(buildRSAPublicKeyJWK(t, genRSAKey(t), "new"))
	var doc atomic.Pointer[[]byte]
	doc.Store(&before)
	state, uri, reads := rotatingJWKS(t, &doc)
	now := time.Now()
	state.keys.now = func() time.Time { return now }
	client := &Client{JWKSUri: &uri}
	find := func(kid string) error {
		_, err := findClientJWK(context.Background(), state, client, kid, "RS256")
		return err
	}

	require.NoError(t, find("old"))
	require.NoError(t, find("old"))
	assert.Equal(t, int64(1), reads.Load(), "a known key is served from the cache")

	doc.Store(&after)
	require.Error(t, find("new"), "the set was read a moment ago")
	assert.Equal(t, int64(1), reads.Load())
	now = now.Add(clientJWKSMinRefetch)
	require.NoError(t, find("new"), "the new key is accepted without waiting for the cache to expire")
	assert.Equal(t, int64(2), reads.Load())

	// Anyone can send an unknown kid: it costs the client's host one read per interval.
	for range 20 {
		require.Error(t, find("made-up"))
	}
	now = now.Add(clientJWKSMinRefetch)
	for range 20 {
		require.Error(t, find("made-up"))
	}
	assert.Equal(t, int64(3), reads.Load())
}

func TestClientKeySets_CacheIsBounded(t *testing.T) {
	s := newClientKeySets()
	now := time.Now()
	s.now = func() time.Time { return now }
	name := func(i int) string { return fmt.Sprintf("https://c%d.example.com/jwks", i) }
	for i := range clientJWKSMaxEntries {
		now = now.Add(time.Millisecond)
		s.store(name(i), []byte("{}"))
	}
	s.store("https://one-more.example.com/jwks", []byte("{}"))
	assert.Len(t, s.entries, clientJWKSMaxEntries)
	assert.NotContains(t, s.entries, name(0), "the entry nearest its expiry goes first")

	now = now.Add(clientJWKSCacheTTL)
	s.store("https://later.example.com/jwks", []byte("{}"))
	assert.Len(t, s.entries, 1, "expired entries are dropped")
}

func TestFindClientJWK_UnwiredFailsClosed(t *testing.T) {
	uri := "https://keys.example.com/jwks.json"
	_, err := findClientJWK(context.Background(), nil, &Client{JWKSUri: &uri}, "k", "RS256")
	assert.Error(t, err)
}
