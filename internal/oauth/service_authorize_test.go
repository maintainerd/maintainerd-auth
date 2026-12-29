package oauth

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// ── helpers ─────────────────────────────────────────────────────────────────

// testBroker is what newOAuthAuthorizeSvc injects as BrokerDeps; a test sets
// a field (and restores it) before building its service.
var testBroker BrokerDeps

func newOAuthAuthorizeSvc(
	db *gorm.DB,
	clientRepo *mockClientRepo,
	clientURIRepo *mockClientURIRepo,
	authCodeRepo *mockOAuthAuthCodeRepo,
	consentGrantRepo *mockOAuthConsentGrantRepo,
	consentChallRepo *mockOAuthConsentChallRepo,
	authEventSvc *mockAuthEventService,
) OAuthAuthorizeService {
	return NewOAuthAuthorizeService(db, nil, clientRepo, sqlAudiences{db: db}, clientURIRepo, authCodeRepo, consentGrantRepo, consentChallRepo, authEventSvc, NewOAuthAuthorizeRequestRepository(db), testAuthorizeTenantResolver, nil, nil, testBroker)
}

func validAuthorizeRequest() OAuthAuthorizeRequestDTO {
	return OAuthAuthorizeRequestDTO{
		ResponseType:        "code",
		ClientID:            "my-client",
		RedirectURI:         "https://example.com/callback",
		Scope:               "openid profile",
		State:               "state123",
		CodeChallenge:       strings.Repeat("A", 43),
		CodeChallengeMethod: "S256",
		Nonce:               "nonce123",
	}
}

func activeClient() *Client {
	return &Client{
		ClientID:       10,
		ClientUUID:     uuid.New(),
		TenantID:       1,
		Status:         shared.StatusActive,
		GrantTypes:     pq.StringArray{GrantTypeAuthorizationCode},
		ResponseTypes:  pq.StringArray{ResponseTypeCode},
		RequireConsent: false,
		ClientURIs: &[]ClientURI{
			{URI: "https://example.com/callback", Type: shared.ClientURITypeRedirect},
		},
	}
}

func activeClientWithConsent() *Client {
	c := activeClient()
	c.RequireConsent = true
	return c
}

// newMockDB creates a *gorm.DB backed by sqlmock for transaction tests.
func newMockDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	gormDB, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	require.NoError(t, err)
	return gormDB, mock
}

func TestOAuthAuthorizeService_PrepareAuthorize(t *testing.T) {
	ctx := context.Background()

	build := func(clientRepo *mockClientRepo) OAuthAuthorizeService {
		db, _ := newMockDB(t)
		return newOAuthAuthorizeSvc(db, clientRepo, &mockClientURIRepo{}, &mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{}, &mockOAuthConsentChallRepo{}, &mockAuthEventService{})
	}

	t.Run("valid request returns nil", func(t *testing.T) {
		svc := build(&mockClientRepo{findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return activeClient(), nil }})
		assert.Nil(t, svc.PrepareAuthorize(ctx, validAuthorizeRequest()))
	})

	t.Run("client lookup error returns server_error", func(t *testing.T) {
		svc := build(&mockClientRepo{findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return nil, errors.New("db error") }})
		oerr := svc.PrepareAuthorize(ctx, validAuthorizeRequest())
		require.NotNil(t, oerr)
		assert.Equal(t, "server_error", oerr.Code)
	})

	t.Run("unknown client returns invalid_request", func(t *testing.T) {
		svc := build(&mockClientRepo{
			findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return nil, nil },
			findByIdentifierFn:                  func(_ string) (*Client, error) { return nil, nil },
		})
		oerr := svc.PrepareAuthorize(ctx, validAuthorizeRequest())
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_request", oerr.Code)
	})

	t.Run("inactive client returns invalid_request", func(t *testing.T) {
		client := activeClient()
		client.Status = shared.StatusInactive
		svc := build(&mockClientRepo{findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return client, nil }})
		oerr := svc.PrepareAuthorize(ctx, validAuthorizeRequest())
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_request", oerr.Code)
	})

	t.Run("unregistered redirect_uri is rejected", func(t *testing.T) {
		svc := build(&mockClientRepo{findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return activeClient(), nil }})
		req := validAuthorizeRequest()
		req.RedirectURI = "https://evil.example.com/cb"
		require.NotNil(t, svc.PrepareAuthorize(ctx, req))
	})
}

// TestOAuthAuthorizeService_ContinueAuthorize_Binding covers the browser-binding
// gate: a persisted authorize request may only be continued by the browser that
// initiated it (whose httpOnly cookie carries the secret whose hash was stored at
// prepare time). This blocks a different authenticated session in the same tenant
// from consuming another user's pending request with a leaked request_id.
func TestOAuthAuthorizeService_ContinueAuthorize_Binding(t *testing.T) {
	ctx := context.Background()
	reqUUID := uuid.New()

	build := func() (OAuthAuthorizeService, sqlmock.Sqlmock) {
		db, mock := newMockDB(t)
		svc := newOAuthAuthorizeSvc(db, &mockClientRepo{}, &mockClientURIRepo{}, &mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{}, &mockOAuthConsentChallRepo{}, &mockAuthEventService{})
		return svc, mock
	}

	// savedRow builds the FindByUUID result for a live (unexpired, pending)
	// authorize request with the given binding_hash (nil = no binding stored).
	savedRow := func(bindingHash interface{}) *sqlmock.Rows {
		return sqlmock.NewRows([]string{
			"oauth_authorize_request_id", "oauth_authorize_request_uuid", "client_id", "tenant_id",
			"redirect_uri", "response_type", "status", "binding_hash", "expires_at",
		}).AddRow(int64(1), reqUUID, int64(10), int64(1),
			"https://example.com/callback", "code", "pending", bindingHash, time.Now().Add(5*time.Minute))
	}

	t.Run("missing session binding is rejected", func(t *testing.T) {
		svc, mock := build()
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT`)).WillReturnRows(savedRow(nil))
		_, oerr := svc.ContinueAuthorize(ctx, reqUUID.String(), "any-secret", 5, 1)
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_request", oerr.Code)
		assert.Contains(t, oerr.Description, "not bound")
	})

	t.Run("binding secret mismatch is rejected", func(t *testing.T) {
		svc, mock := build()
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT`)).WillReturnRows(savedRow(crypto.HashOAuthBindingToken("correct-secret")))
		_, oerr := svc.ContinueAuthorize(ctx, reqUUID.String(), "wrong-secret", 5, 1)
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_request", oerr.Code)
		assert.Contains(t, oerr.Description, "binding mismatch")
	})

	t.Run("invalid request_id is rejected before any lookup", func(t *testing.T) {
		svc, _ := build()
		_, oerr := svc.ContinueAuthorize(ctx, "not-a-uuid", "any-secret", 5, 1)
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_request", oerr.Code)
	})
}

