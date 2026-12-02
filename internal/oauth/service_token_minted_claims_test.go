package oauth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/cache"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
)

// mintedAccessClaims validates tok exactly as a resource server does (signature,
// this server's issuer, access-token type) and returns its claims. A token that
// fails here is one every protected route would reject.
func mintedAccessClaims(t *testing.T, tok string) map[string]any {
	t.Helper()
	claims, err := jwt.ValidateAccessTokenWithContext(context.Background(), tok)
	require.NoError(t, err, "a minted access token must pass the resource-side validator")
	return claims
}

// TST-002 case 6 (RFC 9700 §2.1.1): a verifier sent for a code issued WITHOUT a
// challenge is a PKCE downgrade — the attacker stripped code_challenge from the
// authorization request. It must be refused, not ignored, and the code must not
// be burnt.
func TestExchangeAuthorizationCode_PKCEDowngradeRefused(t *testing.T) {
	db, mock := newMockDB(t)
	expectClientLookup(mock, mockConfidentialClientRows(t))
	marked := 0
	svc := newOAuthTokenSvc(db, &mockClientRepo{},
		&mockOAuthAuthCodeRepo{
			findByCodeHashFn: func(string) (*OAuthAuthorizationCode, error) {
				return &OAuthAuthorizationCode{
					ClientID:    10,
					TenantID:    1,
					RedirectURI: "https://example.com/callback",
					ExpiresAt:   time.Now().Add(time.Minute),
				}, nil
			},
			markUsedFn: func(int64) error { marked++; return nil },
		},
		&mockOAuthRefreshTokenRepo{}, &mockUserRepo{},
		&mockUserIdentityRepo{findByUserIDAndClientIDFn: func(_, _ int64) (*UserIdentity, error) { return nil, nil }},
		&mockAuthEventService{})

	result, oerr := svc.Exchange(context.Background(), OAuthTokenRequestDTO{
		GrantType:    "authorization_code",
		Code:         "code123",
		RedirectURI:  "https://example.com/callback",
		CodeVerifier: "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk",
		ClientSecret: testM2MSecret,
	}, OAuthClientCredentials{ClientID: "my-client", ClientSecret: testM2MSecret})

	require.NotNil(t, oerr)
	assert.Nil(t, result)
	assert.Equal(t, "invalid_grant", oerr.Code)
	assert.Contains(t, oerr.Description, "no code_challenge")
	assert.Zero(t, marked, "a refused downgrade must not consume the code")
}

// M19 (TST-013): introspection is scoped to the caller's tenant. Every tenant's
// tokens share one signing key, so the tenant of the token's client is the only
// binding. The older cross-tenant subtest used a foreign `iss` and an unknown
// client, so it went inactive for other reasons and never reached this check.
func TestIntrospect_TokenOfAnotherTenantsClientIsInactive(t *testing.T) {
	initTestJWTKeysService(t)
	introspect := func(t *testing.T, tokenClientTenant int64) *OAuthIntrospectResponseDTO {
		t.Helper()
		db, mock := newMockDB(t)
		expectClientLookup(mock, introspectCallerRows(t)) // the caller: my-client, tenant 1
		// The token's client and its Tenant preload, both in tokenClientTenant (a
		// preload row for another tenant would fail the lookup and hide the check).
		mock.ExpectQuery(`SELECT`).WillReturnRows(sqlmock.NewRows([]string{
			"client_id", "client_uuid", "tenant_id", "client_type", "identifier", "status", "token_endpoint_auth_method",
		}).AddRow(20, uuid.New(), tokenClientTenant, "spa", "other-client", "active", "none"))
		mock.ExpectQuery(`SELECT`).WillReturnRows(sqlmock.NewRows([]string{"tenant_id", "tenant_uuid", "name", "identifier", "status"}).
			AddRow(tokenClientTenant, uuid.New(), "t", "t", "active"))
		tok, err := jwt.GenerateAccessToken("victim-sub", "openid admin", "https://auth.example.com", "other-client", "other-client", "default-provider")
		require.NoError(t, err)
		svc := newOAuthTokenSvc(db, &mockClientRepo{}, &mockOAuthAuthCodeRepo{}, &mockOAuthRefreshTokenRepo{},
			&mockUserRepo{}, &mockUserIdentityRepo{}, &mockAuthEventService{})
		result, oerr := svc.Introspect(context.Background(), OAuthIntrospectRequestDTO{Token: tok},
			OAuthClientCredentials{ClientID: "my-client", ClientSecret: testM2MSecret})
		require.Nil(t, oerr)
		return result
	}

	t.Run("control: a token of another client in the caller's tenant is active", func(t *testing.T) {
		res := introspect(t, 1)
		assert.True(t, res.Active)
		assert.Equal(t, "victim-sub", res.Sub)
	})
	t.Run("a token of a client in another tenant is inactive and leaks nothing", func(t *testing.T) {
		res := introspect(t, 2)
		assert.False(t, res.Active)
		assert.Empty(t, res.Sub)
		assert.Empty(t, res.Scope)
	})
}

