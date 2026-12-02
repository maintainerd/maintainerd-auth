package oauth

import (
	"context"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// OAU-018: PAR uses the same redirect matcher as /authorize, so a native app's
// ephemeral loopback port (RFC 8252 §7.3) is accepted.
func TestValidateClientRedirectURI_LoopbackPort(t *testing.T) {
	client := &Client{ClientURIs: &[]ClientURI{{URI: "http://127.0.0.1/cb", Type: shared.ClientURITypeRedirect}}}
	assert.Nil(t, validateClientRedirectURI(client, "http://127.0.0.1:53111/cb"))
}

// OAU-018: the pushed audience is validated at push and survives redemption,
// since /authorize replaces its query with the pushed request.
func TestOAuthPARService_Audience(t *testing.T) {
	ctx := context.Background()

	t.Run("push stores the validated audience", func(t *testing.T) {
		db, mock := newMockDB(t)
		mock.MatchExpectationsInOrder(false)
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT`)).WillReturnRows(sqlmock.NewRows([]string{
			"client_id", "client_uuid", "tenant_id", "client_type", "identifier", "status",
			"token_endpoint_auth_method", "grant_types", "response_types",
		}).AddRow(10, uuid.New(), 1, "spa", "my-client", "active", "none",
			pq.StringArray{GrantTypeAuthorizationCode}, pq.StringArray{ResponseTypeCode}))
		mock.ExpectQuery(`FROM "tenants"`).WillReturnRows(sqlmock.NewRows(nil))
		mock.ExpectQuery(`FROM "client_uris"`).WillReturnRows(
			sqlmock.NewRows([]string{"client_uri_id", "client_id", "uri", "type"}).
				AddRow(1, 10, "https://example.com/callback", shared.ClientURITypeRedirect))
		mock.ExpectQuery(`SELECT count\(\*\) FROM "apis"`).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))

		var created *OAuthPARRequest
		svc := newOAuthPARSvc(db, &mockClientURIRepo{}, &mockOAuthPARRepo{createFn: func(p *OAuthPARRequest) (*OAuthPARRequest, error) {
			created = p
			return p, nil
		}}, &mockAuthEventService{})

		_, oerr := svc.Push(ctx, OAuthPARRequestDTO{
			RedirectURI:         "https://example.com/callback",
			ResponseType:        ResponseTypeCode,
			CodeChallenge:       strings.Repeat("A", 43),
			CodeChallengeMethod: "S256",
			Audience:            "https://api.example.com",
		}, OAuthClientCredentials{ClientID: "my-client"})
		require.Nil(t, oerr)
		require.NotNil(t, created)
		require.NotNil(t, created.Audience)
		assert.Equal(t, "https://api.example.com", *created.Audience)
	})

	t.Run("consume returns the stored audience", func(t *testing.T) {
		db, _ := newMockDB(t)
		svc := &oauthPARService{
			db: db,
			parRepo: &mockOAuthPARRepo{findByRequestURIHashFn: func(string) (*OAuthPARRequest, error) {
				return &OAuthPARRequest{
					OAuthPARRequestID: 1, ResponseType: ResponseTypeCode, RedirectURI: "https://example.com/callback",
					Audience: ptr.Ptr("https://api.example.com"), ExpiresAt: time.Now().Add(30 * time.Second),
					Client: &Client{Identifier: ptr.Ptr("my-client")},
				}, nil
			}},
			authEventService: &mockAuthEventService{},
		}
		result, oerr := svc.ConsumeRequestURI(ctx, "urn:ietf:params:oauth:request-uri:abc")
		require.Nil(t, oerr)
		assert.Equal(t, "https://api.example.com", result.Audience)
	})
}
