package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOptionalUserContextMiddleware(t *testing.T) {
	initTestJWTKeys(t)

	userUUID := uuid.New()
	// A hosted login session token: aud is the client it was minted for, and it
	// carries the session it was minted from.
	validToken, err := jwt.GenerateAccessTokenWithOptions(
		userUUID.String(), "openid", "https://auth.example.com",
		"my-client", "my-client", "provider-1",
		&jwt.AccessTokenOptions{SessionID: uuid.NewString()},
	)
	require.NoError(t, err)
	// OAU-001: tokens that are not the user's hosted login session.
	oauthIssued := func(clientID string) string {
		tok, err := jwt.GenerateAccessTokenWithOptions(
			userUUID.String(), "openid", "https://auth.example.com",
			clientID, clientID, "provider-1",
			&jwt.AccessTokenOptions{SessionID: uuid.NewString(), ExtraClaims: map[string]any{OAuthIssuedClaim: true}},
		)
		require.NoError(t, err)
		return tok
	}
	thirdPartyToken := oauthIssued("third-party-app")
	firstPartyToken := oauthIssued("identity-app")
	apiAudienceToken, err := jwt.GenerateAccessToken(
		userUUID.String(), "openid", "https://auth.example.com",
		"https://api.example.com", "my-client", "provider-1",
	)
	require.NoError(t, err)

	resolvedUser := func(_, _ string) (*authctx.UserContext, error) {
		return &authctx.UserContext{User: &authctx.AuthUser{UserID: 1, UserUUID: userUUID}}, nil
	}

	cases := []struct {
		name     string
		setup    func(r *http.Request)
		findFn   func(sub, cID string) (*authctx.UserContext, error)
		wantUser bool
	}{
		{
			name:  "no token -> unauthenticated, no 401",
			setup: func(_ *http.Request) {},
		},
		{
			name: "invalid token -> unauthenticated",
			setup: func(r *http.Request) {
				r.AddCookie(&http.Cookie{Name: "__Host-access_token", Value: "garbage.token"})
			},
		},
		{
			name: "valid cookie token + user found -> populated",
			setup: func(r *http.Request) {
				r.AddCookie(&http.Cookie{Name: "__Host-access_token", Value: validToken})
			},
			findFn:   resolvedUser,
			wantUser: true,
		},
		{
			name: "valid bearer token + user found -> populated",
			setup: func(r *http.Request) {
				r.Header.Set("Authorization", "Bearer "+validToken)
			},
			findFn:   resolvedUser,
			wantUser: true,
		},
		{
			name: "valid token + user not found -> unauthenticated",
			setup: func(r *http.Request) {
				r.AddCookie(&http.Cookie{Name: "__Host-access_token", Value: validToken})
			},
			findFn: func(_, _ string) (*authctx.UserContext, error) { return nil, nil },
		},
		{
			name: "token a third-party client got from /oauth/token -> unauthenticated (bearer)",
			setup: func(r *http.Request) {
				r.Header.Set("Authorization", "Bearer "+thirdPartyToken)
			},
			findFn: resolvedUser,
		},
		{
			name: "token a third-party client got from /oauth/token -> unauthenticated (cookie)",
			setup: func(r *http.Request) {
				r.AddCookie(&http.Cookie{Name: "__Host-access_token", Value: thirdPartyToken})
			},
			findFn: resolvedUser,
		},
		{
			name: "API-audience token -> unauthenticated",
			setup: func(r *http.Request) {
				r.Header.Set("Authorization", "Bearer "+apiAudienceToken)
			},
			findFn: resolvedUser,
		},
		{
			name: "token the first-party identity app got from /oauth/token -> populated",
			setup: func(r *http.Request) {
				r.AddCookie(&http.Cookie{Name: "__Host-access_token", Value: firstPartyToken})
			},
			findFn:   resolvedUser,
			wantUser: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var captured *authctx.AuthUser
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				captured = AuthFromRequest(r).User
				w.WriteHeader(http.StatusOK)
			})

			provider := &mockContextProvider{findFn: tc.findFn}
			resolver := &stubFirstPartyResolver{firstParty: map[string]bool{"identity-app": true}}
			mw := OptionalUserContextMiddleware(provider, newFakeCache(), resolver)

			req := httptest.NewRequest(http.MethodGet, "/oauth/authorize", nil)
			tc.setup(req)
			rr := httptest.NewRecorder()
			mw(next).ServeHTTP(rr, req)

			// The middleware never rejects the request — absence of a session is
			// handled downstream (login_required), not by a 401 here.
			assert.Equal(t, http.StatusOK, rr.Code)
			if tc.wantUser {
				require.NotNil(t, captured)
				assert.Equal(t, userUUID, captured.UserUUID)
			} else {
				assert.Nil(t, captured)
			}
		})
	}
}
