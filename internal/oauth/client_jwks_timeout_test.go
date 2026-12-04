package oauth

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestFetchClientJWKS_SlowLorisTimesOut (TST-006 case 8): a jwks_uri host that
// dribbles its headers or its body cannot hold the unauthenticated token
// endpoint: the production client (its own timeout, only the dial pointed at
// the local server) gives up at clientJWKSTimeout.
func TestFetchClientJWKS_SlowLorisTimesOut(t *testing.T) {
	cases := map[string]http.HandlerFunc{
		"headers": func(w http.ResponseWriter, r *http.Request) {
			conn, buf, err := w.(http.Hijacker).Hijack()
			if err != nil {
				return
			}
			defer func() { _ = conn.Close() }()
			_, _ = buf.WriteString("HTTP/1.1 200 OK\r\n")
			for r.Context().Err() == nil {
				if _, err := buf.WriteString("X-Slow: a\r\n"); err != nil || buf.Flush() != nil {
					return
				}
				time.Sleep(100 * time.Millisecond)
			}
		},
		"body": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Content-Length", "100000")
			w.WriteHeader(http.StatusOK)
			for r.Context().Err() == nil {
				if _, err := w.Write([]byte(" ")); err != nil {
					return
				}
				w.(http.Flusher).Flush()
				time.Sleep(100 * time.Millisecond)
			}
		},
	}
	for name, handler := range cases {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewTLSServer(handler)
			defer srv.Close()
			u, _ := url.Parse(srv.URL)

			client := newClientJWKSHTTPClient()
			transport := client.Transport.(*http.Transport)
			transport.TLSClientConfig = srv.Client().Transport.(*http.Transport).TLSClientConfig
			transport.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, network, u.Host)
			}
			orig := clientJWKSHTTPClient
			clientJWKSHTTPClient = client
			t.Cleanup(func() { clientJWKSHTTPClient = orig })

			began := time.Now()
			_, err := fetchClientJWKS("https://slow-" + name + ".example.com:" + u.Port() + "/jwks.json")
			elapsed := time.Since(began)
			require.Error(t, err)
			assert.GreaterOrEqual(t, elapsed, clientJWKSTimeout-500*time.Millisecond, "it was the timeout that ended it")
			assert.Less(t, elapsed, clientJWKSTimeout+3*time.Second, "the timeout bounds a dribbling %s", name)
		})
	}
}