// TST-002 case 5 (RFC 6749 §4.1.2): replaying a used code must revoke what the
// first redemption issued, not only answer invalid_grant.
func TestExchangeAuthorizationCode_ReplayRevokesIssuedTokens(t *testing.T) {
	db, mock := newMockDB(t)
	expectClientLookup(mock, mockClientRows())
	repo := &mockOAuthRefreshTokenRepo{}
	svc := newOAuthTokenSvc(db, &mockClientRepo{},
		&mockOAuthAuthCodeRepo{findByCodeHashFn: func(string) (*OAuthAuthorizationCode, error) {
			return &OAuthAuthorizationCode{
				ClientID: 10, UserID: 1, TenantID: 1, Used: true,
				RedirectURI: "https://example.com/callback", ExpiresAt: time.Now().Add(time.Minute),
			}, nil
		}},
		repo, &mockUserRepo{},
		&mockUserIdentityRepo{findByUserIDAndClientIDFn: func(_, _ int64) (*UserIdentity, error) { return nil, nil }},
		&mockAuthEventService{})

	result, oerr := svc.Exchange(context.Background(), OAuthTokenRequestDTO{
		GrantType: "authorization_code", Code: "replayed", RedirectURI: "https://example.com/callback",
	}, OAuthClientCredentials{ClientID: "my-client"})

	require.NotNil(t, oerr)
	assert.Nil(t, result)
	assert.Equal(t, "invalid_grant", oerr.Code)
	assert.Equal(t, [][2]int64{{1, 10}}, repo.revokedUserClient,
		"the user's refresh tokens for this client must be revoked")
}

// TST-002 case 8: losing the MarkUsed race to a concurrent redemption is the
// caller's invalid_grant, not a server fault, and nothing is minted.
func TestExchangeAuthorizationCode_ConcurrentRedemptionIsInvalidGrant(t *testing.T) {
	verifier := "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	db, mock := newMockDB(t)
	expectClientLookup(mock, mockClientRows())
	svc := newOAuthTokenSvc(db, &mockClientRepo{},
		&mockOAuthAuthCodeRepo{
			findByCodeHashFn: func(string) (*OAuthAuthorizationCode, error) {
				return &OAuthAuthorizationCode{
					OAuthAuthorizationCodeID: 1, ClientID: 10, UserID: 1, TenantID: 1,
					RedirectURI:   "https://example.com/callback",
					CodeChallenge: crypto.ComputeS256Challenge(verifier), CodeChallengeMethod: "S256",
					ExpiresAt: time.Now().Add(time.Minute),
				}, nil
			},
			markUsedFn: func(int64) error { return apperror.NewConflict("already used") },
		},
		&mockOAuthRefreshTokenRepo{createFn: func(n *OAuthRefreshToken) (*OAuthRefreshToken, error) {
			t.Fatal("nothing may be minted for a lost race")
			return n, nil
		}},
		&mockUserRepo{},
		&mockUserIdentityRepo{findByUserIDAndClientIDFn: func(_, _ int64) (*UserIdentity, error) { return nil, nil }},
		&mockAuthEventService{})

	result, oerr := svc.Exchange(context.Background(), OAuthTokenRequestDTO{
		GrantType: "authorization_code", Code: "c", RedirectURI: "https://example.com/callback", CodeVerifier: verifier,
	}, OAuthClientCredentials{ClientID: "my-client"})

	require.NotNil(t, oerr)
	assert.Nil(t, result)
	assert.Equal(t, "invalid_grant", oerr.Code)
	assert.Contains(t, oerr.Description, "already been used")
}