func TestOAuthAuthorizeService_StartBroker(t *testing.T) {
	ctx := context.Background()
	req := validAuthorizeRequest()
	req.IdpHint = "google"

	// Resolver returns a provider with explicit endpoints.
	origResolver := testBroker.Providers
	testBroker.Providers = &mockBrokerProviderResolver{
		resolveFn: func(_ context.Context, idpHint string) (*BrokerProvider, error) {
			assert.Equal(t, "google", idpHint)
			return &BrokerProvider{
				AuthorizationEndpoint: "https://accounts.google.com/o/oauth2/v2/auth",
				ClientID:              "upstream-client",
				Scopes:                []string{"openid", "email"},
			}, nil
		},
	}
	t.Cleanup(func() { testBroker.Providers = origResolver })

	origHost := config.AppPublicHostname
	config.AppPublicHostname = "https://auth.id.app"
	t.Cleanup(func() { config.AppPublicHostname = origHost })

	t.Run("creates broker session and returns provider authorize URL", func(t *testing.T) {
		db, mock := newMockDB(t)
		// Enabled connection for the client + identity_provider preload.
		mock.ExpectQuery(`SELECT \* FROM "client_identity_providers" WHERE.*client_id = \$1.*enabled = \$2`).
			WithArgs(int64(10), true).
			WillReturnRows(sqlmock.NewRows([]string{
				"client_identity_provider_id", "client_identity_provider_uuid", "client_id", "tenant_id",
				"identity_provider_id", "is_default", "enabled", "display_order",
			}).AddRow(1, uuid.New(), 10, 1, 100, false, true, 0))
		mock.ExpectQuery(`SELECT \* FROM "identity_providers"`).
			WillReturnRows(sqlmock.NewRows([]string{
				"identity_provider_id", "identity_provider_uuid", "tenant_id", "name", "display_name",
				"provider", "provider_type", "identifier", "status", "is_default", "is_system",
			}).AddRow(100, uuid.New(), 1, "google", "Google", "google", "social", "google", shared.StatusActive, false, false))
		// Broker session INSERT — auto-transaction.
		mock.ExpectBegin()
		mock.ExpectQuery(`INSERT INTO "oauth_broker_sessions"`).
			WillReturnRows(sqlmock.NewRows([]string{"oauth_broker_session_id"}).AddRow(int64(1)))
		mock.ExpectCommit()

		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return activeClient(), nil }},
			&mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{}, &mockOAuthConsentGrantRepo{}, &mockOAuthConsentChallRepo{}, &mockAuthEventService{})

		result, oerr := svc.StartBroker(ctx, req)
		require.Nil(t, oerr)
		require.NotNil(t, result)
		assert.Contains(t, result.RedirectURI, "https://accounts.google.com/o/oauth2/v2/auth")
		assert.Contains(t, result.RedirectURI, "client_id=upstream-client")
		assert.Contains(t, result.RedirectURI, "scope=openid+email")
		assert.Contains(t, result.RedirectURI, "redirect_uri=https%3A%2F%2Fauth.id.app%2Fapi%2Fv1%2Foauth%2Fcallback%2Fgoogle")
		assert.Contains(t, result.RedirectURI, "code_challenge=")
		assert.Contains(t, result.RedirectURI, "code_challenge_method=S256")
		assert.Contains(t, result.RedirectURI, "state=")
		assert.Contains(t, result.RedirectURI, "nonce=")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	// expectSAMLConnection queues the client's SAML connection lookup and the
	// broker-session insert.
	expectSAMLConnection := func(mock sqlmock.Sqlmock) {
		mock.ExpectQuery(`SELECT \* FROM "client_identity_providers" WHERE.*client_id = \$1.*enabled = \$2`).
			WithArgs(int64(10), true).
			WillReturnRows(sqlmock.NewRows([]string{
				"client_identity_provider_id", "client_identity_provider_uuid", "client_id", "tenant_id",
				"identity_provider_id", "is_default", "enabled", "display_order",
			}).AddRow(1, uuid.New(), 10, 1, 100, false, true, 0))
		mock.ExpectQuery(`SELECT \* FROM "identity_providers"`).
			WillReturnRows(sqlmock.NewRows([]string{
				"identity_provider_id", "identity_provider_uuid", "tenant_id", "name", "display_name",
				"provider", "provider_type", "identifier", "status", "is_default", "is_system",
			}).AddRow(100, uuid.New(), 1, "okta", "Okta", "saml", "saml", "okta-saml", shared.StatusActive, false, false))
		mock.ExpectBegin()
		mock.ExpectQuery(`INSERT INTO "oauth_broker_sessions"`).
			WillReturnRows(sqlmock.NewRows([]string{"oauth_broker_session_id"}).AddRow(int64(1)))
		mock.ExpectCommit()
	}

	// IDP-017: a SAML connection is brokered like OIDC; the upstream leg is the
	// AuthnRequest, carrying the broker session's state.
	t.Run("a SAML connection starts an AuthnRequest bound to the broker session", func(t *testing.T) {
		db, mock := newMockDB(t)
		expectSAMLConnection(mock)
		var storedState string

		samlReq := req
		samlReq.IdpHint = "okta-saml"
		saml := &mockBrokerProviderResolver{
			resolveFn: func(context.Context, string) (*BrokerProvider, error) {
				t.Fatal("a SAML connection has no OAuth authorize endpoint to resolve")
				return nil, nil
			},
			samlFn: func(_ context.Context, idpHint, brokerState string) (string, error) {
				assert.Equal(t, "okta-saml", idpHint)
				storedState = brokerState
				return "https://okta.example.com/sso?SAMLRequest=abc&RelayState=signed", nil
			},
		}
		testBroker.Providers, testBroker.SAML = saml, saml
		t.Cleanup(func() { testBroker.SAML = nil })
		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return activeClient(), nil }},
			&mockClientURIRepo{}, &mockOAuthAuthCodeRepo{}, &mockOAuthConsentGrantRepo{}, &mockOAuthConsentChallRepo{}, &mockAuthEventService{})

		result, oerr := svc.StartBroker(ctx, samlReq)
		require.Nil(t, oerr)
		assert.Equal(t, "https://okta.example.com/sso?SAMLRequest=abc&RelayState=signed", result.RedirectURI)
		assert.NotEmpty(t, storedState, "the broker state rides in the RelayState")
		assert.NotEmpty(t, result.BrowserBinding)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	// A nil BrokerDeps field fails its step closed.
	t.Run("a SAML connection without a SAML requester fails closed", func(t *testing.T) {
		db, mock := newMockDB(t)
		expectSAMLConnection(mock)
		samlReq := req
		samlReq.IdpHint = "okta-saml"
		testBroker.SAML = nil
		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return activeClient(), nil }},
			&mockClientURIRepo{}, &mockOAuthAuthCodeRepo{}, &mockOAuthConsentGrantRepo{}, &mockOAuthConsentChallRepo{}, &mockAuthEventService{})

		result, oerr := svc.StartBroker(ctx, samlReq)
		assert.Nil(t, result)
		require.NotNil(t, oerr)
		assert.Equal(t, "failed to start the SAML sign-in", oerr.Description)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestOAuthAuthorizeService_HandleCallback(t *testing.T) {
	ctx := context.Background()
	origHost := config.AppPublicHostname
	config.AppPublicHostname = "https://auth.id.app"
	t.Cleanup(func() { config.AppPublicHostname = origHost })

	sessionRows := func() *sqlmock.Rows {
		return sqlmock.NewRows([]string{
			"oauth_broker_session_id", "oauth_broker_session_uuid", "tenant_id", "client_id",
			"identity_provider_id", "identity_provider_identifier", "app_redirect_uri", "app_state", "app_scope", "app_nonce",
			"app_code_challenge", "app_code_challenge_method", "idp_state", "idp_pkce_verifier",
			"idp_nonce", "expires_at", "consumed_at", "created_at",
		}).AddRow(
			int64(1), uuid.New(), int64(1), int64(10),
			int64(100), "google", "https://example.com/callback", "app-state", pq.StringArray{"openid", "profile"}, "app-nonce",
			strings.Repeat("A", 43), "S256", "state-1", "pkce-verifier",
			"idp-nonce", time.Now().Add(time.Minute), nil, time.Now(),
		)
	}

	t.Run("consumes session and issues downstream code", func(t *testing.T) {
		initTestJWTKeysService(t)
		db, mock := newMockDB(t)
		mock.ExpectQuery(`SELECT \* FROM "oauth_broker_sessions" WHERE idp_state = .*consumed_at IS NULL`).
			WillReturnRows(sessionRows())
		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE "oauth_broker_sessions" SET "consumed_at"=.*WHERE oauth_broker_session_id = .* AND consumed_at IS NULL`).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()

		federatedSessionUUID := uuid.New()
		origResolver := testBroker.Callbacks
		testBroker.Callbacks = &mockBrokerCallbackResolver{
			resolveFn: func(_ context.Context, idpID int64, code, pkceVerifier, nonce, redirectURI string, clientID int64, _ bool) (*BrokerResolvedUser, error) {
				assert.Equal(t, int64(100), idpID)
				assert.Equal(t, "provider-code", code)
				assert.Equal(t, "pkce-verifier", pkceVerifier)
				assert.Equal(t, "idp-nonce", nonce)
				assert.Equal(t, "https://auth.id.app/api/v1/oauth/callback/google", redirectURI)
				assert.Equal(t, int64(10), clientID)
				return &BrokerResolvedUser{UserID: 50, UserUUID: uuid.New(), IdentitySub: "internal-sub", SessionID: federatedSessionUUID.String()}, nil
			},
		}
		t.Cleanup(func() { testBroker.Callbacks = origResolver })

		identifier := "my-client"
		appClient := activeClient()
		appClient.Identifier = &identifier
		var createdCode *OAuthAuthorizationCode
		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{
				findByIDFn: func(id any, _ ...string) (*Client, error) {
					assert.Equal(t, int64(10), id)
					return appClient, nil
				},
			},
			&mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{
				createFn: func(code *OAuthAuthorizationCode) (*OAuthAuthorizationCode, error) {
					createdCode = code
					return code, nil
				},
			},
			&mockOAuthConsentGrantRepo{}, &mockOAuthConsentChallRepo{}, &mockAuthEventService{})

		redirectURL, accessToken, oerr := svc.HandleCallback(ctx, "google", "provider-code", "state-1")
		require.Nil(t, oerr)
		assert.Contains(t, redirectURL, "https://example.com/callback?code=")
		assert.Contains(t, redirectURL, "state=app-state")
		require.NotNil(t, createdCode)
		assert.Equal(t, int64(10), createdCode.ClientID)
		assert.Equal(t, int64(50), createdCode.UserID)
		assert.Equal(t, pq.StringArray{"openid", "profile"}, createdCode.Scope)
		assert.Equal(t, "S256", createdCode.CodeChallengeMethod)
		// The code must be bound to the federated session the broker created, so
		// tokens minted from it (at the downstream token exchange) carry a `sid`
		// and survive session validation.
		require.NotNil(t, createdCode.UserSessionUUID)
		assert.Equal(t, federatedSessionUUID, *createdCode.UserSessionUUID)
		// No SSO cookie token is minted at the broker callback anymore: it would
		// land on the issuer host the identity app never reads. The identity
		// session is established same-origin by the identity /callback page.
		assert.Empty(t, accessToken)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("third-party downstream client: SSO cookie binds to the hosted-login client", func(t *testing.T) {
		initTestJWTKeysService(t)
		db, mock := newMockDB(t)
		mock.ExpectQuery(`SELECT \* FROM "oauth_broker_sessions" WHERE idp_state = .*consumed_at IS NULL`).
			WillReturnRows(sessionRows())
		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE "oauth_broker_sessions" SET "consumed_at"=.*WHERE oauth_broker_session_id = .* AND consumed_at IS NULL`).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()

		federatedSessionUUID := uuid.New()
		origResolver := testBroker.Callbacks
		testBroker.Callbacks = &mockBrokerCallbackResolver{
			resolveFn: func(_ context.Context, _ int64, _, _, _, _ string, _ int64, _ bool) (*BrokerResolvedUser, error) {
				return &BrokerResolvedUser{UserID: 50, UserUUID: uuid.New(), IdentitySub: "cognito-sub", SessionID: federatedSessionUUID.String()}, nil
			},
		}
		t.Cleanup(func() { testBroker.Callbacks = origResolver })

		externalID := "external-app"
		externalClient := activeClient()
		externalClient.Identifier = &externalID
		var createdCode *OAuthAuthorizationCode

		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{
				findByIDFn: func(any, ...string) (*Client, error) { return externalClient, nil },
			},
			&mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{
				createFn: func(code *OAuthAuthorizationCode) (*OAuthAuthorizationCode, error) {
					createdCode = code
					return code, nil
				},
			},
			&mockOAuthConsentGrantRepo{}, &mockOAuthConsentChallRepo{}, &mockAuthEventService{})

		redirectURL, accessToken, oerr := svc.HandleCallback(ctx, "google", "provider-code", "state-1")
		require.Nil(t, oerr)
		assert.Contains(t, redirectURL, "https://example.com/callback?code=")
		// The downstream (third-party) client's code is bound to the federated
		// session so its tokens carry a sid...
		require.NotNil(t, createdCode)
		require.NotNil(t, createdCode.UserSessionUUID)
		assert.Equal(t, federatedSessionUUID, *createdCode.UserSessionUUID)
		// ...and no SSO token/cookie is minted at the callback (dead issuer-host
		// surface removed; the identity app logs in same-origin instead).
		assert.Empty(t, accessToken)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("already consumed during transaction rejects replay", func(t *testing.T) {
		db, mock := newMockDB(t)
		mock.ExpectQuery(`SELECT \* FROM "oauth_broker_sessions" WHERE idp_state = .*consumed_at IS NULL`).
			WillReturnRows(sessionRows())
		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE "oauth_broker_sessions" SET "consumed_at"=.*WHERE oauth_broker_session_id = .* AND consumed_at IS NULL`).
			WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectRollback()

		origResolver := testBroker.Callbacks
		testBroker.Callbacks = &mockBrokerCallbackResolver{}
		t.Cleanup(func() { testBroker.Callbacks = origResolver })

		identifier := "my-client"
		appClient := activeClient()
		appClient.Identifier = &identifier
		codeCreated := false
		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{findByIDFn: func(any, ...string) (*Client, error) { return appClient, nil }},
			&mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{createFn: func(code *OAuthAuthorizationCode) (*OAuthAuthorizationCode, error) {
				codeCreated = true
				return code, nil
			}},
			&mockOAuthConsentGrantRepo{}, &mockOAuthConsentChallRepo{}, &mockAuthEventService{})

		redirectURL, accessToken, oerr := svc.HandleCallback(ctx, "google", "provider-code", "state-1")
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_request", oerr.Code)
		assert.Empty(t, redirectURL)
		assert.Empty(t, accessToken)
		assert.False(t, codeCreated)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("rejects callback when provider path does not match the broker session", func(t *testing.T) {
		db, mock := newMockDB(t)
		mock.ExpectQuery(`SELECT \* FROM "oauth_broker_sessions" WHERE idp_state = .*consumed_at IS NULL`).
			WillReturnRows(sessionRows())

		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{}, &mockClientURIRepo{}, &mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{}, &mockOAuthConsentChallRepo{}, &mockAuthEventService{})

		redirectURL, accessToken, oerr := svc.HandleCallback(ctx, "github", "provider-code", "state-1")
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_request", oerr.Code)
		assert.Empty(t, redirectURL)
		assert.Empty(t, accessToken)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// ── TestOAuthAuthorizeService_Authorize ─────────────────────────────────────

func TestOAuthAuthorizeService_Authorize(t *testing.T) {
	ctx := context.Background()

	t.Run("issues code when consent not required", func(t *testing.T) {
		client := activeClient()
		db, _ := newMockDB(t)

		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
					return client, nil
				},
			},
			&mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{},
			&mockAuthEventService{},
		)

		result, oerr := svc.Authorize(ctx, validAuthorizeRequest(), 1, 1)
		require.Nil(t, oerr)
		require.NotNil(t, result)
		assert.Contains(t, result.RedirectURI, "code=")
		assert.Contains(t, result.RedirectURI, "state=state123")
		assert.Empty(t, result.ConsentChallenge)
	})

	// Tenant binding (SECURITY-CRITICAL): a client_id must belong to the tenant
	// context the user is acting in. Matching → ok; mismatch → hard reject with no
	// fallback to the system tenant.
	t.Run("tenant binding: matching client tenant and context is accepted", func(t *testing.T) {
		client := activeClient() // TenantID = 1
		db, _ := newMockDB(t)

		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
					return client, nil
				},
			},
			&mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{},
			&mockAuthEventService{},
		)

		result, oerr := svc.Authorize(ctx, validAuthorizeRequest(), 1, client.TenantID)
		require.Nil(t, oerr)
		require.NotNil(t, result)
		assert.Contains(t, result.RedirectURI, "code=")
	})

	t.Run("tenant binding: mismatched client tenant and context is rejected", func(t *testing.T) {
		client := activeClient() // TenantID = 1
		db, _ := newMockDB(t)

		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
					return client, nil
				},
			},
			&mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{},
			&mockAuthEventService{},
		)

		// Act as tenant 2 with a client that belongs to tenant 1 → cross-tenant.
		result, oerr := svc.Authorize(ctx, validAuthorizeRequest(), 1, 2)
		require.Nil(t, result)
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_request", oerr.Code)
	})

	t.Run("tenant binding: a seeded system client is not a valid public client_id", func(t *testing.T) {
		sysClient := activeClient()
		sysClient.IsSystem = true
		sysClient.Name = "internal-system" // not the allowed hosted-login client
		db, _ := newMockDB(t)

		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
					return sysClient, nil
				},
				findByIdentifierFn: func(_ string) (*Client, error) {
					return sysClient, nil
				},
			},
			&mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{},
			&mockAuthEventService{},
		)

		result, oerr := svc.Authorize(ctx, validAuthorizeRequest(), 1, sysClient.TenantID)
		require.Nil(t, result)
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_request", oerr.Code)
	})

	t.Run("returns consent challenge when consent required", func(t *testing.T) {
		client := activeClientWithConsent()
		db, _ := newMockDB(t)
		challengeUUID := uuid.New()

		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
					return client, nil
				},
			},
			&mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{
				findByUserAndClientFn: func(_, _ int64) (*OAuthConsentGrant, error) {
					return nil, nil // no existing grant
				},
			},
			&mockOAuthConsentChallRepo{
				createFn: func(c *OAuthConsentChallenge) (*OAuthConsentChallenge, error) {
					c.OAuthConsentChallengeUUID = challengeUUID
					return c, nil
				},
			},
			&mockAuthEventService{},
		)

		result, oerr := svc.Authorize(ctx, validAuthorizeRequest(), 1, 1)
		require.Nil(t, oerr)
		require.NotNil(t, result)
		assert.Equal(t, challengeUUID.String(), result.ConsentChallenge)
		assert.Empty(t, result.RedirectURI)
	})

	t.Run("prompt none returns consent_required instead of creating UI challenge", func(t *testing.T) {
		client := activeClientWithConsent()
		db, _ := newMockDB(t)
		challengeCreated := false

		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
					return client, nil
				},
			},
			&mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{
				findByUserAndClientFn: func(_, _ int64) (*OAuthConsentGrant, error) {
					return nil, nil
				},
			},
			&mockOAuthConsentChallRepo{
				createFn: func(c *OAuthConsentChallenge) (*OAuthConsentChallenge, error) {
					challengeCreated = true
					return c, nil
				},
			},
			&mockAuthEventService{},
		)

		req := validAuthorizeRequest()
		req.Prompt = "none"
		result, oerr := svc.Authorize(ctx, req, 1, 1)
		require.Nil(t, result)
		require.NotNil(t, oerr)
		assert.Equal(t, "consent_required", oerr.Code)
		assert.False(t, challengeCreated)
	})

	t.Run("skips consent when all scopes already granted", func(t *testing.T) {
		client := activeClientWithConsent()
		db, _ := newMockDB(t)

		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
					return client, nil
				},
			},
			&mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{
				findByUserAndClientFn: func(_, _ int64) (*OAuthConsentGrant, error) {
					return &OAuthConsentGrant{Scopes: parseScopeFields("openid profile email")}, nil
				},
			},
			&mockOAuthConsentChallRepo{},
			&mockAuthEventService{},
		)

		result, oerr := svc.Authorize(ctx, validAuthorizeRequest(), 1, 1)
		require.Nil(t, oerr)
		assert.Contains(t, result.RedirectURI, "code=")
	})

	t.Run("requires consent when new scope requested", func(t *testing.T) {
		client := activeClientWithConsent()
		db, _ := newMockDB(t)

		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
					return client, nil
				},
			},
			&mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{
				findByUserAndClientFn: func(_, _ int64) (*OAuthConsentGrant, error) {
					return &OAuthConsentGrant{Scopes: parseScopeFields("openid")}, nil // missing "profile"
				},
			},
			&mockOAuthConsentChallRepo{},
			&mockAuthEventService{},
		)

		result, oerr := svc.Authorize(ctx, validAuthorizeRequest(), 1, 1)
		require.Nil(t, oerr)
		assert.NotEmpty(t, result.ConsentChallenge)
	})

	t.Run("client not found", func(t *testing.T) {
		db, mock := newMockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT`)).WillReturnError(gorm.ErrRecordNotFound)

		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
					return nil, nil
				},
			},
			&mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{},
			&mockAuthEventService{},
		)

		_, oerr := svc.Authorize(ctx, validAuthorizeRequest(), 1, 1)
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_request", oerr.Code)
	})

	t.Run("client lookup error", func(t *testing.T) {
		db, _ := newMockDB(t)

		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
					return nil, errors.New("db error")
				},
			},
			&mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{},
			&mockAuthEventService{},
		)

		_, oerr := svc.Authorize(ctx, validAuthorizeRequest(), 1, 1)
		require.NotNil(t, oerr)
		assert.Equal(t, "server_error", oerr.Code)
	})

	t.Run("client inactive", func(t *testing.T) {
		db, _ := newMockDB(t)
		client := activeClient()
		client.Status = "inactive"

		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
					return client, nil
				},
			},
			&mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{},
			&mockAuthEventService{},
		)

		_, oerr := svc.Authorize(ctx, validAuthorizeRequest(), 1, 1)
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_request", oerr.Code)
	})

	t.Run("grant type not allowed", func(t *testing.T) {
		db, _ := newMockDB(t)
		client := activeClient()
		client.GrantTypes = pq.StringArray{GrantTypeClientCredentials}

		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
					return client, nil
				},
			},
			&mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{},
			&mockAuthEventService{},
		)

		_, oerr := svc.Authorize(ctx, validAuthorizeRequest(), 1, 1)
		require.NotNil(t, oerr)
		assert.Equal(t, "unauthorized_client", oerr.Code)
	})

	t.Run("response type not supported", func(t *testing.T) {
		db, _ := newMockDB(t)
		client := activeClient()
		client.ResponseTypes = pq.StringArray{}

		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
					return client, nil
				},
			},
			&mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{},
			&mockAuthEventService{},
		)

		_, oerr := svc.Authorize(ctx, validAuthorizeRequest(), 1, 1)
		require.NotNil(t, oerr)
		assert.Equal(t, "unsupported_response_type", oerr.Code)
	})

	t.Run("redirect URI not registered", func(t *testing.T) {
		db, _ := newMockDB(t)
		client := activeClient()
		client.ClientURIs = &[]ClientURI{
			{URI: "https://other.com/callback", Type: shared.ClientURITypeRedirect},
		}

		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
					return client, nil
				},
			},
			&mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{},
			&mockAuthEventService{},
		)

		_, oerr := svc.Authorize(ctx, validAuthorizeRequest(), 1, 1)
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_request", oerr.Code)
		assert.Contains(t, oerr.Description, "redirect_uri")
	})

	t.Run("no redirect URIs registered", func(t *testing.T) {
		db, _ := newMockDB(t)
		client := activeClient()
		client.ClientURIs = nil

		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
					return client, nil
				},
			},
			&mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{},
			&mockAuthEventService{},
		)

		_, oerr := svc.Authorize(ctx, validAuthorizeRequest(), 1, 1)
		require.NotNil(t, oerr)
		assert.Contains(t, oerr.Description, "no redirect URIs")
	})

	t.Run("consent check error", func(t *testing.T) {
		client := activeClientWithConsent()
		db, _ := newMockDB(t)

		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
					return client, nil
				},
			},
			&mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{
				findByUserAndClientFn: func(_, _ int64) (*OAuthConsentGrant, error) {
					return nil, errors.New("db error")
				},
			},
			&mockOAuthConsentChallRepo{},
			&mockAuthEventService{},
		)

		_, oerr := svc.Authorize(ctx, validAuthorizeRequest(), 1, 1)
		require.NotNil(t, oerr)
		assert.Equal(t, "server_error", oerr.Code)
	})

	t.Run("consent challenge creation error", func(t *testing.T) {
		client := activeClientWithConsent()
		db, _ := newMockDB(t)

		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
					return client, nil
				},
			},
			&mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{
				findByUserAndClientFn: func(_, _ int64) (*OAuthConsentGrant, error) {
					return nil, nil
				},
			},
			&mockOAuthConsentChallRepo{
				createFn: func(_ *OAuthConsentChallenge) (*OAuthConsentChallenge, error) {
					return nil, errors.New("create error")
				},
			},
			&mockAuthEventService{},
		)

		_, oerr := svc.Authorize(ctx, validAuthorizeRequest(), 1, 1)
		require.NotNil(t, oerr)
		assert.Equal(t, "server_error", oerr.Code)
	})

	t.Run("auth code creation error", func(t *testing.T) {
		client := activeClient()
		db, _ := newMockDB(t)

		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
					return client, nil
				},
			},
			&mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{
				createFn: func(_ *OAuthAuthorizationCode) (*OAuthAuthorizationCode, error) {
					return nil, errors.New("create error")
				},
			},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{},
			&mockAuthEventService{},
		)

		_, oerr := svc.Authorize(ctx, validAuthorizeRequest(), 1, 1)
		require.NotNil(t, oerr)
		assert.Equal(t, "server_error", oerr.Code)
	})

	t.Run("fallback lookup", func(t *testing.T) {
		db, _ := newMockDB(t)

		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
					return nil, nil
				},
				findByIdentifierFn: func(_ string) (*Client, error) {
					return nil, nil
				},
			},
			&mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{},
			&mockAuthEventService{},
		)

		_, oerr := svc.Authorize(ctx, validAuthorizeRequest(), 1, 1)
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_request", oerr.Code)
	})

	t.Run("fallback lookup db error", func(t *testing.T) {
		db, _ := newMockDB(t)

		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
					return nil, nil
				},
				findByIdentifierFn: func(_ string) (*Client, error) {
					return nil, errors.New("connection error")
				},
			},
			&mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{},
			&mockAuthEventService{},
		)

		_, oerr := svc.Authorize(ctx, validAuthorizeRequest(), 1, 1)
		require.NotNil(t, oerr)
		assert.Equal(t, "server_error", oerr.Code)
	})

	t.Run("non-console system client_id is rejected on public authorize", func(t *testing.T) {
		client := activeClient()
		client.Name = "some-system-client"
		client.IsSystem = true
		db, _ := newMockDB(t)

		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
					return client, nil
				},
			},
			&mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{},
			&mockAuthEventService{},
		)

		_, oerr := svc.Authorize(ctx, validAuthorizeRequest(), 1, 1)

		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_request", oerr.Code)
	})

	t.Run("auth-console system client_id is allowed on public authorize", func(t *testing.T) {
		client := activeClient()
		client.Name = shared.SystemClientNameAuthConsole
		client.IsSystem = true
		db, _ := newMockDB(t)

		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
					return client, nil
				},
			},
			&mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{},
			&mockAuthEventService{},
		)

		result, oerr := svc.Authorize(ctx, validAuthorizeRequest(), 1, 1)

		require.Nil(t, oerr)
		require.NotNil(t, result)
		assert.Contains(t, result.RedirectURI, "https://example.com/callback?code=")
	})

	t.Run("authorize without state or nonce", func(t *testing.T) {
		client := activeClient()
		db, _ := newMockDB(t)

		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
					return client, nil
				},
			},
			&mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{},
			&mockAuthEventService{},
		)

		req := validAuthorizeRequest()
		req.State = ""
		req.Nonce = ""
		// `state` is OPTIONAL (RFC 6749 §4.1.1) — PKCE is the CSRF defense
		// (RFC 9700 §2.1), so a conformant PKCE-only client that omits state
		// must get a code, and the redirect must not carry an empty state.
		result, oerr := svc.Authorize(ctx, req, 1, 1)
		require.Nil(t, oerr)
		require.NotNil(t, result)
		assert.Contains(t, result.RedirectURI, "code=")
		assert.NotContains(t, result.RedirectURI, "state=")
	})

	t.Run("consent challenge with state and nonce", func(t *testing.T) {
		client := activeClientWithConsent()
		db, _ := newMockDB(t)

		var capturedChallenge *OAuthConsentChallenge
		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
					return client, nil
				},
			},
			&mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{
				findByUserAndClientFn: func(_, _ int64) (*OAuthConsentGrant, error) {
					return nil, nil
				},
			},
			&mockOAuthConsentChallRepo{
				createFn: func(c *OAuthConsentChallenge) (*OAuthConsentChallenge, error) {
					capturedChallenge = c
					c.OAuthConsentChallengeUUID = uuid.New()
					return c, nil
				},
			},
			&mockAuthEventService{},
		)

		req := validAuthorizeRequest()
		req.State = "mystate"
		req.Nonce = "mynonce"
		_, oerr := svc.Authorize(ctx, req, 1, 1)
		require.Nil(t, oerr)
		require.NotNil(t, capturedChallenge)
		require.NotNil(t, capturedChallenge.State)
		assert.Equal(t, "mystate", *capturedChallenge.State)
		require.NotNil(t, capturedChallenge.Nonce)
		assert.Equal(t, "mynonce", *capturedChallenge.Nonce)
	})
}

