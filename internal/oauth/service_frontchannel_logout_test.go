package oauth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// OAU-021: end_session collects the front-channel logout URIs of the RPs the
// session authenticated to, each with iss and sid.
func TestOAuthSessionService_FrontchannelLogoutURIs(t *testing.T) {
	origIss := config.AppPublicHostname
	config.AppPublicHostname = "https://auth.example.com"
	t.Cleanup(func() { config.AppPublicHostname = origIss })
	sid := uuid.New()
	orig := oauthSessionValidateIDTokenHint
	oauthSessionValidateIDTokenHint = func(context.Context, string) (jwtlib.MapClaims, error) {
		return jwtlib.MapClaims{"token_type": jwt.TokenTypeID, "sid": sid.String()}, nil
	}
	t.Cleanup(func() { oauthSessionValidateIDTokenHint = orig })

	db, mock := newMockDB(t)
	mock.ExpectQuery(`SELECT DISTINCT c.frontchannel_logout_uri`).WithArgs(sid, sid).
		WillReturnRows(sqlmock.NewRows([]string{"frontchannel_logout_uri"}).
			AddRow("https://rp.example.com/fc-logout?x=1").
			AddRow("http://evil.example.com/fc")) // not https: never framed
	svc := &oauthSessionService{db: db}

	uris := svc.FrontchannelLogoutURIs(context.Background(), OAuthEndSessionRequestDTO{IDTokenHint: "hint"})
	require.Len(t, uris, 1)
	assert.Contains(t, uris[0], "https://rp.example.com/fc-logout?")
	assert.Contains(t, uris[0], "x=1")
	assert.Contains(t, uris[0], "iss=https%3A%2F%2Fauth.example.com")
	assert.Contains(t, uris[0], "sid="+sid.String())

	assert.Nil(t, svc.FrontchannelLogoutURIs(context.Background(), OAuthEndSessionRequestDTO{}), "no hint, no session to name")
}

// OAU-021: with front-channel RPs, end_session answers a page that frames each
// of them, then continues to the post-logout redirect.
func TestOAuthSessionHandler_EndSession_FrontchannelPage(t *testing.T) {
	svc := &mockOAuthSessionService{
		frontchannelFn: func(context.Context, OAuthEndSessionRequestDTO) []string {
			return []string{"https://rp.example.com/fc?iss=x&sid=y"}
		},
		endSessionFn: func(context.Context, OAuthEndSessionRequestDTO) (string, *apperror.OAuthError) {
			return "https://rp.example.com/bye?state=s", nil
		},
	}
	w := httptest.NewRecorder()
	NewOAuthSessionHandler(svc).EndSession(w, httptest.NewRequest(http.MethodGet, "/oauth/end_session?id_token_hint=h", nil))

	require.Equal(t, http.StatusOK, w.Code)
	body := w.Body.String()
	assert.Contains(t, body, `<iframe src="https://rp.example.com/fc?iss=x&amp;sid=y"`)
	assert.Contains(t, body, `url=https://rp.example.com/bye?state=s`)
	assert.Contains(t, w.Header().Get("Content-Security-Policy"), "frame-src https://rp.example.com")
	assert.True(t, strings.HasPrefix(w.Header().Get("Content-Type"), "text/html"))
}

// OAU-021: a transient back-channel failure is retried; a rejection is not.
func TestBackchannelLogout_RetriesTransientFailures(t *testing.T) {
	orig := backchannelRetryDelays
	backchannelRetryDelays = []time.Duration{time.Millisecond, time.Millisecond}
	t.Cleanup(func() { backchannelRetryDelays = orig })

	serve := func(statuses ...int) (*httptest.Server, *int32) {
		var hits int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			i := atomic.AddInt32(&hits, 1) - 1
			w.WriteHeader(statuses[min(int(i), len(statuses)-1)])
		}))
		t.Cleanup(srv.Close)
		return srv, &hits
	}
	n := NewBackchannelLogoutNotifier(nil, nil, nil).(*backchannelLogoutNotifier)

	srv, hits := serve(http.StatusServiceUnavailable, http.StatusOK)
	n.deliverWithRetry(context.Background(), backchannelTarget{Identifier: "rp", BackchannelLogoutURI: srv.URL}, "tok")
	assert.Equal(t, int32(2), atomic.LoadInt32(hits), "503 then 200: one retry")

	srv, hits = serve(http.StatusBadRequest)
	n.deliverWithRetry(context.Background(), backchannelTarget{Identifier: "rp", BackchannelLogoutURI: srv.URL}, "tok")
	assert.Equal(t, int32(1), atomic.LoadInt32(hits), "a rejected token is not retried")

	srv, hits = serve(http.StatusBadGateway)
	n.deliverWithRetry(context.Background(), backchannelTarget{Identifier: "rp", BackchannelLogoutURI: srv.URL}, "tok")
	assert.Equal(t, int32(3), atomic.LoadInt32(hits), "gives up after the retries")
}
