package idp

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestIDPHTTPClient_SlowLorisTimesOut (TST-006 case 8): every IdP call has a
// hard bound, and an upstream that dribbles its headers or body is cut off at
// it. The production client is used with its timeout shortened (30 s would
// make the test slow) and only the dial pointed at the local server.
func TestIDPHTTPClient_SlowLorisTimesOut(t *testing.T) {
	assert.Equal(t, 30*time.Second, idpHTTPClient().Timeout, "the bound on every IdP call")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/headers" {
			conn, buf, err := w.(http.Hijacker).Hijack()
			if err != nil {
				return
			}
			defer func() { _ = conn.Close() }()
			_, _ = buf.WriteString("HTTP/1.1 200 OK\r\n")
			for {
				if _, err := buf.WriteString("X-Slow: a\r\n"); err != nil || buf.Flush() != nil {
					return
				}
				time.Sleep(50 * time.Millisecond)
			}
		}
		w.Header().Set("Content-Length", "100000")
		w.WriteHeader(http.StatusOK)
		for r.Context().Err() == nil {
			if _, err := w.Write([]byte(" ")); err != nil {
				return
			}
			w.(http.Flusher).Flush()
			time.Sleep(50 * time.Millisecond)
		}
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	withDNS(t, []string{"93.184.216.34"})

	client := idpHTTPClient()
	client.Timeout = 300 * time.Millisecond
	client.Transport.(*idpValidatedTransport).wrapped.(*http.Transport).DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, u.Host)
	}

	began := time.Now()
	_, err := client.Get("http://idp.example.test/headers")
	require.True(t, isClientDeadline(err), "dribbled headers: %v", err)
	assert.Less(t, time.Since(began), 2*time.Second)

	began = time.Now()
	resp, err := client.Get("http://idp.example.test/body")
	require.NoError(t, err)
	_, err = io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	require.True(t, isClientDeadline(err), "dribbled body: %v", err)
	assert.Less(t, time.Since(began), 2*time.Second)
}

// isClientDeadline reports whether err is the client's own deadline, not another failure.
func isClientDeadline(err error) bool {
	var te interface{ Timeout() bool }
	return errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &te) && te.Timeout())
}