// ── Request-host tenant binding (SECURITY-CRITICAL) ─────────────────────────

// stubAuthorizeTenantResolver is a function-field test double for TenantResolver.
type stubAuthorizeTenantResolver struct {
	fn       func(ctx context.Context, name string) (int64, bool, error)
	systemFn func(ctx context.Context) (int64, error)
}

func (s stubAuthorizeTenantResolver) ResolveTenantIDByName(ctx context.Context, name string) (int64, bool, error) {
	if s.fn != nil {
		return s.fn(ctx, name)
	}
	return 0, false, nil
}

func (s stubAuthorizeTenantResolver) ResolveSystemTenantID(ctx context.Context) (int64, error) {
	if s.systemFn != nil {
		return s.systemFn(ctx)
	}
	return 0, nil
}

// testAuthorizeTenantResolver is the resolver newOAuthAuthorizeSvc injects.
var testAuthorizeTenantResolver TenantResolver

// withAuthorizeTenantResolver makes every authorize service the test builds
// afterwards use r. oauth tests do not run in parallel.
func withAuthorizeTenantResolver(t *testing.T, r TenantResolver) {
	t.Helper()
	prev := testAuthorizeTenantResolver
	testAuthorizeTenantResolver = r
	t.Cleanup(func() { testAuthorizeTenantResolver = prev })
}

