//go:build e2e

package e2e_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"

	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// thirdPartyToken signs user in on a registered third-party SPA through the
// real authorization code + PKCE flow and returns that RP's access token.
func thirdPartyToken(t *testing.T, op string, adm *harness.Admin, b *agent) string {
	t.Helper()
	spa := registerClient(t, op, adm, clientSpec{
		name: "rp-third-party", clientType: "spa", authMethod: "none",
		grants:       []string{"authorization_code"},
		scopes:       []string{"openid", "profile", "email"},
		redirectURIs: []string{spaRedirect},
		domain:       "app.rp-example.test",
	})
	ctx := context.Background()
	provider, err := oidc.NewProvider(ctx, env.Public.URL)
	require.NoError(t, err)
	ep := provider.Endpoint()
	ep.AuthStyle = oauth2.AuthStyleInParams
	rp := oauth2.Config{ClientID: spa.ClientID, Endpoint: ep, RedirectURL: spaRedirect,
		Scopes: []string{oidc.ScopeOpenID, "profile", "email"}}
	verifier := oauth2.GenerateVerifier()
	back := authorizeInBrowser(t, b, rp.AuthCodeURL("st-3p", oauth2.S256ChallengeOption(verifier), oidc.Nonce("n-3p")))
	tok, err := rp.Exchange(ctx, back.Query().Get("code"), oauth2.VerifierOption(verifier))
	require.NoError(t, err)
	return tok.AccessToken
}

// TestAccountSurface_RefusesThirdPartyTokens (TST-008 case 3): a valid, even
// stepped-up, access token a third-party RP received for the user is refused
// by the self-service surface on the real router (RequireFirstPartyClient), so
// an RP cannot change the user's email or read the account. The same user's
// first-party (hosted login) token is accepted, which proves the refusal is
// about the client and not the user or the request.
func TestAccountSurface_RefusesThirdPartyTokens(t *testing.T) {
	adm, op := admin(t)
	user, pass := newUser(t, op)
	b := browserLogin(t, identityClientID(t), user, pass)

	thirdParty, err := harness.StepUp(thirdPartyToken(t, op, adm, b))
	require.NoError(t, err)
	firstParty, err := harness.StepUp(b.cookies["__Host-access_token"].Value)
	require.NoError(t, err)

	emailChange := map[string]string{"new_email": user + "-new@e2e.test", "current_password": pass}
	var before string
	require.NoError(t, env.DB.Raw(`SELECT email FROM users WHERE username = ?`, user).Scan(&before).Error)

	t.Run("third-party token", func(t *testing.T) {
		res := newAgent(t).do(http.MethodGet, pub("/api/v1/account/"), thirdParty, nil)
		assert.Equal(t, http.StatusForbidden, res.status, string(res.body))
		res = newAgent(t).do(http.MethodPost, pub("/api/v1/account/email/change"), thirdParty, emailChange)
		assert.Equal(t, http.StatusForbidden, res.status, string(res.body))
		var after string
		require.NoError(t, env.DB.Raw(`SELECT email FROM users WHERE username = ?`, user).Scan(&after).Error)
		assert.Equal(t, before, after)
		var pending int64
		require.NoError(t, env.DB.Raw(`SELECT count(*) FROM user_otps o JOIN users u ON u.user_id = o.user_id WHERE u.username = ?`, user).Scan(&pending).Error)
		assert.Zero(t, pending, "no email-change code may be issued for a third-party token")
	})

	t.Run("first-party token (baseline)", func(t *testing.T) {
		res := newAgent(t).do(http.MethodGet, pub("/api/v1/account/"), firstParty, nil)
		assert.Equal(t, http.StatusOK, res.status, string(res.body))
		res = newAgent(t).do(http.MethodPost, pub("/api/v1/account/email/change"), firstParty, emailChange)
		// The harness has no SMTP config, so the handler's send fails (500):
		// what matters is that the request got past every guard to the service.
		assert.NotContains(t, []int{http.StatusUnauthorized, http.StatusForbidden}, res.status, string(res.body))
		assert.Contains(t, string(res.body), "email change", "the request must reach the email-change service")
	})
}
