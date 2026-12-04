package oauth

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TOK-022: `roles` is in the default access-token claims; an OAuth access token
// for a user with roles carries them, and one with no user (client_credentials)
// does not.
func TestOAuthAccessTokenOptions_RolesClaim(t *testing.T) {
	withUser := oauthAccessTokenOptions(context.Background(), nil, &Client{}, []string{"admin", "editor"})
	assert.Equal(t, []string{"admin", "editor"}, withUser.ExtraClaims["roles"])

	noUser := oauthAccessTokenOptions(context.Background(), nil, &Client{}, nil)
	assert.NotContains(t, noUser.ExtraClaims, "roles")
}