// ctxWithRequestTenantSlug returns a context carrying a resolved request tenant
// with the given subdomain slug, as RequestTenantMiddleware would set it.
func ctxWithRequestTenantSlug(slug string) context.Context {
	return middleware.WithRequestTenant(context.Background(), middleware.RequestTenant{
		Surface: shared.FrontendSurfaceIdentity,
		Slug:    slug,
		OK:      true,
	})
}

// ctxWithRequestTenantSystem returns a context carrying a resolved request tenant
// for the bare system host (empty slug, IsSystem true), as
// RequestTenantMiddleware would set it.
func ctxWithRequestTenantSystem() context.Context {
	return middleware.WithRequestTenant(context.Background(), middleware.RequestTenant{
		Surface:  shared.FrontendSurfaceIdentity,
		IsSystem: true,
		OK:       true,
	})
}

// TestOAuthAuthorizeService_RequestHostTenantBinding exercises the STRICT
// enforcement that an authorize client_id belongs to the tenant identified by
// the REQUEST's own host, resolved server-side — not from a passed tenant_id.
func TestOAuthAuthorizeService_RequestHostTenantBinding(t *testing.T) {
	build := func(client *Client) OAuthAuthorizeService {
		db, _ := newMockDB(t)
		return newOAuthAuthorizeSvc(db,
			&mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return client, nil },
			},
			&mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{},
			&mockAuthEventService{},
		)
	}

	// (a) request host = tenant acme + client of acme + an acme session → accepted.
	t.Run("request host acme with acme client is accepted", func(t *testing.T) {
		const acmeTenantID int64 = 42
		withAuthorizeTenantResolver(t, stubAuthorizeTenantResolver{
			fn: func(_ context.Context, name string) (int64, bool, error) {
				assert.Equal(t, "acme", name)
				return acmeTenantID, false, nil
			},
		})
		client := activeClient()
		client.TenantID = acmeTenantID

		result, oerr := build(client).Authorize(ctxWithRequestTenantSlug("acme"), validAuthorizeRequest(), 1, acmeTenantID)
		require.Nil(t, oerr)
		require.NotNil(t, result)
		assert.Contains(t, result.RedirectURI, "code=")
	})

	// MTN-017: the host names acme and the client is acme's, but the session is
	// another tenant's (a forged host, or a replayed cookie). Both checks apply,
	// so it is refused before any code is minted.
	t.Run("matching host with another tenant's session is refused", func(t *testing.T) {
		const acmeTenantID int64 = 42
		withAuthorizeTenantResolver(t, stubAuthorizeTenantResolver{
			fn: func(_ context.Context, _ string) (int64, bool, error) { return acmeTenantID, false, nil },
		})
		client := activeClient()
		client.TenantID = acmeTenantID

		result, oerr := build(client).Authorize(ctxWithRequestTenantSlug("acme"), validAuthorizeRequest(), 1, 999)
		require.Nil(t, result)
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_request", oerr.Code)
	})

	// (b) request host = acme + client of another tenant → HARD reject. This is the
	// exact hole: the session tenant and the client agree (both tenant 1), so the
	// legacy session check would PASS — but the browser is on acme, so it must be
	// rejected with NO fallback to system.
	t.Run("request host acme with cross-tenant client is hard rejected", func(t *testing.T) {
		const acmeTenantID int64 = 42
		withAuthorizeTenantResolver(t, stubAuthorizeTenantResolver{
			fn: func(_ context.Context, _ string) (int64, bool, error) { return acmeTenantID, false, nil },
		})
		client := activeClient() // TenantID = 1 (system / other tenant)

		result, oerr := build(client).Authorize(ctxWithRequestTenantSlug("acme"), validAuthorizeRequest(), 1, 1)
		require.Nil(t, result)
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_request", oerr.Code)
		// OAU-015: say it is a host/tenant mismatch, not a mistyped client_id.
		assert.Equal(t, clientNotForThisHost, oerr.Description)
	})

	// (b') the same hole at the PRE-AUTH PrepareAuthorize path — a cross-tenant
	// client must be rejected BEFORE any login page is shown.
	t.Run("PrepareAuthorize rejects cross-tenant client before login page", func(t *testing.T) {
		const acmeTenantID int64 = 42
		withAuthorizeTenantResolver(t, stubAuthorizeTenantResolver{
			fn: func(_ context.Context, _ string) (int64, bool, error) { return acmeTenantID, false, nil },
		})
		client := activeClient() // TenantID = 1

		oerr := build(client).PrepareAuthorize(ctxWithRequestTenantSlug("acme"), validAuthorizeRequest())
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_request", oerr.Code)
		assert.Equal(t, clientNotForThisHost, oerr.Description)
	})

	t.Run("PrepareAuthorize accepts a matching-tenant client", func(t *testing.T) {
		const acmeTenantID int64 = 42
		withAuthorizeTenantResolver(t, stubAuthorizeTenantResolver{
			fn: func(_ context.Context, _ string) (int64, bool, error) { return acmeTenantID, false, nil },
		})
		client := activeClient()
		client.TenantID = acmeTenantID

		oerr := build(client).PrepareAuthorize(ctxWithRequestTenantSlug("acme"), validAuthorizeRequest())
		assert.Nil(t, oerr)
	})

	// (c) unresolvable request host + valid session → the existing session-tenant
	// binding still applies (no weakening).
	t.Run("unresolvable host falls back to session binding: mismatch rejected", func(t *testing.T) {
		withAuthorizeTenantResolver(t, stubAuthorizeTenantResolver{
			fn: func(_ context.Context, _ string) (int64, bool, error) {
				t.Fatalf("resolver must not be consulted when the request host is unresolvable")
				return 0, false, nil
			},
		})
		client := activeClient() // TenantID = 1

		// No request tenant in context → falls back to session check; session
		// tenant 2 != client tenant 1 → rejected exactly as before.
		result, oerr := build(client).Authorize(context.Background(), validAuthorizeRequest(), 1, 2)
		require.Nil(t, result)
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_request", oerr.Code)
	})

	t.Run("unresolvable host falls back to session binding: match accepted", func(t *testing.T) {
		withAuthorizeTenantResolver(t, stubAuthorizeTenantResolver{})
		client := activeClient() // TenantID = 1

		result, oerr := build(client).Authorize(context.Background(), validAuthorizeRequest(), 1, 1)
		require.Nil(t, oerr)
		require.NotNil(t, result)
		assert.Contains(t, result.RedirectURI, "code=")
	})

	// A wired request-tenant slug that does not resolve (unknown tenant) falls
	// back to the session binding rather than failing open.
	t.Run("unknown request-tenant slug falls back to session binding", func(t *testing.T) {
		withAuthorizeTenantResolver(t, stubAuthorizeTenantResolver{
			fn: func(_ context.Context, _ string) (int64, bool, error) { return 0, false, nil },
		})
		client := activeClient() // TenantID = 1

		// Session tenant matches the client → accepted via fallback.
		result, oerr := build(client).Authorize(ctxWithRequestTenantSlug("ghost"), validAuthorizeRequest(), 1, 1)
		require.Nil(t, oerr)
		require.NotNil(t, result)
		assert.Contains(t, result.RedirectURI, "code=")
	})

	// (a) system client on the bare system host → accepted. The system host binds
	// strictly to the system tenant's ID (resolved via ResolveSystemTenantID), and
	// the client belongs to it.
	t.Run("system host with system-tenant client is accepted", func(t *testing.T) {
		const systemTenantID int64 = 1
		resolverCalled := false
		withAuthorizeTenantResolver(t, stubAuthorizeTenantResolver{
			fn: func(_ context.Context, _ string) (int64, bool, error) {
				t.Fatalf("ResolveTenantIDByName must not be called on the bare system host")
				return 0, false, nil
			},
			systemFn: func(_ context.Context) (int64, error) {
				resolverCalled = true
				return systemTenantID, nil
			},
		})
		client := activeClient() // TenantID = 1 = system tenant

		result, oerr := build(client).Authorize(ctxWithRequestTenantSystem(), validAuthorizeRequest(), 1, systemTenantID)
		require.Nil(t, oerr)
		require.NotNil(t, result)
		assert.Contains(t, result.RedirectURI, "code=")
		assert.True(t, resolverCalled, "system-tenant resolver must be consulted on the bare system host")

		// MTN-017: a regular tenant's session on the system host is refused too.
		result, oerr = build(client).Authorize(ctxWithRequestTenantSystem(), validAuthorizeRequest(), 1, 999)
		require.Nil(t, result)
		require.NotNil(t, oerr)
	})

	// (b) a regular tenant's client on the bare system host → HARD reject. This is
	// the reverse hole: the session tenant and client agree (both tenant 42), so
	// the legacy session check would PASS — but the browser is on the system host,
	// so it must be rejected with NO fallback.
	t.Run("system host with regular-tenant client is hard rejected", func(t *testing.T) {
		const systemTenantID int64 = 1
		withAuthorizeTenantResolver(t, stubAuthorizeTenantResolver{
			systemFn: func(_ context.Context) (int64, error) { return systemTenantID, nil },
		})
		client := activeClient()
		client.TenantID = 42 // regular tenant, not the system tenant

		result, oerr := build(client).Authorize(ctxWithRequestTenantSystem(), validAuthorizeRequest(), 1, 42)
		require.Nil(t, result)
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_request", oerr.Code)
	})

	// PrepareAuthorize enforces the system-host binding before any login page too.
	t.Run("PrepareAuthorize rejects regular-tenant client on the system host", func(t *testing.T) {
		const systemTenantID int64 = 1
		withAuthorizeTenantResolver(t, stubAuthorizeTenantResolver{
			systemFn: func(_ context.Context) (int64, error) { return systemTenantID, nil },
		})
		client := activeClient()
		client.TenantID = 42

		oerr := build(client).PrepareAuthorize(ctxWithRequestTenantSystem(), validAuthorizeRequest())
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_request", oerr.Code)
	})
}

