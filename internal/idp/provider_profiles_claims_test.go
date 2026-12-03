package idp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"

	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// TST-005 case 14: GitHub's email comes from /user/emails. Only a VERIFIED
// address is ever used (the primary one first), its verified flag comes from
// GitHub, and an unverified or failed lookup leaves the claims untouched.
func TestAugmentGitHubEmails(t *testing.T) {
	serve := func(t *testing.T, body string, err error) {
		orig := idpOAuth2GetUserinfo
		t.Cleanup(func() { idpOAuth2GetUserinfo = orig })
		idpOAuth2GetUserinfo = func(_ context.Context, _ *oauth2.Config, _ *oauth2.Token, url string) (*http.Response, error) {
			assert.Equal(t, "https://api.github.com/user/emails", url)
			if err != nil {
				return nil, err
			}
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
		}
	}
	run := func(claims map[string]any) map[string]any {
		augmentGitHubEmails(context.Background(), &oauth2.Config{}, &oauth2.Token{}, "https://api.github.com/user/", claims)
		return claims
	}

	cases := []struct {
		name, body   string
		err          error
		wantEmail    any
		wantVerified any
	}{
		{"primary verified wins over an earlier verified", `[{"email":"old@x.test","verified":true},{"email":"me@x.test","primary":true,"verified":true}]`, nil, "me@x.test", true},
		{"unverified primary is skipped for a verified one", `[{"email":"me@x.test","primary":true,"verified":false},{"email":"alt@x.test","verified":true}]`, nil, "alt@x.test", true},
		{"no verified address leaves the claims alone", `[{"email":"me@x.test","primary":true,"verified":false}]`, nil, nil, nil},
		{"lookup error is a no-op", ``, errors.New("upstream down"), nil, nil},
		{"malformed body is a no-op", `{"email":"me@x.test"}`, nil, nil, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			serve(t, tc.body, tc.err)
			got := run(map[string]any{"id": 42})
			assert.Equal(t, tc.wantEmail, got["email"])
			assert.Equal(t, tc.wantVerified, got["email_verified"])
		})
	}
}

// TST-005 case 14: Facebook's present email is defaulted to verified (Graph
// returns only a confirmed address), an explicit false is kept, and no other
// provider gets that default.
func TestProviderNormalizers_EmailVerifiedDefault(t *testing.T) {
	fb := map[string]any{"id": "123", "email": "me@x.test"}
	profileFor(shared.IDPProviderFacebook).normalizeClaims(fb)
	assert.Equal(t, true, fb["email_verified"])
	assert.Equal(t, "123", fb["sub"])

	explicit := map[string]any{"id": "123", "email": "me@x.test", "email_verified": false}
	normalizeFacebookClaims(explicit)
	assert.Equal(t, false, explicit["email_verified"], "an explicit false is never overridden")

	noEmail := map[string]any{"id": "123"}
	normalizeFacebookClaims(noEmail)
	assert.NotContains(t, noEmail, "email_verified")

	gh := map[string]any{"id": 7, "email": "me@x.test"}
	profileFor(shared.IDPProviderGitHub).normalizeClaims(gh)
	assert.NotContains(t, gh, "email_verified", "GitHub's /user email is not trusted as verified")

	for _, p := range []string{shared.IDPProviderGoogle, shared.IDPProviderLinkedIn, "oidc"} {
		require.Nil(t, profileFor(p).normalizeClaims, "%s goes through the OIDC pipeline, with no email default", p)
	}
}

// TST-005 case 10: an upstream token-endpoint failure (error status, transport
// error, malformed response) is an error from exchangeUpstreamCode; nothing is
// resolved from it.
func TestExchangeUpstreamCode_UpstreamFailure(t *testing.T) {
	orig := idpOAuth2ExchangeWithPKCE
	t.Cleanup(func() { idpOAuth2ExchangeWithPKCE = orig })
	issuer := "https://idp.example"
	idp := &IdentityProvider{Provider: "oidc", Issuer: &issuer, ProviderClientID: ptrTo("upstream-client")}
	for name, upErr := range map[string]error{
		"error status":      &oauth2.RetrieveError{Response: &http.Response{StatusCode: http.StatusBadRequest}, ErrorCode: "invalid_grant"},
		"server error":      &oauth2.RetrieveError{Response: &http.Response{StatusCode: http.StatusInternalServerError}},
		"malformed body":    errors.New("oauth2: cannot parse json"),
		"transport failure": errors.New("dial tcp: connection refused"),
	} {
		t.Run(name, func(t *testing.T) {
			idpOAuth2ExchangeWithPKCE = func(context.Context, *oauth2.Config, string, string) (*oauth2.Token, error) {
				return nil, upErr
			}
			tok, claims, err := (&federationService{}).exchangeUpstreamCode(context.Background(), idp,
				OIDCProviderConfig{TokenEndpoint: issuer + "/token"}, "secret", "code", "verifier", "n", "https://auth.example.com/cb")
			require.Error(t, err)
			assert.Empty(t, tok)
			assert.Nil(t, claims)
		})
	}
}
