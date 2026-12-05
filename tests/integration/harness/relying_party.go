//go:build integration || e2e

package harness

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// BackchannelReceiver starts an HTTP server that stands in for a relying
// party's back-channel logout endpoint (OIDC Back-Channel Logout §2.5). It is
// an external party the OP calls, not a stand-in for the OP's own routers, and
// it returns the server's base URL and every logout_token it receives.
func BackchannelReceiver(t testing.TB) (string, <-chan string) {
	t.Helper()
	got := make(chan string, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		got <- r.PostFormValue("logout_token")
	}))
	t.Cleanup(srv.Close)
	return srv.URL, got
}
