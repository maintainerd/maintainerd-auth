package federation

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
)

// TestExchangeWorkloadToken_LookAlikeDiscovery (TST-004 case 3): the token
// names a registered issuer, but the discovery document served at that URL
// declares another issuer (an attacker-hosted look-alike). The real go-oidc
// discovery refuses it, so no key from that document is ever trusted and
// nothing is minted.
func TestExchangeWorkloadToken_LookAlikeDiscovery(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	var jwksFetched atomic.Int32
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/.well-known/openid-configuration" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"issuer": "https://lookalike.example", "jwks_uri": srv.URL + "/jwks",
				"id_token_signing_alg_values_supported": []string{"RS256"},
			})
			return
		}
		jwksFetched.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{}})
	}))
	defer srv.Close()
	// Real discovery (wifNewProvider is not stubbed), over a client that trusts
	// the test server; the SSRF dialer is covered by its own tests.
	orig := federationHTTPClientFactory
	federationHTTPClientFactory = srv.Client
	t.Cleanup(func() { federationHTTPClientFactory = orig })
	ctx := withTenantRefResolver(t, map[int64]uuid.UUID{1: uuid.New()})

	const aud = "https://auth.example.com"
	fed := WorkloadIdentityFederation{
		WorkloadIdentityFederationID: 1, WorkloadIdentityFederationUUID: uuid.New(),
		TenantID: 1, ClientID: 11, IssuerURL: srv.URL, Audience: aud, SubjectClaim: "sub", SubjectPattern: "repo:my-org/my-repo:*",
	}
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	minted := 0
	minter := &mockAccessTokenMinter{mintFn: func(context.Context, jwt.AccessTokenRequest) (string, error) { minted++; return "minted", nil }}
	svc := newTestWIFService(t, WorkloadIdentityFederationDeps{DB: db, Repo: fakeWIFRepo{feds: []WorkloadIdentityFederation{fed}}, Audiences: allowAudience{}, Minter: minter})

	tok := jwtlib.NewWithClaims(jwtlib.SigningMethodRS256, jwtlib.MapClaims{
		"iss": srv.URL, "aud": aud, "sub": "repo:my-org/my-repo:ref:refs/heads/main",
		"iat": time.Now().Unix(), "exp": time.Now().Add(5 * time.Minute).Unix(),
	})
	tok.Header["kid"] = "k1"
	raw, err := tok.SignedString(key)
	require.NoError(t, err)

	res, oerr := svc.ExchangeWorkloadToken(ctx, WorkloadExchangeInput{SubjectToken: raw})
	require.NotNil(t, oerr)
	assert.Nil(t, res)
	assert.Equal(t, "invalid_grant", oerr.Code, oerr.Description)
	assert.Equal(t, "the token issuer could not be verified", oerr.Description, "refused at discovery, not later")
	assert.Zero(t, minted)
	assert.Zero(t, jwksFetched.Load(), "the look-alike document's keys are never fetched")
	assert.NoError(t, mock.ExpectationsWereMet())
}