// ── TestOAuthAuthorizeService_GetConsentChallenge ───────────────────────────

func TestOAuthAuthorizeService_GetConsentChallenge(t *testing.T) {
	ctx := context.Background()
	challengeUUID := uuid.New()
	clientUUID := uuid.New()

	t.Run("success", func(t *testing.T) {
		db, _ := newMockDB(t)
		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{}, &mockClientURIRepo{}, &mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{
				findChallengeByUUIDFn: func(_ uuid.UUID) (*OAuthConsentChallenge, error) {
					return &OAuthConsentChallenge{
						OAuthConsentChallengeUUID: challengeUUID,
						UserID:                    1,
						Scope:                     parseScopeFields("openid profile"),
						RedirectURI:               "https://example.com/callback",
						ExpiresAt:                 time.Now().Add(5 * time.Minute),
						Client: &Client{
							ClientUUID:  clientUUID,
							DisplayName: "Test App",
						},
					}, nil
				},
			},
			&mockAuthEventService{},
		)

		result, err := svc.GetConsentChallenge(ctx, challengeUUID, 1)
		require.NoError(t, err)
		assert.Equal(t, challengeUUID.String(), result.ChallengeID)
		assert.Equal(t, "Test App", result.ClientName)
		assert.Equal(t, clientUUID.String(), result.ClientUUID)
		assert.Equal(t, []string{"openid", "profile"}, result.Scopes)
	})

	// UIX-109: consent shows the client's identity from its own branding and
	// domain, never the tenant's fallback branding.
	t.Run("client identity from its own branding", func(t *testing.T) {
		db, mock := newMockDB(t)
		brandingID := int64(7)
		domain := "shop.example.com"
		mock.ExpectQuery(`SELECT .* FROM "branding" WHERE branding_id = \$1 AND tenant_id = \$2`).
			WithArgs(brandingID, int64(3), 1).
			WillReturnRows(sqlmock.NewRows([]string{"logo_url", "privacy_policy_url", "terms_of_service_url"}).
				AddRow("https://shop.example.com/logo.png", "https://shop.example.com/privacy", "https://shop.example.com/terms"))
		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{}, &mockClientURIRepo{}, &mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{
				findChallengeByUUIDFn: func(_ uuid.UUID) (*OAuthConsentChallenge, error) {
					return &OAuthConsentChallenge{
						OAuthConsentChallengeUUID: challengeUUID,
						UserID:                    1,
						Scope:                     parseScopeFields("openid"),
						RedirectURI:               "https://shop.example.com/callback",
						ExpiresAt:                 time.Now().Add(5 * time.Minute),
						Client:                    &Client{ClientUUID: clientUUID, TenantID: 3, DisplayName: "Shop", Domain: &domain, BrandingID: &brandingID},
					}, nil
				},
			},
			&mockAuthEventService{},
		)

		result, err := svc.GetConsentChallenge(ctx, challengeUUID, 1)
		require.NoError(t, err)
		assert.Equal(t, "https://shop.example.com/logo.png", result.ClientLogoURL)
		assert.Equal(t, "https://shop.example.com", result.ClientURI)
		assert.Equal(t, "https://shop.example.com/privacy", result.PolicyURI)
		assert.Equal(t, "https://shop.example.com/terms", result.TOSURI)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	// UIX-386: the logo an operator set on the application goes before the one of
	// its theme; what an application registered about itself does not.
	for via, want := range map[string]string{
		"console": "https://shop.example.com/own.png",
		"dcr":     "https://shop.example.com/theme.png",
	} {
		t.Run("the application's own logo and its theme's, registered via "+via, func(t *testing.T) {
			db, mock := newMockDB(t)
			brandingID, own := int64(7), "https://shop.example.com/own.png"
			mock.ExpectQuery(`SELECT .* FROM "branding" WHERE branding_id = \$1 AND tenant_id = \$2`).
				WithArgs(brandingID, int64(3), 1).
				WillReturnRows(sqlmock.NewRows([]string{"logo_url"}).AddRow("https://shop.example.com/theme.png"))
			svc := newOAuthAuthorizeSvc(db,
				&mockClientRepo{}, &mockClientURIRepo{}, &mockOAuthAuthCodeRepo{},
				&mockOAuthConsentGrantRepo{},
				&mockOAuthConsentChallRepo{
					findChallengeByUUIDFn: func(_ uuid.UUID) (*OAuthConsentChallenge, error) {
						return &OAuthConsentChallenge{
							OAuthConsentChallengeUUID: challengeUUID,
							UserID:                    1,
							ExpiresAt:                 time.Now().Add(5 * time.Minute),
							Client: &Client{ClientUUID: clientUUID, TenantID: 3, DisplayName: "Shop", BrandingID: &brandingID,
								LogoURI: &own, RegisteredVia: via},
						}, nil
					},
				},
				&mockAuthEventService{},
			)

			result, err := svc.GetConsentChallenge(ctx, challengeUUID, 1)
			require.NoError(t, err)
			assert.Equal(t, want, result.ClientLogoURL)
		})
	}

	t.Run("no branding of its own shows none", func(t *testing.T) {
		db, mock := newMockDB(t)
		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{}, &mockClientURIRepo{}, &mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{
				findChallengeByUUIDFn: func(_ uuid.UUID) (*OAuthConsentChallenge, error) {
					return &OAuthConsentChallenge{
						OAuthConsentChallengeUUID: challengeUUID,
						UserID:                    1,
						ExpiresAt:                 time.Now().Add(5 * time.Minute),
						Client:                    &Client{ClientUUID: clientUUID, TenantID: 3, DisplayName: "Shop"},
					}, nil
				},
			},
			&mockAuthEventService{},
		)

		result, err := svc.GetConsentChallenge(ctx, challengeUUID, 1)
		require.NoError(t, err)
		assert.Empty(t, result.ClientLogoURL)
		assert.Empty(t, result.ClientURI)
		assert.Empty(t, result.PolicyURI)
		assert.Empty(t, result.TOSURI)
		require.NoError(t, mock.ExpectationsWereMet(), "no tenant branding lookup")
	})

	// UIX-109: a DCR client's registered logo/policy/terms fill the consent
	// screen, and the requested API is named by its display name.
	t.Run("DCR metadata and the API display name", func(t *testing.T) {
		db, mock := newMockDB(t)
		audience := "https://api.shop.example.com"
		mock.ExpectQuery(`SELECT \* FROM "apis" WHERE \(tenant_id = \$1 AND identifier = \$2\) AND "apis"."deleted_at" IS NULL LIMIT \$3`).
			WithArgs(int64(3), audience, 1).
			WillReturnRows(sqlmock.NewRows([]string{"api_id", "name", "display_name"}).AddRow(int64(9), "orders", "Orders API"))
		logo, policy, tos := "https://shop.example.com/logo.png", "https://shop.example.com/privacy", "https://shop.example.com/terms"
		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{}, &mockClientURIRepo{}, &mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{
				findChallengeByUUIDFn: func(_ uuid.UUID) (*OAuthConsentChallenge, error) {
					return &OAuthConsentChallenge{
						OAuthConsentChallengeUUID: challengeUUID,
						UserID:                    1,
						TenantID:                  3,
						Audience:                  &audience,
						ExpiresAt:                 time.Now().Add(5 * time.Minute),
						Client:                    &Client{ClientUUID: clientUUID, TenantID: 3, DisplayName: "Shop", LogoURI: &logo, PolicyURI: &policy, TOSURI: &tos},
					}, nil
				},
			},
			&mockAuthEventService{},
		)

		result, err := svc.GetConsentChallenge(ctx, challengeUUID, 1)
		require.NoError(t, err)
		assert.Equal(t, logo, result.ClientLogoURL)
		assert.Equal(t, policy, result.PolicyURI)
		assert.Equal(t, tos, result.TOSURI)
		assert.Equal(t, audience, result.Audience)
		assert.Equal(t, "Orders API", result.AudienceName)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("nil client", func(t *testing.T) {
		db, _ := newMockDB(t)
		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{}, &mockClientURIRepo{}, &mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{
				findChallengeByUUIDFn: func(_ uuid.UUID) (*OAuthConsentChallenge, error) {
					return &OAuthConsentChallenge{
						OAuthConsentChallengeUUID: challengeUUID,
						UserID:                    1,
						Scope:                     parseScopeFields("openid"),
						RedirectURI:               "https://example.com/callback",
						ExpiresAt:                 time.Now().Add(5 * time.Minute),
					}, nil
				},
			},
			&mockAuthEventService{},
		)

		result, err := svc.GetConsentChallenge(ctx, challengeUUID, 1)
		require.NoError(t, err)
		assert.Empty(t, result.ClientName)
		assert.Empty(t, result.ClientUUID)
	})

	t.Run("not found", func(t *testing.T) {
		db, _ := newMockDB(t)
		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{}, &mockClientURIRepo{}, &mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{
				findChallengeByUUIDFn: func(_ uuid.UUID) (*OAuthConsentChallenge, error) {
					return nil, nil
				},
			},
			&mockAuthEventService{},
		)

		_, err := svc.GetConsentChallenge(ctx, uuid.New(), 1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "consent challenge not found")
	})

	t.Run("user mismatch", func(t *testing.T) {
		db, _ := newMockDB(t)
		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{}, &mockClientURIRepo{}, &mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{
				findChallengeByUUIDFn: func(_ uuid.UUID) (*OAuthConsentChallenge, error) {
					return &OAuthConsentChallenge{
						UserID:    999,
						ExpiresAt: time.Now().Add(5 * time.Minute),
					}, nil
				},
			},
			&mockAuthEventService{},
		)

		_, err := svc.GetConsentChallenge(ctx, uuid.New(), 1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "does not belong")
	})

	t.Run("expired", func(t *testing.T) {
		db, _ := newMockDB(t)
		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{}, &mockClientURIRepo{}, &mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{
				findChallengeByUUIDFn: func(_ uuid.UUID) (*OAuthConsentChallenge, error) {
					return &OAuthConsentChallenge{
						UserID:    1,
						ExpiresAt: time.Now().Add(-1 * time.Minute),
					}, nil
				},
			},
			&mockAuthEventService{},
		)

		_, err := svc.GetConsentChallenge(ctx, uuid.New(), 1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "expired")
	})

	t.Run("repo error", func(t *testing.T) {
		db, _ := newMockDB(t)
		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{}, &mockClientURIRepo{}, &mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{
				findChallengeByUUIDFn: func(_ uuid.UUID) (*OAuthConsentChallenge, error) {
					return nil, errors.New("db error")
				},
			},
			&mockAuthEventService{},
		)

		_, err := svc.GetConsentChallenge(ctx, uuid.New(), 1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to retrieve")
	})
}

