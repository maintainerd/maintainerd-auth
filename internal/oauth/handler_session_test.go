package oauth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockOAuthSessionService struct {
	endSessionFn        func(context.Context, OAuthEndSessionRequestDTO) (string, *apperror.OAuthError)
	frontchannelFn      func(context.Context, OAuthEndSessionRequestDTO) []string
	backchannelLogoutFn func(context.Context, OAuthBackchannelLogoutRequestDTO) *apperror.OAuthError
}

func (m *mockOAuthSessionService) EndSession(ctx context.Context, req OAuthEndSessionRequestDTO) (string, *apperror.OAuthError) {
	if m.endSessionFn != nil {
		return m.endSessionFn(ctx, req)
	}
	return "", nil
}
func (m *mockOAuthSessionService) FrontchannelLogoutURIs(ctx context.Context, req OAuthEndSessionRequestDTO) []string {
	if m.frontchannelFn != nil {
		return m.frontchannelFn(ctx, req)
	}
	return nil
}
func (m *mockOAuthSessionService) BackchannelLogout(ctx context.Context, req OAuthBackchannelLogoutRequestDTO) *apperror.OAuthError {
	if m.backchannelLogoutFn != nil {
		return m.backchannelLogoutFn(ctx, req)
	}
	return nil
}

func TestOAuthSessionHandler_EndSession_GET(t *testing.T) {
	// UIX-105: with no post_logout_redirect_uri the browser rests on the hosted
	// login's branded /logout page, not on a JSON document.
	t.Run("no redirect URI lands on the hosted /logout page", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodGet, "/oauth/end_session?client_id=app", nil)
		w := httptest.NewRecorder()
		NewOAuthSessionHandler(&mockOAuthSessionService{}).EndSession(w, r)
		require.Equal(t, http.StatusFound, w.Code)
		loc, err := url.Parse(w.Header().Get("Location"))
		require.NoError(t, err)
		assert.Equal(t, "/logout", loc.Path)
		assert.Equal(t, "app", loc.Query().Get("client_id"))
		assert.Empty(t, loc.Query().Get("error"))
	})

	t.Run("clears the session cookie so logout truly ends the session", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodGet, "/oauth/end_session", nil)
		w := httptest.NewRecorder()
		NewOAuthSessionHandler(&mockOAuthSessionService{}).EndSession(w, r)

		var accessCleared bool
		for _, c := range w.Result().Cookies() {
			if c.Name == "__Host-access_token" && c.Value == "" {
				accessCleared = true
			}
		}
		assert.True(t, accessCleared, "EndSession must clear the __Host-access_token cookie")
	})

	t.Run("redirect when redirect_uri is returned", func(t *testing.T) {
		svc := &mockOAuthSessionService{
			endSessionFn: func(context.Context, OAuthEndSessionRequestDTO) (string, *apperror.OAuthError) {
				return "https://app.example.com/logout-cb", nil
			},
		}
		r := httptest.NewRequest(http.MethodGet, "/oauth/end_session", nil)
		w := httptest.NewRecorder()
		NewOAuthSessionHandler(svc).EndSession(w, r)
		assert.Equal(t, http.StatusFound, w.Code)
	})

	// UIX-105: a refused logout (bad hint, unregistered URI) explains itself on
	// the branded /logout page; the session is not ended.
	t.Run("service error lands on /logout with the error code", func(t *testing.T) {
		svc := &mockOAuthSessionService{
			endSessionFn: func(context.Context, OAuthEndSessionRequestDTO) (string, *apperror.OAuthError) {
				return "", apperror.NewOAuthInvalidRequest("bad")
			},
		}
		r := httptest.NewRequest(http.MethodGet, "/oauth/end_session?post_logout_redirect_uri=https%3A%2F%2Fevil.example", nil)
		w := httptest.NewRecorder()
		NewOAuthSessionHandler(svc).EndSession(w, r)
		require.Equal(t, http.StatusFound, w.Code)
		loc, err := url.Parse(w.Header().Get("Location"))
		require.NoError(t, err)
		assert.Equal(t, "/logout", loc.Path)
		assert.Equal(t, "invalid_request", loc.Query().Get("error"))
		assert.NotContains(t, w.Header().Get("Location"), "evil.example")
		assert.Empty(t, w.Result().Cookies(), "a refused logout does not end the session")
	})
}

