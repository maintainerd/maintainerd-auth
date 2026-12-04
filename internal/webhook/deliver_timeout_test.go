package webhook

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

// TestDoDeliveryRequest_SlowLorisTimesOut (TST-006 case 8): a receiver that
// dribbles its response headers or body is cut off at the delivery deadline
// (the endpoint's timeout_seconds), so it cannot pin a delivery worker. The
// production client is used with only the dial and TLS name pointed at the
// local server.
func TestDoDeliveryRequest_SlowLorisTimesOut(t *testing.T) {
	cases := map[string]http.HandlerFunc{
		"headers": func(w http.ResponseWriter, r *http.Request) {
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
		},
		"body": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Length", "100000")
			w.WriteHeader(http.StatusOK)
			for r.Context().Err() == nil {
				if _, err := w.Write([]byte(" ")); err != nil {
					return
				}
				w.(http.Flusher).Flush()
				time.Sleep(50 * time.Millisecond)
			}
		},
	}
	for name, handler := range cases {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewTLSServer(handler)
			defer srv.Close()
			u, _ := url.Parse(srv.URL)

			transport := SafeDeliveryClient.Transport.(*http.Transport).Clone()
			transport.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, network, u.Host)
			}
			transport.TLSClientConfig = srv.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
			transport.TLSClientConfig.ServerName = "example.com" // a name in the test certificate
			orig := SafeDeliveryClient
			SafeDeliveryClient = &http.Client{Transport: transport, CheckRedirect: orig.CheckRedirect}
			t.Cleanup(func() { SafeDeliveryClient = orig })

			const deadline = 500 * time.Millisecond
			ctx, cancel := context.WithTimeout(context.Background(), deadline)
			defer cancel()
			began := time.Now()
			// A public IP literal passes ValidateDeliveryURL without a DNS lookup.
			_, _, err := doDeliveryRequest(ctx, "https://93.184.216.34:"+u.Port()+"/hook", []byte(`{}`), "sig", 0, "e", "id", "d", 1)
			elapsed := time.Since(began)
			if name == "body" {
				// The status is read and the body closed unread, so a dribbling
				// body never holds the worker.
				require.NoError(t, err, "the request reached the receiver")
				assert.Less(t, elapsed, deadline)
				return
			}
			require.ErrorIs(t, err, context.DeadlineExceeded)
			assert.GreaterOrEqual(t, elapsed, deadline-100*time.Millisecond, "it was the deadline that ended it")
			assert.Less(t, elapsed, deadline+2*time.Second, "the delivery deadline bounds dribbled headers")
		})
	}
}
