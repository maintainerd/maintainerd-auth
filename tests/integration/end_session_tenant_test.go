//go:build integration

package integration_test

import (
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// endSession calls GET /oauth/end_session as a browser on the given identity
// host would, without following the redirect.
func endSession(t *testing.T, host string, q url.Values) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, env.Public.URL+"/api/v1/oauth/end_session?"+q.Encode(), nil)
	require.NoError(t, err)
	req.Host = host
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	require.NoError(t, err)
	t.Cleanup(func() { _ = res.Body.Close() })
	return res
}

// TestEndSession_HintOfAnotherTenantEndsNothing (MTN-023): an ID token issued
// for a client of the system tenant, presented on another tenant's host, is no
// hint there: the session it names stays live and the redirect does not go to
// the system tenant's logout URI. On its own host the same hint ends the
// session.
func TestEndSession_HintOfAnotherTenantEndsNothing(t *testing.T) {
	admin, op := operator(t)
	const redirect = "https://mtn023.external.test/cb"
	const logoutURI = "https://mtn023.external.test/logged-out"
	reg := registerSPA(t, op, admin, redirect)
	var clientUUID string
	require.NoError(t, env.DB.Raw(`SELECT client_uuid FROM clients WHERE identifier = ?`, reg.ClientID).Scan(&clientUUID).Error)
	status, body, err := harness.Do(http.MethodPost, env.Internal.URL+"/api/v1/clients/"+clientUUID+"/uris", op,
		map[string]string{"uri": logoutURI, "type": "logout_uri"})
	require.NoError(t, err)
	require.Contains(t, []int{http.StatusOK, http.StatusCreated}, status, string(body))

	tokens := codeFlow(t, reg.ClientID, redirect, admin)
	require.NotEmpty(t, tokens.IDToken)
	require.Equal(t, http.StatusOK, userinfoStatus(t, tokens.AccessToken))

	// A second, live tenant: its host is another cookie jar and another tenant.
	slug := fmt.Sprintf("mtn023-%d", time.Now().UnixNano()%1_000_000_000)
	_, _, _, _ = regularTenant(t, op, slug)

	q := url.Values{"id_token_hint": {tokens.IDToken}, "post_logout_redirect_uri": {logoutURI}}
	other := endSession(t, slug+".identity.integration.test", q)
	assert.Equal(t, http.StatusFound, other.StatusCode)
	assert.NotContains(t, other.Header.Get("Location"), logoutURI, "another tenant's logout URI is not this tenant's redirect")
	assert.Equal(t, http.StatusOK, userinfoStatus(t, tokens.AccessToken), "the other tenant's session was not ended")

	own := endSession(t, "identity.integration.test", q)
	assert.Equal(t, http.StatusFound, own.StatusCode)
	assert.Contains(t, own.Header.Get("Location"), logoutURI)
	assert.Equal(t, http.StatusUnauthorized, userinfoStatus(t, tokens.AccessToken), "on its own host the hint still ends the session")
}