// TST-002 case 1 (RFC 9700 §4.14.2): presenting an already-rotated refresh
// token means the family leaked. The defensive effect is revoking the whole
// family, not only answering invalid_grant.
func TestExchangeRefreshToken_ReuseRevokesFamily(t *testing.T) {
	db, mock := newMockDB(t)
	expectClientLookup(mock, mockClientRows())
	familyID := uuid.New()
	revokedAt := time.Now().Add(-time.Hour)
	repo := &mockOAuthRefreshTokenRepo{
		findByTokenHashFn: func(string) (*OAuthRefreshToken, error) {
			return &OAuthRefreshToken{
				OAuthRefreshTokenID: 1, FamilyID: familyID, ClientID: 10, UserID: 1, TenantID: 1,
				IsRevoked: true, RevokedAt: &revokedAt, ExpiresAt: time.Now().Add(time.Hour),
			}, nil
		},
		createFn: func(n *OAuthRefreshToken) (*OAuthRefreshToken, error) {
			t.Fatal("a reused refresh token must not mint a new one")
			return n, nil
		},
	}
	svc := newOAuthTokenSvc(db, &mockClientRepo{}, &mockOAuthAuthCodeRepo{}, repo, &mockUserRepo{},
		&mockUserIdentityRepo{findByUserIDAndClientIDFn: func(_, _ int64) (*UserIdentity, error) { return nil, nil }},
		&mockAuthEventService{})

	_, oerr := svc.Exchange(context.Background(), OAuthTokenRequestDTO{
		GrantType: "refresh_token", RefreshToken: "stolen",
	}, OAuthClientCredentials{ClientID: "my-client"})

	require.NotNil(t, oerr)
	assert.Equal(t, "invalid_grant", oerr.Code)
	assert.Equal(t, []uuid.UUID{familyID}, repo.revokedFamilies,
		"reuse must revoke exactly the stored token's family")
}