// ── TestOAuthAuthorizeService_HandleConsent ──────────────────────────────────

func TestOAuthAuthorizeService_HandleConsent(t *testing.T) {
	ctx := context.Background()
	challengeUUID := uuid.New()

	validDecision := func(approved bool) OAuthConsentDecisionDTO {
		return OAuthConsentDecisionDTO{
			ChallengeID: challengeUUID.String(),
			Approved:    approved,
		}
	}

	t.Run("approved — issues code", func(t *testing.T) {
		state := "mystate"
		db, mock := newMockDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()

		svc := newOAuthAuthorizeSvc(db,
			consentClientRepo(), &mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{
				findChallengeByUUIDFn: func(_ uuid.UUID) (*OAuthConsentChallenge, error) {
					return &OAuthConsentChallenge{
						OAuthConsentChallengeUUID: challengeUUID,
						ClientID:                  10,
						UserID:                    1,
						TenantID:                  100,
						RedirectURI:               "https://example.com/callback",
						Scope:                     parseScopeFields("openid profile"),
						CodeChallenge:             strings.Repeat("A", 43),
						CodeChallengeMethod:       "S256",
						State:                     &state,
						ExpiresAt:                 time.Now().Add(5 * time.Minute),
					}, nil
				},
			},
			&mockAuthEventService{},
		)

		result, oerr := svc.HandleConsent(ctx, validDecision(true), 1)
		require.Nil(t, oerr)
		require.NotNil(t, result)
		assert.Contains(t, result.RedirectURI, "code=")
		assert.Contains(t, result.RedirectURI, "state=mystate")
	})

	t.Run("approved — GenerateRandomString error in transaction", func(t *testing.T) {
		db, mock := newMockDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()

		orig := crypto.GenerateRandomString
		defer func() { crypto.GenerateRandomString = orig }()
		crypto.GenerateRandomString = func(int) (string, error) { return "", errors.New("rand failure") }

		svc := newOAuthAuthorizeSvc(db,
			consentClientRepo(), &mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{
				findChallengeByUUIDFn: func(_ uuid.UUID) (*OAuthConsentChallenge, error) {
					return &OAuthConsentChallenge{
						OAuthConsentChallengeUUID: challengeUUID,
						ClientID:                  10,
						UserID:                    1,
						TenantID:                  100,
						RedirectURI:               "https://example.com/callback",
						ExpiresAt:                 time.Now().Add(5 * time.Minute),
					}, nil
				},
			},
			&mockAuthEventService{},
		)

		_, oerr := svc.HandleConsent(ctx, validDecision(true), 1)
		require.NotNil(t, oerr)
		assert.Equal(t, "server_error", oerr.Code)
	})

	t.Run("denied — returns error redirect", func(t *testing.T) {
		state := "mystate"
		db, _ := newMockDB(t)

		svc := newOAuthAuthorizeSvc(db,
			consentClientRepo(), &mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{
				findChallengeByUUIDFn: func(_ uuid.UUID) (*OAuthConsentChallenge, error) {
					return &OAuthConsentChallenge{
						OAuthConsentChallengeUUID: challengeUUID,
						ClientID:                  10,
						UserID:                    1,
						TenantID:                  100,
						RedirectURI:               "https://example.com/callback",
						State:                     &state,
						ExpiresAt:                 time.Now().Add(5 * time.Minute),
					}, nil
				},
			},
			&mockAuthEventService{},
		)

		result, oerr := svc.HandleConsent(ctx, validDecision(false), 1)
		// Denial is not an OAuth error — it returns a redirect with error param
		require.Nil(t, oerr)
		require.NotNil(t, result)
		assert.Contains(t, result.RedirectURI, "error=access_denied")
		assert.Contains(t, result.RedirectURI, "state=mystate")
	})

	t.Run("challenge not found", func(t *testing.T) {
		db, _ := newMockDB(t)

		svc := newOAuthAuthorizeSvc(db,
			consentClientRepo(), &mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{
				findChallengeByUUIDFn: func(_ uuid.UUID) (*OAuthConsentChallenge, error) {
					return nil, nil
				},
			},
			&mockAuthEventService{},
		)

		_, oerr := svc.HandleConsent(ctx, validDecision(true), 1)
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_request", oerr.Code)
	})

	t.Run("challenge expired", func(t *testing.T) {
		db, _ := newMockDB(t)

		svc := newOAuthAuthorizeSvc(db,
			consentClientRepo(), &mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{
				findChallengeByUUIDFn: func(_ uuid.UUID) (*OAuthConsentChallenge, error) {
					return &OAuthConsentChallenge{
						OAuthConsentChallengeUUID: challengeUUID,
						UserID:                    1,
						ExpiresAt:                 time.Now().Add(-1 * time.Minute),
					}, nil
				},
			},
			&mockAuthEventService{},
		)

		_, oerr := svc.HandleConsent(ctx, validDecision(true), 1)
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_request", oerr.Code)
	})

	t.Run("challenge user mismatch", func(t *testing.T) {
		db, _ := newMockDB(t)

		svc := newOAuthAuthorizeSvc(db,
			consentClientRepo(), &mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{
				findChallengeByUUIDFn: func(_ uuid.UUID) (*OAuthConsentChallenge, error) {
					return &OAuthConsentChallenge{
						OAuthConsentChallengeUUID: challengeUUID,
						UserID:                    999,
						ExpiresAt:                 time.Now().Add(5 * time.Minute),
					}, nil
				},
			},
			&mockAuthEventService{},
		)

		_, oerr := svc.HandleConsent(ctx, validDecision(true), 1)
		require.NotNil(t, oerr)
		assert.Equal(t, "access_denied", oerr.Code)
	})

	t.Run("challenge lookup error", func(t *testing.T) {
		db, _ := newMockDB(t)

		svc := newOAuthAuthorizeSvc(db,
			consentClientRepo(), &mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{
				findChallengeByUUIDFn: func(_ uuid.UUID) (*OAuthConsentChallenge, error) {
					return nil, errors.New("db error")
				},
			},
			&mockAuthEventService{},
		)

		_, oerr := svc.HandleConsent(ctx, validDecision(true), 1)
		require.NotNil(t, oerr)
		assert.Equal(t, "server_error", oerr.Code)
	})

	t.Run("transaction error on approve", func(t *testing.T) {
		db, mock := newMockDB(t)
		mock.ExpectBegin().WillReturnError(errors.New("tx error"))

		svc := newOAuthAuthorizeSvc(db,
			consentClientRepo(), &mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{
				findChallengeByUUIDFn: func(_ uuid.UUID) (*OAuthConsentChallenge, error) {
					return &OAuthConsentChallenge{
						OAuthConsentChallengeUUID: challengeUUID,
						ClientID:                  10,
						UserID:                    1,
						TenantID:                  100,
						RedirectURI:               "https://example.com/callback",
						ExpiresAt:                 time.Now().Add(5 * time.Minute),
					}, nil
				},
			},
			&mockAuthEventService{},
		)

		_, oerr := svc.HandleConsent(ctx, validDecision(true), 1)
		require.NotNil(t, oerr)
		assert.Equal(t, "server_error", oerr.Code)
	})

	t.Run("denied with nil state", func(t *testing.T) {
		db, _ := newMockDB(t)

		svc := newOAuthAuthorizeSvc(db,
			consentClientRepo(), &mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{
				findChallengeByUUIDFn: func(_ uuid.UUID) (*OAuthConsentChallenge, error) {
					return &OAuthConsentChallenge{
						OAuthConsentChallengeUUID: challengeUUID,
						ClientID:                  10,
						UserID:                    1,
						TenantID:                  100,
						RedirectURI:               "https://example.com/callback",
						ExpiresAt:                 time.Now().Add(5 * time.Minute),
					}, nil
				},
			},
			&mockAuthEventService{},
		)

		result, oerr := svc.HandleConsent(ctx, validDecision(false), 1)
		require.Nil(t, oerr)
		assert.Contains(t, result.RedirectURI, "error=access_denied")
		assert.NotContains(t, result.RedirectURI, "state=")
	})

	t.Run("denied with delete error still returns redirect", func(t *testing.T) {
		db, _ := newMockDB(t)

		svc := newOAuthAuthorizeSvc(db,
			consentClientRepo(), &mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{
				findChallengeByUUIDFn: func(_ uuid.UUID) (*OAuthConsentChallenge, error) {
					return &OAuthConsentChallenge{
						OAuthConsentChallengeUUID: challengeUUID,
						ClientID:                  10,
						UserID:                    1,
						TenantID:                  100,
						RedirectURI:               "https://example.com/callback",
						ExpiresAt:                 time.Now().Add(5 * time.Minute),
					}, nil
				},
				deleteChallengeByUUIDFn: func(_ uuid.UUID) error {
					return errors.New("delete failed")
				},
			},
			&mockAuthEventService{},
		)

		result, oerr := svc.HandleConsent(ctx, validDecision(false), 1)
		require.Nil(t, oerr)
		assert.Contains(t, result.RedirectURI, "error=access_denied")
	})

	t.Run("upsert error in transaction", func(t *testing.T) {
		db, mock := newMockDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()

		svc := newOAuthAuthorizeSvc(db,
			consentClientRepo(), &mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{
				upsertFn: func(_ *OAuthConsentGrant) (*OAuthConsentGrant, error) {
					return nil, errors.New("upsert error")
				},
			},
			&mockOAuthConsentChallRepo{
				findChallengeByUUIDFn: func(_ uuid.UUID) (*OAuthConsentChallenge, error) {
					return &OAuthConsentChallenge{
						OAuthConsentChallengeUUID: challengeUUID,
						ClientID:                  10,
						UserID:                    1,
						TenantID:                  100,
						RedirectURI:               "https://example.com/callback",
						ExpiresAt:                 time.Now().Add(5 * time.Minute),
					}, nil
				},
			},
			&mockAuthEventService{},
		)

		_, oerr := svc.HandleConsent(ctx, validDecision(true), 1)
		require.NotNil(t, oerr)
		assert.Equal(t, "server_error", oerr.Code)
	})

	t.Run("auth code create error in transaction", func(t *testing.T) {
		db, mock := newMockDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()

		svc := newOAuthAuthorizeSvc(db,
			consentClientRepo(), &mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{
				createFn: func(_ *OAuthAuthorizationCode) (*OAuthAuthorizationCode, error) {
					return nil, errors.New("create error")
				},
			},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{
				findChallengeByUUIDFn: func(_ uuid.UUID) (*OAuthConsentChallenge, error) {
					return &OAuthConsentChallenge{
						OAuthConsentChallengeUUID: challengeUUID,
						ClientID:                  10,
						UserID:                    1,
						TenantID:                  100,
						RedirectURI:               "https://example.com/callback",
						ExpiresAt:                 time.Now().Add(5 * time.Minute),
					}, nil
				},
			},
			&mockAuthEventService{},
		)

		_, oerr := svc.HandleConsent(ctx, validDecision(true), 1)
		require.NotNil(t, oerr)
		assert.Equal(t, "server_error", oerr.Code)
	})
}

