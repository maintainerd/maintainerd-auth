package oauth

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// OAU-017: only the token endpoint read client_assertion, and PAR checked a
// secret only when one was stored, so a confidential client with no secret
// hash pushed requests unauthenticated.

func TestPARPush_ConfidentialClientWithoutCredentialIsRefused(t *testing.T) {
	db, mock := newMockDB(t)
	mock.MatchExpectationsInOrder(false)
	rows := sqlmock.NewRows([]string{
		"client_id", "client_uuid", "tenant_id", "name", "client_type", "identifier", "secret_hash", "status",
		"token_endpoint_auth_method", "grant_types", "response_types",
	}).AddRow(10, uuid.New(), 1, "web", "regular", "my-client", nil, "active",
		TokenAuthMethodPrivateKeyJWT, pq.StringArray{GrantTypeAuthorizationCode}, pq.StringArray{ResponseTypeCode})
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT`)).WillReturnRows(rows)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT`)).WillReturnRows(sqlmock.NewRows(nil))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT`)).WillReturnRows(sqlmock.NewRows(nil))

	svc := newOAuthPARSvc(db, &mockClientURIRepo{}, &mockOAuthPARRepo{}, &mockAuthEventService{})
	_, oerr := svc.Push(context.Background(), OAuthPARRequestDTO{
		ResponseType: "code", RedirectURI: "https://app.example.com/cb", Scope: "openid",
		CodeChallenge: "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM", CodeChallengeMethod: "S256",
	}, OAuthClientCredentials{ClientID: "my-client"})
	require.NotNil(t, oerr)
	assert.Equal(t, "invalid_client", oerr.Code)
}

func TestRevoke_PassesClientAssertion(t *testing.T) {
	var got OAuthClientCredentials
	h := NewOAuthTokenHandler(&mockOAuthTokenService{revokeFn: func(_ context.Context, _ OAuthRevokeRequestDTO, c OAuthClientCredentials) *apperror.OAuthError {
		got = c
		return nil
	}}, nil)
	r := formReq(t, "/oauth/revoke", url.Values{
		"token": {"t"}, "client_id": {"my-client"},
		"client_assertion_type": {"urn:ietf:params:oauth:client-assertion-type:jwt-bearer"},
		"client_assertion":      {"signed.jwt.here"},
	})
	h.Revoke(httptest.NewRecorder(), r)
	assert.Equal(t, "signed.jwt.here", got.ClientAssertion)
}

func TestClientCredentials_OneMethodPerRequest(t *testing.T) {
	r := formReq(t, "/oauth/token", url.Values{"client_assertion": {"signed.jwt.here"}})
	r.Header.Set("Authorization", basicAuth("my-client", "secret"))
	creds := extractOAuthClientCredentials(r, "", "")
	assert.True(t, creds.MultipleMethods)

	_, oerr := verifyClientCredentials(context.Background(), testAssertionReplay, &Client{TokenEndpointAuthMethod: TokenAuthMethodPrivateKeyJWT}, creds)
	require.NotNil(t, oerr)
	assert.Equal(t, "invalid_request", oerr.Code)
}

// OAU-024: RFC 6749 §2.3.1 form-urlencodes client_id and secret before Basic.
func TestParseBasicAuth_FormURLDecodes(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/oauth/token", nil)
	r.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("my%3Aclient:p%40ss+w%25rd")))
	id, secret, ok := parseBasicAuth(r)
	require.True(t, ok)
	assert.Equal(t, "my:client", id)
	assert.Equal(t, "p@ss w%rd", secret)
}

// ECO-004: with a client assertion, client_id is optional (RFC 7521 section
// 4.2); the client is the assertion's sub, verified afterwards with its keys.
func TestClientCredentials_ClientIDFromAssertionSubject(t *testing.T) {
	assertion, err := jwtlib.NewWithClaims(jwtlib.SigningMethodHS256, jwtlib.MapClaims{"iss": "my-client", "sub": "my-client"}).SignedString([]byte("k"))
	require.NoError(t, err)
	form := url.Values{
		"client_assertion_type": {"urn:ietf:params:oauth:client-assertion-type:jwt-bearer"},
		"client_assertion":      {assertion},
	}

	creds := extractOAuthClientCredentials(formReq(t, "/oauth/token", form), "", "")
	assert.Equal(t, "my-client", creds.ClientID)

	creds = extractOAuthClientCredentials(formReq(t, "/oauth/token", form), "explicit", "")
	assert.Equal(t, "explicit", creds.ClientID, "an explicit client_id is kept; the assertion must then match it")
}
