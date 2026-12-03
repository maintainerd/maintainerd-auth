package oauth

import (
	"context"
	"testing"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// AUN-021 remainder / UIX-103: a step-up client measures freshness from
// auth_time (when the factor was proven), never from iat, which every refresh
// resets.
func TestAuthorize_StepUpFreshnessUsesAuthTime(t *testing.T) {
	stepUp := "2"
	run := func(claims *middleware.JWTClaims) string {
		db, _ := newMockDB(t)
		client := activeClient()
		client.RequiredACR = &stepUp
		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return client, nil }},
			&mockClientURIRepo{}, &mockOAuthAuthCodeRepo{}, &mockOAuthConsentGrantRepo{}, &mockOAuthConsentChallRepo{}, &mockAuthEventService{})
		_, oerr := svc.Authorize(middleware.ContextWithJWTClaims(context.Background(), claims), validAuthorizeRequest(), 1, 1)
		if oerr != nil {
			return oerr.Code
		}
		return ""
	}
	now := time.Now().Unix()

	t.Run("refreshed token (new iat) over an old MFA is not fresh", func(t *testing.T) {
		assert.Equal(t, "step_up_required", run(&middleware.JWTClaims{ACR: "2", Iat: now, AuthTime: now - 3600}))
	})
	t.Run("no auth_time fails closed", func(t *testing.T) {
		assert.Equal(t, "step_up_required", run(&middleware.JWTClaims{ACR: "2", Iat: now}))
	})
	t.Run("a recent factor passes", func(t *testing.T) {
		require.Empty(t, run(&middleware.JWTClaims{ACR: "2", Iat: now - 3600, AuthTime: now - 10}))
	})
}