// ── TestBuildAuthCodeRedirect ───────────────────────────────────────────────

func TestBuildAuthCodeRedirect(t *testing.T) {
	t.Run("simple URI", func(t *testing.T) {
		u := buildAuthCodeRedirect("https://example.com/callback", "CODE123", "STATE")
		assert.Equal(t, "https://example.com/callback?code=CODE123&iss=https%3A%2F%2Fauth.example.com&state=STATE", u)
	})

	t.Run("URI with existing query params", func(t *testing.T) {
		// Parameter ORDER changed when this moved to url.Values, which encodes
		// keys sorted. The registered URI's own parameters are still preserved,
		// which is the part the test is about.
		u := buildAuthCodeRedirect("https://example.com/callback?foo=bar", "CODE123", "STATE")
		assert.Equal(t, "https://example.com/callback?code=CODE123&foo=bar&iss=https%3A%2F%2Fauth.example.com&state=STATE", u)
	})

	t.Run("no state", func(t *testing.T) {
		u := buildAuthCodeRedirect("https://example.com/callback", "CODE123", "")
		assert.Equal(t, "https://example.com/callback?code=CODE123&iss=https%3A%2F%2Fauth.example.com", u)
	})

	// state is client-controlled and reaches this function already URL-decoded,
	// so raw concatenation let it re-partition the callback query.
	t.Run("state cannot inject extra query parameters", func(t *testing.T) {
		u := buildAuthCodeRedirect("https://example.com/callback", "CODE123", "x&code=attacker")
		parsed, err := url.Parse(u)
		require.NoError(t, err)
		assert.Equal(t, []string{"CODE123"}, parsed.Query()["code"],
			"the injected code must not appear as a second code parameter")
		assert.Equal(t, "x&code=attacker", parsed.Query().Get("state"))
	})

	t.Run("state cannot truncate the query into a fragment", func(t *testing.T) {
		u := buildAuthCodeRedirect("https://example.com/callback", "CODE123", "x#frag")
		parsed, err := url.Parse(u)
		require.NoError(t, err)
		assert.Empty(t, parsed.Fragment)
		assert.Equal(t, "x#frag", parsed.Query().Get("state"))
		assert.Equal(t, "CODE123", parsed.Query().Get("code"))
	})
}