// TST-028 cases 1, 2 and 4: the claims the authorization_code grant mints. The
// SPA sends `audience` on /authorize only; the code carries it, and the token
// must be addressed to that API — not to client_id, which every audience-checking
// resource server rejects. acr/amr/auth_time come from the login session.
func TestExchangeAuthorizationCode_MintedClaims(t *testing.T) {
	initTestJWTKeysService(t)
	const api = "https://api.example.com"
	verifier := "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	sid := uuid.New()
	authTime := time.Now().Add(-10 * time.Minute).Truncate(time.Second)

	newSvc := func(t *testing.T, minted *int) (OAuthTokenService, sqlmock.Sqlmock) {
		t.Helper()
		db, mock := newMockDB(t)
		expectClientLookup(mock, mockClientRows())
		svc := newOAuthTokenSvc(db, &mockClientRepo{},
			&mockOAuthAuthCodeRepo{
				findByCodeHashFn: func(string) (*OAuthAuthorizationCode, error) {
					return &OAuthAuthorizationCode{
						OAuthAuthorizationCodeID: 1, ClientID: 10, UserID: 1, TenantID: 1,
						RedirectURI:         "https://example.com/callback",
						Scope:               parseScopeFields("openid offline_access"),
						CodeChallenge:       crypto.ComputeS256Challenge(verifier),
						CodeChallengeMethod: "S256",
						Audience:            ptr.Ptr(api),
						UserSessionUUID:     &sid,
						ExpiresAt:           time.Now().Add(time.Minute),
					}, nil
				},
			},
			&mockOAuthRefreshTokenRepo{createFn: func(n *OAuthRefreshToken) (*OAuthRefreshToken, error) {
				*minted++
				return n, nil
			}},
			&mockUserRepo{findByIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: 1, UserUUID: uuid.New(), Email: "u@example.com"}, nil
			}},
			&mockUserIdentityRepo{findByUserIDAndClientIDFn: func(_, _ int64) (*UserIdentity, error) {
				return &UserIdentity{Sub: "identity-sub"}, nil
			}},
			&mockAuthEventService{})
		svc.SetSessionAuthContextResolver(fakeSessionAuthResolver{result: &SessionAuthContext{
			ACR: jwt.ACRLevel2, AMR: []string{jwt.AMRPassword, jwt.AMROTP}, AuthTime: authTime,
		}})
		return svc, mock
	}

	t.Run("the code's audience, sub and session auth facts are minted", func(t *testing.T) {
		minted := 0
		svc, mock := newSvc(t, &minted)
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT count(*)`)).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
		mock.ExpectQuery(`SELECT`).WillReturnRows(sqlmock.NewRows([]string{"name"}))

		result, oerr := svc.Exchange(context.Background(), OAuthTokenRequestDTO{
			GrantType: "authorization_code", Code: "c", RedirectURI: "https://example.com/callback",
			CodeVerifier: verifier,
		}, OAuthClientCredentials{ClientID: "my-client"})
		require.Nil(t, oerr)

		claims := mintedAccessClaims(t, result.AccessToken)
		assert.Equal(t, api, claims["aud"], "the audience bound at /authorize must reach the token")
		assert.Equal(t, "identity-sub", claims["sub"])
		assert.Equal(t, "my-client", claims["client_id"])
		assert.Equal(t, "https://auth.example.com", claims["iss"])
		assert.Equal(t, jwt.ACRLevel2, claims["acr"])
		assert.ElementsMatch(t, []any{jwt.AMRPassword, jwt.AMROTP}, claims["amr"])
		assert.EqualValues(t, authTime.Unix(), claims["auth_time"],
			"auth_time is the login, not this issuance")
		assert.Equal(t, sid.String(), claims["sid"])
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("a token request may not swap in a different audience", func(t *testing.T) {
		minted := 0
		svc, _ := newSvc(t, &minted)

		result, oerr := svc.Exchange(context.Background(), OAuthTokenRequestDTO{
			GrantType: "authorization_code", Code: "c", RedirectURI: "https://example.com/callback",
			CodeVerifier: verifier, Audience: "https://other.example.com",
		}, OAuthClientCredentials{ClientID: "my-client"})

		require.NotNil(t, oerr)
		assert.Nil(t, result)
		assert.Equal(t, "invalid_target", oerr.Code)
		assert.Contains(t, oerr.Description, "does not match the authorization request")
		assert.Zero(t, minted)
	})
}

// TST-028 case 3/4 (AUN-021): a refresh carries the session's acr and its
// ORIGINAL auth_time. Step-up freshness is measured from auth_time, so a refresh
// must not make an old MFA look fresh.
func TestExchangeRefreshToken_MintedAuthFacts(t *testing.T) {
	initTestJWTKeysService(t)
	sid := uuid.New()
	authTime := time.Now().Add(-3 * time.Hour).Truncate(time.Second)
	db, mock := newMockDB(t)
	expectClientLookup(mock, mockClientRows())
	mock.ExpectBegin()
	mock.ExpectCommit()
	svc := newOAuthTokenSvc(db, &mockClientRepo{}, &mockOAuthAuthCodeRepo{},
		&mockOAuthRefreshTokenRepo{
			findByTokenHashFn: func(string) (*OAuthRefreshToken, error) {
				return &OAuthRefreshToken{
					OAuthRefreshTokenID: 1, FamilyID: uuid.New(), ClientID: 10, UserID: 1, TenantID: 1,
					Scope: parseScopeFields("openid offline_access"), ExpiresAt: time.Now().Add(time.Hour),
					UserSessionUUID: &sid,
				}, nil
			},
		},
		&mockUserRepo{findByIDFn: func(_ any, _ ...string) (*User, error) {
			return &User{UserID: 1, UserUUID: uuid.New(), Email: "u@example.com"}, nil
		}},
		&mockUserIdentityRepo{findByUserIDAndClientIDFn: func(_, _ int64) (*UserIdentity, error) {
			return &UserIdentity{Sub: "identity-sub"}, nil
		}},
		&mockAuthEventService{})
	svc.SetSessionAuthContextResolver(fakeSessionAuthResolver{result: &SessionAuthContext{
		ACR: jwt.ACRLevel2, AMR: []string{jwt.AMRWebAuthn}, AuthTime: authTime,
	}})

	result, oerr := svc.Exchange(context.Background(), OAuthTokenRequestDTO{
		GrantType: "refresh_token", RefreshToken: "raw",
	}, OAuthClientCredentials{ClientID: "my-client"})
	require.Nil(t, oerr)

	claims := mintedAccessClaims(t, result.AccessToken)
	assert.Equal(t, "identity-sub", claims["sub"])
	assert.Equal(t, "my-client", claims["aud"])
	assert.Equal(t, jwt.ACRLevel2, claims["acr"])
	assert.EqualValues(t, authTime.Unix(), claims["auth_time"], "refresh must not reset auth_time")
	assert.Equal(t, sid.String(), claims["sid"])
}

// externalSPARows is an SPA hosted on a host that is not this server's: the
// owner's "external app finishes login, then its token is rejected" case.
func externalSPARows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{
		"client_id", "client_uuid", "tenant_id", "identity_provider_id", "name", "display_name",
		"client_type", "domain", "identifier", "secret", "status",
		"is_default", "is_system", "token_endpoint_auth_method",
		"grant_types", "response_types", "access_token_ttl", "refresh_token_ttl",
		"require_consent", "created_at", "updated_at",
	}).AddRow(
		10, uuid.New(), 1, int64(100), "ext-spa", "External SPA",
		"spa", "https://app.external.test", "ext-spa", nil, "active",
		false, false, "none",
		`{authorization_code,refresh_token}`, `{code}`, nil, nil,
		false, time.Now(), time.Now(),
	)
}

// TST-028 case 6: router-level round trip for an external-host client. The code
// is redeemed at POST /oauth/token, and the credential that comes back is then
// presented to GET /oauth/userinfo, which runs JWTAuthMiddleware and
// UserContextMiddleware like every protected route. Then the same after a
// refresh.
func TestExternalClientRoundTrip_TokenThenUserInfo(t *testing.T) {
	initTestJWTKeysService(t)
	const (
		api      = "https://api.external.test"
		redirect = "https://app.external.test/callback"
		verifier = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	)
	db, mock := newMockDB(t)

	var stored *OAuthRefreshToken
	svc := newOAuthTokenSvc(db, &mockClientRepo{},
		&mockOAuthAuthCodeRepo{findByCodeHashFn: func(string) (*OAuthAuthorizationCode, error) {
			return &OAuthAuthorizationCode{
				OAuthAuthorizationCodeID: 1, ClientID: 10, UserID: 7, TenantID: 1,
				RedirectURI:         redirect,
				Scope:               parseScopeFields("openid email offline_access"),
				CodeChallenge:       crypto.ComputeS256Challenge(verifier),
				CodeChallengeMethod: "S256",
				Audience:            ptr.Ptr(api),
				ExpiresAt:           time.Now().Add(time.Minute),
			}, nil
		}},
		&mockOAuthRefreshTokenRepo{
			createFn: func(n *OAuthRefreshToken) (*OAuthRefreshToken, error) { stored = n; return n, nil },
			findByTokenHashFn: func(h string) (*OAuthRefreshToken, error) {
				if stored != nil && stored.TokenHash == h {
					return stored, nil
				}
				return nil, nil
			},
		},
		&mockUserRepo{findByIDFn: func(_ any, _ ...string) (*User, error) {
			return &User{UserID: 7, UserUUID: uuid.New(), Email: "u@example.com"}, nil
		}},
		&mockUserIdentityRepo{findByUserIDAndClientIDFn: func(_, _ int64) (*UserIdentity, error) {
			return &UserIdentity{Sub: "ext-sub"}, nil
		}},
		&mockAuthEventService{})

	rdb := redis.NewClient(&redis.Options{Addr: "localhost:0", DialTimeout: 20 * time.Millisecond, ReadTimeout: 20 * time.Millisecond})
	router := chi.NewRouter()
	OAuthPublicRoute(router,
		NewOAuthAuthorizeHandler(&mockOAuthAuthorizeService{}),
		NewOAuthConnectionsHandler(nil),
		NewOAuthTokenHandler(svc, nil, nil),
		NewOAuthTokenExchangeHandler(&mockOAuthTokenExchangeService{}),
		NewOAuthConsentHandler(&mockOAuthConsentService{}),
		NewOAuthUserInfoHandler(),
		NewOAuthPARHandler(&mockOAuthPARService{}),
		NewOAuthDeviceHandler(&mockOAuthDeviceService{}),
		NewOAuthSessionHandler(&mockOAuthSessionService{}),
		NewOAuthCIBAHandler(&mockOAuthCIBAService{}),
		NewOAuthRegisterHandler(&mockOAuthRegisterService{}),
		hostedSessionUserProvider{},
		cache.New(rdb),
		hostedSessionFirstParty{},
		nil,
	)

	token := func(t *testing.T, form url.Values) map[string]any {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, "/oauth/token", strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Origin", "https://app.external.test")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		var body map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		return body
	}
	userinfo := func(t *testing.T, accessToken string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, "/oauth/userinfo", nil)
		r.Header.Set("Authorization", "Bearer "+accessToken)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		return w
	}
	assertAccepted := func(t *testing.T, accessToken string) {
		t.Helper()
		claims := mintedAccessClaims(t, accessToken)
		assert.Equal(t, "https://auth.example.com", claims["iss"], "iss is this server, never the client's host")
		assert.Equal(t, api, claims["aud"])
		assert.Equal(t, "ext-spa", claims["client_id"])
		w := userinfo(t, accessToken)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.Contains(t, w.Body.String(), `"sub":"ext-sub"`)
	}

	// Code exchange: client lookup, client→API grant check, API permissions.
	expectClientLookup(mock, externalSPARows())
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT count(*)`)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery(`SELECT`).WillReturnRows(sqlmock.NewRows([]string{"name"}))
	first := token(t, url.Values{
		"grant_type": {"authorization_code"}, "code": {"c"}, "redirect_uri": {redirect},
		"code_verifier": {verifier}, "client_id": {"ext-spa"},
	})
	at, _ := first["access_token"].(string)
	rt, _ := first["refresh_token"].(string)
	require.NotEmpty(t, rt)
	assertAccepted(t, at)

	// Refresh: same expectations inside the rotation transaction.
	expectClientLookup(mock, externalSPARows())
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT count(*)`)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery(`SELECT`).WillReturnRows(sqlmock.NewRows([]string{"name"}))
	mock.ExpectCommit()
	second := token(t, url.Values{
		"grant_type": {"refresh_token"}, "refresh_token": {rt}, "client_id": {"ext-spa"},
	})
	at2, _ := second["access_token"].(string)
	assertAccepted(t, at2)
	require.NoError(t, mock.ExpectationsWereMet())
}
