package oauth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// OAU-007: an access token is not an id_token_hint, so presenting one must not
// identify (and log out) the user.
func TestOAuthSessionService_EndSession_HintMustBeIDToken(t *testing.T) {
	initTestJWTKeysService(t)
	ctx := context.Background()
	lookups := 0
	svc := newOAuthSessionSvc(nil,
		&mockUserRepo{findBySubAndClientIDFn: func(string, string) (*User, error) {
			lookups++
			return &User{UserID: 42, UserUUID: uuid.New()}, nil
		}},
		&mockOAuthRefreshTokenRepo{}, &mockAuthEventService{})

	accessToken, err := jwt.GenerateAccessToken("user-sub", "openid", "https://auth.example.com", "my-client", "my-client", "default-provider")
	require.NoError(t, err)
	_, oerr := svc.EndSession(ctx, OAuthEndSessionRequestDTO{IDTokenHint: accessToken, ClientID: "my-client"})
	require.NotNil(t, oerr, "an access token is not a logout hint: refused, nothing ended")
	assert.Equal(t, "invalid_request", oerr.Code)
	assert.Zero(t, lookups, "an access token must not identify the user to log out")

	idToken, err := jwt.GenerateIDTokenWithContext(ctx, "user-sub", "https://auth.example.com", "my-client", "default-provider", &jwt.UserProfile{}, "", nil)
	require.NoError(t, err)
	_, oerr = svc.EndSession(ctx, OAuthEndSessionRequestDTO{IDTokenHint: idToken, ClientID: "my-client"})
	require.Nil(t, oerr)
	assert.Equal(t, 1, lookups)
}

// OAU-007: end_session is reached without an access token; behind the JWT gate
// an expired cookie answered 401 JSON and nothing was logged out.
func TestOAuthPublicRoute_EndSessionNeedsNoAccessToken(t *testing.T) {
	r := chi.NewRouter()
	OAuthPublicRoute(r,
		NewOAuthAuthorizeHandler(&mockOAuthAuthorizeService{}),
		NewOAuthConnectionsHandler(nil),
		NewOAuthTokenHandler(&mockOAuthTokenService{}, nil),
		NewOAuthTokenExchangeHandler(&mockOAuthTokenExchangeService{}, nil),
		NewOAuthConsentHandler(&mockOAuthConsentService{}),
		NewOAuthUserInfoHandler(),
		NewOAuthPARHandler(&mockOAuthPARService{}),
		NewOAuthDeviceHandler(&mockOAuthDeviceService{}),
		NewOAuthSessionHandler(&mockOAuthSessionService{}),
		NewOAuthCIBAHandler(&mockOAuthCIBAService{}),
		NewOAuthRegisterHandler(&mockOAuthRegisterService{}),
		nil, nil, nil, nil,
	)
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(method, "/oauth/end_session", nil))
		// Reached and completed (not a 401): it lands on the hosted /logout page.
		assert.Equal(t, http.StatusFound, w.Code, method)
	}
}

// OAU-007: client_id is optional when id_token_hint is present; the client is
// the hint's audience, and a different client_id is refused (RP-Initiated
// Logout 1.0 §2).
func TestOAuthSessionService_EndSession_ClientFromHintAudience(t *testing.T) {
	initTestJWTKeysService(t)
	ctx := context.Background()
	var lookedUpClient string
	svc := newOAuthSessionSvc(nil,
		&mockUserRepo{findBySubAndClientIDFn: func(_ string, clientID string) (*User, error) {
			lookedUpClient = clientID
			return &User{UserID: 42, UserUUID: uuid.New()}, nil
		}},
		&mockOAuthRefreshTokenRepo{}, &mockAuthEventService{})
	idToken, err := jwt.GenerateIDTokenWithContext(ctx, "user-sub", "https://auth.example.com", "my-client", "default-provider", &jwt.UserProfile{}, "", nil)
	require.NoError(t, err)

	_, oerr := svc.EndSession(ctx, OAuthEndSessionRequestDTO{IDTokenHint: idToken})
	require.Nil(t, oerr)
	assert.Equal(t, "my-client", lookedUpClient, "the hint's aud names the client")

	_, oerr = svc.EndSession(ctx, OAuthEndSessionRequestDTO{IDTokenHint: idToken, ClientID: "other-client"})
	require.NotNil(t, oerr)
	assert.Equal(t, "invalid_request", oerr.Code)
}

// RP-initiated logout ends only the session the hint names: its refresh tokens
// are revoked, not every token the user holds on other devices.
func TestOAuthSessionService_EndSession_RevokesOnlyTheHintedSession(t *testing.T) {
	initTestJWTKeysService(t)
	ctx := context.Background()
	sid := uuid.New()
	tokens := &mockOAuthRefreshTokenRepo{}
	svc := newOAuthSessionSvc(nil,
		&mockUserRepo{findBySubAndClientIDFn: func(string, string) (*User, error) {
			return &User{UserID: 42, UserUUID: uuid.New()}, nil
		}},
		tokens, &mockAuthEventService{})

	idToken, err := jwt.GenerateIDTokenWithContext(ctx, "user-sub", "https://auth.example.com", "my-client", "default-provider",
		&jwt.UserProfile{}, "", &jwt.IDTokenParams{SessionID: sid.String()})
	require.NoError(t, err)
	_, oerr := svc.EndSession(ctx, OAuthEndSessionRequestDTO{IDTokenHint: idToken})
	require.Nil(t, oerr)
	assert.Equal(t, []uuid.UUID{sid}, tokens.revokedSessions)
}