// ── TestSplitScopes ─────────────────────────────────────────────────────────

func TestSplitScopes(t *testing.T) {
	t.Run("multiple scopes", func(t *testing.T) {
		assert.Equal(t, []string{"openid", "profile", "email"}, splitScopes("openid profile email"))
	})

	t.Run("single scope", func(t *testing.T) {
		assert.Equal(t, []string{"openid"}, splitScopes("openid"))
	})

	t.Run("empty string", func(t *testing.T) {
		assert.Nil(t, splitScopes(""))
	})

	t.Run("extra whitespace", func(t *testing.T) {
		assert.Equal(t, []string{"a", "b"}, splitScopes("  a   b  "))
	})
}

// ── TestOAuthAuthorizeService_findClientByIdentifier ────────────────────────

// ── TestOAuthAuthorizeService_validateRedirectURI ────────────────────────────

func TestOAuthAuthorizeService_validateRedirectURI(t *testing.T) {
	t.Run("dangerous scheme", func(t *testing.T) {
		svc := &oauthAuthorizeService{}
		client := &Client{}
		oerr := svc.validateRedirectURI(client, "javascript:alert(1)")
		require.NotNil(t, oerr)
		assert.Contains(t, oerr.Description, "forbidden scheme")
	})
}

// ── TestOAuthAuthorizeService_Authorize_Additional ──────────────────────────

func TestOAuthAuthorizeService_Authorize_Additional(t *testing.T) {
	ctx := context.Background()

	t.Run("scope not allowed", func(t *testing.T) {
		client := activeClient()
		client.AllowedScopes = pq.StringArray{"openid"}
		db, _ := newMockDB(t)

		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
					return client, nil
				},
			},
			&mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{},
			&mockAuthEventService{},
		)

		req := validAuthorizeRequest()
		req.Scope = "openid admin"
		_, oerr := svc.Authorize(ctx, req, 1, 1)
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_scope", oerr.Code)
	})

	t.Run("id_token response_type with nonce", func(t *testing.T) {
		client := activeClient()
		client.ResponseTypes = pq.StringArray{"code id_token"}
		db, _ := newMockDB(t)

		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
					return client, nil
				},
			},
			&mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{},
			&mockAuthEventService{},
		)

		req := validAuthorizeRequest()
		req.ResponseType = "code id_token"
		req.Nonce = "nonce123"
		result, oerr := svc.Authorize(ctx, req, 1, 1)
		require.Nil(t, oerr)
		require.NotNil(t, result)
		assert.Contains(t, result.RedirectURI, "code=")
	})

	t.Run("id_token response_type without nonce", func(t *testing.T) {
		client := activeClient()
		client.ResponseTypes = pq.StringArray{"code id_token"}
		db, _ := newMockDB(t)

		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
					return client, nil
				},
			},
			&mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{},
			&mockAuthEventService{},
		)

		req := validAuthorizeRequest()
		req.ResponseType = "code id_token"
		req.Nonce = ""
		_, oerr := svc.Authorize(ctx, req, 1, 1)
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_request", oerr.Code)
		assert.Contains(t, oerr.Description, "nonce")
	})

	t.Run("issueAuthorizationCode with empty nonce", func(t *testing.T) {
		client := activeClient()
		db, _ := newMockDB(t)

		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
					return client, nil
				},
			},
			&mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{},
			&mockAuthEventService{},
		)

		req := validAuthorizeRequest()
		req.Nonce = ""
		result, oerr := svc.Authorize(ctx, req, 1, 1)
		require.Nil(t, oerr)
		require.NotNil(t, result)
		assert.Contains(t, result.RedirectURI, "code=")
	})

	t.Run("issueAuthorizationCode GenerateRandomString error", func(t *testing.T) {
		client := activeClient()
		db, _ := newMockDB(t)

		orig := crypto.GenerateRandomString
		defer func() { crypto.GenerateRandomString = orig }()
		crypto.GenerateRandomString = func(int) (string, error) { return "", errors.New("rand failure") }

		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
					return client, nil
				},
			},
			&mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{},
			&mockAuthEventService{},
		)

		_, oerr := svc.Authorize(ctx, validAuthorizeRequest(), 1, 1)
		require.NotNil(t, oerr)
		assert.Equal(t, "server_error", oerr.Code)
	})
}

// ── TestOAuthAuthorizeService_HandleConsent_Additional ──────────────────────

func TestOAuthAuthorizeService_HandleConsent_Additional(t *testing.T) {
	ctx := context.Background()
	challengeUUID := uuid.New()

	t.Run("approved with nil state", func(t *testing.T) {
		db, mock := newMockDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()

		svc := newOAuthAuthorizeSvc(db,
			consentClientRepo(), &mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{
				findChallengeByUUIDFn: func(_ uuid.UUID) (*OAuthConsentChallenge, error) {
					return &OAuthConsentChallenge{
						OAuthConsentChallengeUUID: challengeUUID,
						ClientID:                  10,
						UserID:                    1,
						TenantID:                  100,
						RedirectURI:               "https://example.com/callback",
						Scope:                     parseScopeFields("openid profile"),
						CodeChallenge:             strings.Repeat("A", 43),
						CodeChallengeMethod:       "S256",
						ExpiresAt:                 time.Now().Add(5 * time.Minute),
					}, nil
				},
			},
			&mockAuthEventService{},
		)

		decision := OAuthConsentDecisionDTO{
			ChallengeID: challengeUUID.String(),
			Approved:    true,
		}
		result, oerr := svc.HandleConsent(ctx, decision, 1)
		require.Nil(t, oerr)
		require.NotNil(t, result)
		assert.Contains(t, result.RedirectURI, "code=")
		assert.NotContains(t, result.RedirectURI, "state=")
	})
}