// UIX-252: the hosted login page asks with fetch and navigates itself, so a
// failing endpoint is an error it can show, not the document on screen.
func TestOAuthSessionHandler_EndSession_JSON(t *testing.T) {
	ask := func(t *testing.T, svc *mockOAuthSessionService, accept string) (*httptest.ResponseRecorder, *url.URL) {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, "/oauth/end_session?client_id=app", nil)
		r.Header.Set("Accept", accept)
		w := httptest.NewRecorder()
		NewOAuthSessionHandler(svc).EndSession(w, r)
		if w.Code != http.StatusOK {
			return w, nil
		}
		var body struct {
			Success bool                       `json:"success"`
			Data    OAuthEndSessionResponseDTO `json:"data"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		assert.True(t, body.Success)
		assert.Equal(t, "no-store", w.Header().Get("Cache-Control"))
		target, err := url.Parse(body.Data.RedirectURI)
		require.NoError(t, err)
		return w, target
	}
	const fetchAccept = "application/json, text/plain, */*"

	t.Run("the validated redirect is returned and the session ends", func(t *testing.T) {
		w, target := ask(t, &mockOAuthSessionService{endSessionFn: func(context.Context, OAuthEndSessionRequestDTO) (string, *apperror.OAuthError) {
			return "https://app.example.com/bye?state=s", nil
		}}, fetchAccept)
		assert.Equal(t, "https://app.example.com/bye?state=s", target.String())
		assert.NotEmpty(t, w.Result().Cookies(), "the auth cookies are cleared")
	})

	t.Run("a refused logout returns the /logout page with its code and ends nothing", func(t *testing.T) {
		w, target := ask(t, &mockOAuthSessionService{endSessionFn: func(context.Context, OAuthEndSessionRequestDTO) (string, *apperror.OAuthError) {
			return "", apperror.NewOAuthInvalidRequest("bad")
		}}, fetchAccept)
		assert.Equal(t, "/logout", target.Path)
		assert.Equal(t, "invalid_request", target.Query().Get("error"))
		assert.Empty(t, w.Result().Cookies())
	})

	t.Run("with front-channel logout URIs nothing ends until the page opens the endpoint itself", func(t *testing.T) {
		ended := false
		w, target := ask(t, &mockOAuthSessionService{
			frontchannelFn: func(context.Context, OAuthEndSessionRequestDTO) []string {
				return []string{"https://rp.example.com/fcl"}
			},
			endSessionFn: func(context.Context, OAuthEndSessionRequestDTO) (string, *apperror.OAuthError) {
				ended = true
				return "", nil
			},
		}, fetchAccept)
		assert.Empty(t, target.String())
		assert.False(t, ended)
		assert.Empty(t, w.Result().Cookies())
	})

	t.Run("a browser navigation still gets the redirect", func(t *testing.T) {
		w, _ := ask(t, &mockOAuthSessionService{}, "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
		assert.Equal(t, http.StatusFound, w.Code)
	})
}

func TestOAuthSessionHandler_EndSession_POST(t *testing.T) {
	t.Run("body parse error returns 400", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodPost, "/oauth/end_session", errReader{})
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		NewOAuthSessionHandler(&mockOAuthSessionService{}).EndSession(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("success lands on /logout", func(t *testing.T) {
		r := formPost(t, "/oauth/end_session", url.Values{})
		w := httptest.NewRecorder()
		NewOAuthSessionHandler(&mockOAuthSessionService{}).EndSession(w, r)
		assert.Equal(t, http.StatusFound, w.Code)
		assert.Contains(t, w.Header().Get("Location"), "/logout")
	})
}

func TestOAuthSessionHandler_BackchannelLogout(t *testing.T) {
	t.Run("body parse error returns 400", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodPost, "/oauth/logout/backchannel", errReader{})
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		NewOAuthSessionHandler(&mockOAuthSessionService{}).BackchannelLogout(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("validation error returns 400", func(t *testing.T) {
		r := formPost(t, "/oauth/logout/backchannel", url.Values{})
		w := httptest.NewRecorder()
		NewOAuthSessionHandler(&mockOAuthSessionService{}).BackchannelLogout(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("success returns 200", func(t *testing.T) {
		r := formPost(t, "/oauth/logout/backchannel", url.Values{"logout_token": {"eyJ..."}})
		w := httptest.NewRecorder()
		NewOAuthSessionHandler(&mockOAuthSessionService{}).BackchannelLogout(w, r)
		assert.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("service error returns oauth error", func(t *testing.T) {
		svc := &mockOAuthSessionService{
			backchannelLogoutFn: func(context.Context, OAuthBackchannelLogoutRequestDTO) *apperror.OAuthError {
				return apperror.NewOAuthInvalidRequest("bad token")
			},
		}
		r := formPost(t, "/oauth/logout/backchannel", url.Values{"logout_token": {"bad"}})
		w := httptest.NewRecorder()
		NewOAuthSessionHandler(svc).BackchannelLogout(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})
}