// fixedTenantResolver resolves every slug to one tenant and the system tenant
// to another.
type fixedTenantResolver struct{ tenant, system int64 }

func (f fixedTenantResolver) ResolveTenantIDByName(context.Context, string) (int64, bool, error) {
	return f.tenant, false, nil
}
func (f fixedTenantResolver) ResolveSystemTenantID(context.Context) (int64, error) {
	return f.system, nil
}

// MTN-023: an ID token issued for another tenant's client is no hint on this
// tenant's host: no session is ended, no refresh token revoked, and the other
// client's logout URI is not the redirect.
func TestOAuthSessionService_EndSession_HintFromAnotherTenantIsNoHint(t *testing.T) {
	initTestJWTKeysService(t)
	const hostTenant, otherTenant = int64(2), int64(1)
	idToken, err := jwt.GenerateIDTokenWithContext(context.Background(), "user-sub", "https://auth.example.com", "a-client", "default-provider", &jwt.UserProfile{}, "", &jwt.IDTokenParams{SessionID: uuid.NewString()})
	require.NoError(t, err)

	run := func(clientTenant int64, host middleware.RequestTenant, req OAuthEndSessionRequestDTO) (*recordingSessionEnder, *mockOAuthRefreshTokenRepo, *mockAuthEventService, string, *apperror.OAuthError) {
		ender := &recordingSessionEnder{}
		tokens := &mockOAuthRefreshTokenRepo{}
		events := &mockAuthEventService{}
		svc := &oauthSessionService{
			clientRepo: &mockClientRepo{findByIdentifierFn: func(string) (*Client, error) {
				return &Client{TenantID: clientTenant}, nil
			}},
			userRepo:         &mockUserRepo{findBySubAndClientIDFn: func(string, string) (*User, error) { return &User{UserID: 42}, nil }},
			refreshTokenRepo: tokens, authEventService: events, sessions: ender,
			replay:  newLogoutTokenReplay(nil),
			tenants: fixedTenantResolver{tenant: hostTenant, system: 9},
		}
		ctx := middleware.WithRequestTenant(context.Background(), host)
		req.IDTokenHint = idToken
		redirect, oerr := svc.EndSession(ctx, req)
		return ender, tokens, events, redirect, oerr
	}
	tenantHost := middleware.RequestTenant{Surface: "identity", Slug: "b", OK: true}

	ender, tokens, _, redirect, oerr := run(otherTenant, tenantHost, OAuthEndSessionRequestDTO{PostLogoutRedirectURI: "https://rp.example.com/out"})
	require.Nil(t, oerr)
	assert.Zero(t, ender.calls, "another tenant's session must not be ended")
	assert.Empty(t, tokens.revokedSessions)
	assert.Empty(t, redirect, "another tenant's logout URI must not be the redirect")

	// An explicit client_id equal to the hint's audience gets the same answer.
	ender, _, _, _, oerr = run(otherTenant, tenantHost, OAuthEndSessionRequestDTO{ClientID: "a-client"})
	require.Nil(t, oerr)
	assert.Zero(t, ender.calls)

	// The system host binds to the system tenant, not to any tenant.
	ender, _, _, _, oerr = run(otherTenant, middleware.RequestTenant{Surface: "identity", IsSystem: true, OK: true}, OAuthEndSessionRequestDTO{})
	require.Nil(t, oerr)
	assert.Zero(t, ender.calls)

	// The same hint on its own tenant's host still ends the session.
	ender, _, _, _, oerr = run(hostTenant, tenantHost, OAuthEndSessionRequestDTO{})
	require.Nil(t, oerr)
	assert.Equal(t, 1, ender.calls)
}

// MTN-023: the front-channel participants are not listed for another tenant's
// hint either (they are collected before the session ends).
func TestOAuthSessionService_FrontchannelLogoutURIs_OtherTenantHint(t *testing.T) {
	initTestJWTKeysService(t)
	idToken, err := jwt.GenerateIDTokenWithContext(context.Background(), "user-sub", "https://auth.example.com", "a-client", "default-provider", &jwt.UserProfile{}, "", &jwt.IDTokenParams{SessionID: uuid.NewString()})
	require.NoError(t, err)
	svc := &oauthSessionService{
		db: &gorm.DB{}, // never reached: the tenant check refuses first
		clientRepo: &mockClientRepo{findByIdentifierFn: func(string) (*Client, error) {
			return &Client{TenantID: 1}, nil
		}},
		tenants: fixedTenantResolver{tenant: 2, system: 9},
	}
	ctx := middleware.WithRequestTenant(context.Background(), middleware.RequestTenant{Surface: "identity", Slug: "b", OK: true})
	assert.Nil(t, svc.FrontchannelLogoutURIs(ctx, OAuthEndSessionRequestDTO{IDTokenHint: idToken}))
}
