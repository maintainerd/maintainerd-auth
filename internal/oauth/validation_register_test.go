package oauth

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOAuthClientRegistrationRequestDTO_Validate(t *testing.T) {
	cases := []struct {
		name    string
		dto     OAuthClientRegistrationRequestDTO
		wantErr string
	}{
		{
			"valid",
			OAuthClientRegistrationRequestDTO{
				ClientName:              "My App",
				RedirectURIs:            []string{"https://example.com/cb"},
				TokenEndpointAuthMethod: "client_secret_basic",
			},
			"",
		},
		{
			"valid with optional arrays and URIs",
			OAuthClientRegistrationRequestDTO{
				ClientName:              "My App",
				RedirectURIs:            []string{" https://example.com/cb "},
				GrantTypes:              []string{" authorization_code "},
				ResponseTypes:           []string{" code "},
				Scope:                   " openid email ",
				TokenEndpointAuthMethod: "none",
				LogoURI:                 " https://example.com/logo.png ",
				PolicyURI:               " https://example.com/policy ",
				TOSURI:                  " https://example.com/tos ",
			},
			"",
		},
		{"nothing but a name is needed here", OAuthClientRegistrationRequestDTO{ClientName: "App"}, ""},
		{"nor even that (RFC 7591 §2)", OAuthClientRegistrationRequestDTO{}, ""},
		{"client_name too long", OAuthClientRegistrationRequestDTO{ClientName: strings.Repeat("x", 300), RedirectURIs: []string{"https://x.com"}}, "client_name"},
		{"too many redirect_uris", OAuthClientRegistrationRequestDTO{ClientName: "App", RedirectURIs: make([]string, 11)}, "redirect_uris"},
		{"invalid auth method", OAuthClientRegistrationRequestDTO{ClientName: "App", RedirectURIs: []string{"https://x.com"}, TokenEndpointAuthMethod: "private_key_jwt"}, "token_endpoint_auth_method"},
		{"scope too long", OAuthClientRegistrationRequestDTO{ClientName: "App", RedirectURIs: []string{"https://x.com"}, Scope: strings.Repeat("x", 2000)}, "scope"},
		// UIX-109: display links are shown on the consent screen.
		{"logo_uri plain http", OAuthClientRegistrationRequestDTO{ClientName: "App", RedirectURIs: []string{"https://x.com"}, LogoURI: "http://x.com/logo.png"}, "logo_uri must be an https URL"},
		{"logo_uri script scheme", OAuthClientRegistrationRequestDTO{ClientName: "App", RedirectURIs: []string{"https://x.com"}, LogoURI: "javascript:alert(1)"}, "logo_uri"},
		{"policy_uri with userinfo", OAuthClientRegistrationRequestDTO{ClientName: "App", RedirectURIs: []string{"https://x.com"}, PolicyURI: "https://user:pw@x.com/p"}, "policy_uri must be an https URL without credentials"},
		{"policy_uri relative", OAuthClientRegistrationRequestDTO{ClientName: "App", RedirectURIs: []string{"https://x.com"}, PolicyURI: "/privacy"}, "policy_uri"},
		{"tos_uri too long", OAuthClientRegistrationRequestDTO{ClientName: "App", RedirectURIs: []string{"https://x.com"}, TOSURI: "https://x.com/" + strings.Repeat("a", 2040)}, "tos_uri must be at most 2048 characters"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.dto.Validate()
			if tc.wantErr == "" {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErr)
			}
		})
	}
}
