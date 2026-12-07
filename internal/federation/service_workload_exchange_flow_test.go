package federation

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	oidclib "github.com/coreos/go-oidc/v3/oidc"
	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// fakeWIFRepo serves FindActiveByIssuer; any other repository call panics.
type fakeWIFRepo struct {
	WorkloadIdentityFederationRepository
	feds []WorkloadIdentityFederation
}

func (f fakeWIFRepo) FindActiveByIssuer(context.Context, string) ([]WorkloadIdentityFederation, error) {
	return f.feds, nil
}

// workloadIssuer is a minimal OIDC issuer: a JWKS endpoint and a signing key.
// Discovery is stubbed through wifNewProvider, so only the JWKS is fetched.
func workloadIssuer(t *testing.T) (issuer string, sign func(claims jwtlib.MapClaims) string) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "alg": "RS256", "use": "sig", "kid": "k1",
			"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
		}}})
	}))
	t.Cleanup(srv.Close)

	orig := wifNewProvider
	t.Cleanup(func() { wifNewProvider = orig })
	wifNewProvider = func(ctx context.Context, iss string) (*oidclib.Provider, error) {
		return (&oidclib.ProviderConfig{IssuerURL: iss, JWKSURL: srv.URL, Algorithms: []string{"RS256"}}).NewProvider(ctx), nil
	}

	return srv.URL, func(claims jwtlib.MapClaims) string {
		tok := jwtlib.NewWithClaims(jwtlib.SigningMethodRS256, claims)
		tok.Header["kid"] = "k1"
		s, err := tok.SignedString(key)
		require.NoError(t, err)
		return s
	}
}

// TST-004 cases 1 and 7 (M40): ExchangeWorkloadToken end to end. The token's
// tenant comes from the federation, so a federation that maps to another
// tenant's client must be refused before anything is minted.
func TestExchangeWorkloadToken_ClientTenantMustMatchFederation(t *testing.T) {
	issuer, sign := workloadIssuer(t)
	tenantUUID := uuid.New()
	ctx := withTenantRefResolver(t, map[int64]uuid.UUID{1: tenantUUID})

	minted := 0
	stubMint := func(context.Context, jwt.AccessTokenRequest) (string, error) {
		minted++
		return "minted-token", nil
	}
	minter := &mockAccessTokenMinter{mintFn: stubMint}

	subjectToken := sign(jwtlib.MapClaims{
		"iss": issuer, "aud": "https://auth.example.com",
		"sub": "repo:my-org/my-repo:ref:refs/heads/main",
		"iat": time.Now().Unix(), "exp": time.Now().Add(5 * time.Minute).Unix(),
	})
	fed := WorkloadIdentityFederation{
		WorkloadIdentityFederationID: 1, WorkloadIdentityFederationUUID: uuid.New(),
		TenantID: 1, ClientID: 11, IssuerURL: issuer, Audience: "https://auth.example.com",
		SubjectClaim: "sub", SubjectPattern: "repo:my-org/my-repo:*",
	}

	var audiences ClientAudienceVerifier = allowAudience{}
	selfAudience := ""
	exchange := func(t *testing.T, clientTenant int64) (*WorkloadExchangeResult, string) {
		t.Helper()
		sqlDB, mock, err := sqlmock.New()
		require.NoError(t, err)
		db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
		require.NoError(t, err)
		mock.ExpectQuery(`SELECT .* FROM "clients"`).WillReturnRows(
			sqlmock.NewRows([]string{"client_id", "client_uuid", "tenant_id", "name", "identifier", "status"}).
				AddRow(11, uuid.New(), clientTenant, "ci", "ci-client", "active"))

		svc := newTestWIFService(t, WorkloadIdentityFederationDeps{DB: db, Repo: fakeWIFRepo{feds: []WorkloadIdentityFederation{fed}}, Audiences: audiences, Minter: minter})
		res, oerr := svc.ExchangeWorkloadToken(ctx, WorkloadExchangeInput{SubjectToken: subjectToken, Audience: selfAudience})
		if oerr != nil {
			return res, oerr.Code + ": " + oerr.Description
		}
		return res, ""
	}

	t.Run("control: the federation's own tenant's client is issued a token", func(t *testing.T) {
		minted = 0
		res, desc := exchange(t, 1)
		require.Empty(t, desc)
		require.NotNil(t, res)
		assert.Equal(t, "minted-token", res.AccessToken)
		assert.Equal(t, 1, minted)
	})

	// ARC-022: the claims a real workload token carries.
	t.Run("control: the minted token's claims", func(t *testing.T) {
		initWIFTestKeys(t, "https://auth.example.com")
		minter.mintFn = nil
		t.Cleanup(func() { minter.mintFn = stubMint })

		res, desc := exchange(t, 1)
		require.Empty(t, desc)
		require.NotNil(t, res)
		claims, err := jwt.ValidateAccessTokenWithContext(context.Background(), res.AccessToken)
		require.NoError(t, err)
		assert.Equal(t, "https://auth.example.com", claims["iss"])
		assert.Equal(t, "https://auth.example.com", claims["aud"])
		assert.Equal(t, "ci-client", claims["sub"])
		assert.Equal(t, "ci-client", claims["client_id"])
		assert.Equal(t, "wif:"+fed.WorkloadIdentityFederationUUID.String(), claims["provider_id"])
		assert.Equal(t, tenantUUID.String(), claims["tenant_id"])
		assert.Equal(t, "service", claims["sub_type"])
	})

	// IAM-004: the audience is re-verified at mint time, so an API unlinked from
	// the client (or disabled) after the federation was saved stops this path.
	t.Run("an audience no longer linked to the client is invalid_target and nothing is minted", func(t *testing.T) {
		minted = 0
		audiences = &stubAudienceVerifier{tenantID: 1, clientID: 11, target: "https://other-api.example.com"}
		t.Cleanup(func() { audiences = allowAudience{} })
		res, desc := exchange(t, 1)
		assert.Nil(t, res)
		assert.Contains(t, desc, "invalid_target")
		assert.Zero(t, minted)
	})

	// ECO-042: aud = the client's own id is minted without an API link (no API
	// is named), and a token for it is what auth's gRPC and PDP accept.
	t.Run("the self audience skips the API link and mints aud = client_id", func(t *testing.T) {
		initWIFTestKeys(t, "https://auth.example.com")
		minter.mintFn = nil
		t.Cleanup(func() { minter.mintFn = stubMint })
		verifier := &stubAudienceVerifier{tenantID: 1, clientID: 11, target: "https://nothing-is-linked.example.com"}
		audiences = verifier
		t.Cleanup(func() { audiences = allowAudience{} })
		selfAudience = "ci-client"
		t.Cleanup(func() { selfAudience = "" })

		res, desc := exchange(t, 1)
		require.Empty(t, desc)
		require.NotNil(t, res)
		claims, err := jwt.ValidateAccessTokenWithContext(context.Background(), res.AccessToken)
		require.NoError(t, err)
		assert.Equal(t, "ci-client", claims["aud"])
		assert.Equal(t, "ci-client", claims["client_id"], "aud == client_id: the gRPC and PDP audience rule")
		assert.Zero(t, verifier.calls, "the self audience is no API link to verify")
	})

	t.Run("another client's id as audience is invalid_target and nothing is minted", func(t *testing.T) {
		minted = 0
		selfAudience = "someone-else"
		t.Cleanup(func() { selfAudience = "" })
		res, desc := exchange(t, 1)
		assert.Nil(t, res)
		assert.Contains(t, desc, "invalid_target")
		assert.Zero(t, minted)
	})

	t.Run("a client in another tenant is refused and nothing is minted", func(t *testing.T) {
		minted = 0
		res, desc := exchange(t, 2)
		assert.Nil(t, res)
		assert.Contains(t, desc, "does not belong to this federation's tenant")
		assert.Zero(t, minted)
	})
}

