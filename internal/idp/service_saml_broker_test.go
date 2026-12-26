package idp

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// IDP-017: a SAML sign-in started by /authorize?idp_hint is verified at the ACS
// and handed to the OAuth broker callback, which finishes it like OIDC.
func TestSAMLBroker_ACSHandsTheIdentityToTheBrokerCallback(t *testing.T) {
	f := newACSFixture(t)
	relay, err := signRelayState(&samlRelayState{
		ProviderIdentifier: acsTestProviderID, RequestID: acsTestRequestID, Nonce: uuid.NewString(),
		IssuedAt: time.Now().Unix(), Purpose: samlRelayPurposeBroker, BrokerState: "broker-state-1",
	})
	require.NoError(t, err)

	form := url.Values{"SAMLResponse": {base64.StdEncoding.EncodeToString(f.signedResponse(t, f.validOpts()))}, "RelayState": {relay}}
	req := httptest.NewRequest(http.MethodPost, f.acsURL, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	require.NoError(t, req.ParseForm())
	res, err := f.svc.HandleSAMLResponse(context.Background(), postedSAMLResponse(t, req), relay)
	require.NoError(t, err)

	assert.True(t, strings.HasPrefix(res.RedirectURI, acsTestHostname+"/api/v1/oauth/callback/"+acsTestProviderID+"?code="), res.RedirectURI)
	assert.Contains(t, res.RedirectURI, "state=broker-state-1")
	assert.Empty(t, f.lookups, "the user is resolved by the broker callback, not here")

	// The broker callback redeems the verified identity once, for this provider.
	idp := &IdentityProvider{Identifier: acsTestProviderID, ProviderType: "saml"}
	sub, email, _, _, err := f.svc.brokerUpstreamIdentity(context.Background(), idp, res.Code, "", "", "")
	require.NoError(t, err)
	assert.Equal(t, acsTestNameID, sub)
	assert.Empty(t, email)
	_, _, _, _, err = f.svc.brokerUpstreamIdentity(context.Background(), idp, res.Code, "", "", "")
	assert.Error(t, err, "single use")
}

func TestSAMLBroker_WrongProviderCannotRedeem(t *testing.T) {
	f := newACSFixture(t)
	require.NoError(t, f.svc.samlStore.SetSession(context.Background(), samlBrokerKeyPrefix+"c1",
		samlBrokerAssertion{ProviderIdentifier: "other-idp", ExternalSub: "x"}, time.Minute))
	_, _, _, _, err := f.svc.brokerUpstreamIdentity(context.Background(), &IdentityProvider{Identifier: acsTestProviderID, ProviderType: "saml"}, "c1", "", "", "")
	assert.Error(t, err)
}

func TestSAMLBroker_RequestURLCarriesTheBrokerState(t *testing.T) {
	f := newACSFixture(t)
	u, err := f.svc.BrokerSAMLRequestURL(context.Background(), acsTestProviderID, "broker-state-2")
	require.NoError(t, err)
	parsed, err := url.Parse(u)
	require.NoError(t, err)
	assert.NotEmpty(t, parsed.Query().Get("SAMLRequest"))
	rs, err := verifyRelayStateForPurpose(parsed.Query().Get("RelayState"), samlRelayPurposeBroker)
	require.NoError(t, err)
	assert.Equal(t, "broker-state-2", rs.BrokerState)
	assert.NotEmpty(t, rs.RequestID)
}
