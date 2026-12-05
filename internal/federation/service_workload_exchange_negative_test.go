package federation

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
)

// TST-004 cases 2, 4, 5, 7 and 8 on the same end-to-end fixture as case 1: a
// real JWKS, go-oidc verification, federation matching and the client read.
// Every refusal must happen before anything is minted.
func TestExchangeWorkloadToken_Refusals(t *testing.T) {
	issuer, sign := workloadIssuer(t)
	ctx := withTenantRefResolver(t, map[int64]uuid.UUID{1: uuid.New()})
	const aud = "https://auth.example.com"
	fed := WorkloadIdentityFederation{
		WorkloadIdentityFederationID: 1, WorkloadIdentityFederationUUID: uuid.New(),
		TenantID: 1, ClientID: 11, IssuerURL: issuer, Audience: aud,
		SubjectClaim: "sub", SubjectPattern: "repo:my-org/my-repo:*", AllowedScopes: pq.StringArray{"deploy"},
	}
	claims := func(mut func(jwtlib.MapClaims)) jwtlib.MapClaims {
		c := jwtlib.MapClaims{
			"iss": issuer, "aud": aud, "sub": "repo:my-org/my-repo:ref:refs/heads/main",
			"iat": time.Now().Unix(), "exp": time.Now().Add(5 * time.Minute).Unix(),
		}
		if mut != nil {
			mut(c)
		}
		return c
	}

	type clientRow struct {
		status string
		exists bool
	}
	run := func(t *testing.T, token, scope string, row *clientRow) string {
		t.Helper()
		sqlDB, mock, err := sqlmock.New()
		require.NoError(t, err)
		db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
		require.NoError(t, err)
		if row != nil {
			rows := sqlmock.NewRows([]string{"client_id", "client_uuid", "tenant_id", "name", "identifier", "status", "allowed_scopes"})
			if row.exists {
				rows.AddRow(11, uuid.New(), 1, "ci", "ci-client", row.status, "{deploy}")
			}
			mock.ExpectQuery(`SELECT .* FROM "clients"`).WillReturnRows(rows)
		}
		minted := 0
		minter := &mockAccessTokenMinter{mintFn: func(context.Context, jwt.AccessTokenRequest) (string, error) {
			minted++
			return "minted", nil
		}}
		svc := newTestWIFService(t, WorkloadIdentityFederationDeps{DB: db, Repo: fakeWIFRepo{feds: []WorkloadIdentityFederation{fed}}, Audiences: allowAudience{}, Minter: minter})
		res, oerr := svc.ExchangeWorkloadToken(ctx, WorkloadExchangeInput{SubjectToken: token, Scope: scope})
		require.NotNil(t, oerr, "expected a refusal")
		assert.Nil(t, res)
		assert.Zero(t, minted, "nothing is minted on a refusal")
		return oerr.Code + ": " + oerr.Description
	}

	t.Run("signed by a key the issuer does not publish (case 2)", func(t *testing.T) {
		other, err := rsa.GenerateKey(rand.Reader, 2048)
		require.NoError(t, err)
		tok := jwtlib.NewWithClaims(jwtlib.SigningMethodRS256, claims(nil))
		tok.Header["kid"] = "k1" // the published kid, the attacker's key
		s, err := tok.SignedString(other)
		require.NoError(t, err)
		assert.Contains(t, run(t, s, "", nil), "signature or claims are invalid")
	})

	t.Run("audience no federation trusts (case 4)", func(t *testing.T) {
		desc := run(t, sign(claims(func(c jwtlib.MapClaims) { c["aud"] = "https://someone-else.example" })), "", nil)
		assert.Contains(t, desc, "no workload identity federation matches")
	})

	t.Run("expired beyond the skew (case 5)", func(t *testing.T) {
		desc := run(t, sign(claims(func(c jwtlib.MapClaims) {
			c["iat"] = time.Now().Add(-2 * time.Hour).Unix()
			c["exp"] = time.Now().Add(-time.Hour).Unix()
		})), "", nil)
		assert.Contains(t, desc, "signature or claims are invalid")
	})

	t.Run("alg none (case 5)", func(t *testing.T) {
		s, err := jwtlib.NewWithClaims(jwtlib.SigningMethodNone, claims(nil)).SignedString(jwtlib.UnsafeAllowNoneSignatureType)
		require.NoError(t, err)
		assert.Contains(t, run(t, s, "", nil), "signature or claims are invalid")
	})

	t.Run("HS256 keyed with a public JWKS value (case 5)", func(t *testing.T) {
		tok := jwtlib.NewWithClaims(jwtlib.SigningMethodHS256, claims(nil))
		tok.Header["kid"] = "k1"
		s, err := tok.SignedString([]byte(base64.RawURLEncoding.EncodeToString([]byte("AQAB"))))
		require.NoError(t, err)
		assert.Contains(t, run(t, s, "", nil), "signature or claims are invalid")
	})

	t.Run("mapped client deactivated (case 7)", func(t *testing.T) {
		assert.Contains(t, run(t, sign(claims(nil)), "", &clientRow{status: "inactive", exists: true}), "not active")
	})

	t.Run("mapped client deleted (case 7)", func(t *testing.T) {
		assert.Contains(t, run(t, sign(claims(nil)), "", &clientRow{exists: false}), "no longer exists")
	})

	t.Run("scope beyond the federation and client allow-lists (case 8)", func(t *testing.T) {
		desc := run(t, sign(claims(nil)), "deploy admin", &clientRow{status: "active", exists: true})
		assert.Contains(t, desc, "invalid_scope")
	})
}