// allowAudience accepts every issued audience; the tenant check under test runs
// before audience verification (IAM-004), which has its own tests.
type allowAudience struct{}

func (allowAudience) VerifyClientAudience(context.Context, int64, int64, string) error { return nil }

// IAM-017: tenant 2 registers a rule overlapping tenant 1's. Without a tenant
// signal the exchange is refused as ambiguous; naming tenant 1's client_id
// considers only that client's federations, so tenant 2's rule is ignored.
func TestExchangeWorkloadToken_ClientIDSelectsTheTenant(t *testing.T) {
	issuer, sign := workloadIssuer(t)
	ctx := withTenantRefResolver(t, map[int64]uuid.UUID{1: uuid.New(), 2: uuid.New()})

	minter := &mockAccessTokenMinter{mintFn: func(context.Context, jwt.AccessTokenRequest) (string, error) {
		return "minted-token", nil
	}}

	subjectToken := sign(jwtlib.MapClaims{
		"iss": issuer, "aud": "https://auth.example.com",
		"sub": "repo:victim-org/app:ref:refs/heads/main",
		"iat": time.Now().Unix(), "exp": time.Now().Add(5 * time.Minute).Unix(),
	})
	feds := []WorkloadIdentityFederation{
		{WorkloadIdentityFederationID: 1, WorkloadIdentityFederationUUID: uuid.New(), TenantID: 1, ClientID: 11,
			IssuerURL: issuer, Audience: "https://auth.example.com", SubjectClaim: "sub", SubjectPattern: "repo:victim-org/app:*"},
		{WorkloadIdentityFederationID: 2, WorkloadIdentityFederationUUID: uuid.New(), TenantID: 2, ClientID: 22,
			IssuerURL: issuer, Audience: "https://auth.example.com", SubjectClaim: "sub", SubjectPattern: "repo:victim-org/*"},
	}
	exchange := func(t *testing.T, clientID string, queries int) (*WorkloadExchangeResult, string) {
		t.Helper()
		sqlDB, mock, err := sqlmock.New()
		require.NoError(t, err)
		db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
		require.NoError(t, err)
		for i := 0; i < queries; i++ {
			mock.ExpectQuery(`SELECT .* FROM "clients"`).WillReturnRows(
				sqlmock.NewRows([]string{"client_id", "client_uuid", "tenant_id", "name", "identifier", "status"}).
					AddRow(11, uuid.New(), 1, "ci", "victim-ci", "active"))
		}
		svc := newTestWIFService(t, WorkloadIdentityFederationDeps{DB: db, Repo: fakeWIFRepo{feds: feds}, Audiences: allowAudience{}, Minter: minter})
		res, oerr := svc.ExchangeWorkloadToken(ctx, WorkloadExchangeInput{ClientID: clientID, SubjectToken: subjectToken})
		if oerr != nil {
			return res, oerr.Description
		}
		return res, ""
	}

	t.Run("no client_id: ambiguous across tenants, refused", func(t *testing.T) {
		res, desc := exchange(t, "", 0)
		assert.Nil(t, res)
		assert.Contains(t, desc, "more than one tenant")
	})

	t.Run("client_id names tenant 1: the other tenant's rule is ignored", func(t *testing.T) {
		res, desc := exchange(t, "victim-ci", 2)
		require.Empty(t, desc)
		require.NotNil(t, res)
		assert.Equal(t, "minted-token", res.AccessToken)
	})
}
