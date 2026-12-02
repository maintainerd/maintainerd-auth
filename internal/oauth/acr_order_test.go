package oauth

import (
	"context"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// OAU-037: acr levels are ordered; an MFA session satisfies acr_values=1.
func TestAuthorize_ACRValuesAreOrdered(t *testing.T) {
	build := func() OAuthAuthorizeService {
		db, _ := newMockDB(t)
		return newOAuthAuthorizeSvc(db,
			&mockClientRepo{findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return activeClient(), nil }},
			&mockClientURIRepo{}, &mockOAuthAuthCodeRepo{}, &mockOAuthConsentGrantRepo{}, &mockOAuthConsentChallRepo{}, &mockAuthEventService{})
	}
	run := func(sessionACR, requested string) (string, string) {
		ctx := middleware.ContextWithJWTClaims(context.Background(), &middleware.JWTClaims{ACR: sessionACR})
		req := validAuthorizeRequest()
		req.ACRValues = requested
		res, oerr := build().Authorize(ctx, req, 1, 1)
		if oerr != nil {
			return "", oerr.Code
		}
		return res.RedirectURI, ""
	}

	redirect, code := run("2", "1")
	require.Empty(t, code)
	assert.Contains(t, redirect, "code=")

	_, code = run("1", "2")
	assert.Equal(t, "step_up_required", code)
}
