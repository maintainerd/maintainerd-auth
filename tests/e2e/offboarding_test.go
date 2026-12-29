//go:build e2e

package e2e_test

import (
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"

	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

const (
	grantDevice   = "urn:ietf:params:oauth:grant-type:device_code"
	grantCIBA     = "urn:openid:params:grant-type:ciba"
	grantExchange = "urn:ietf:params:oauth:grant-type:token-exchange"
	typeAccess    = "urn:ietf:params:oauth:token-type:access_token"
)

// offboardingApps is a company's set of apps: one that people sign in to in
// every way there is, and a backend that checks and exchanges their tokens.
type offboardingApps struct {
	app, backend registered
	audience     string
}

func newOffboardingApps(t *testing.T, op string, adm *harness.Admin) offboardingApps {
	t.Helper()
	a := newAgent(t)
	create := func(path string, body map[string]any) map[string]any {
		t.Helper()
		res := a.do(http.MethodPost, internal("/api/v1"+path), op, body)
		require.Less(t, res.status, http.StatusMultipleChoices, "%s: %s", path, res.body)
		var out map[string]any
		res.decode(t, &out)
		return out
	}
	tag := fmt.Sprintf("offboard%d", agentSeq.Add(1))
	o := offboardingApps{audience: "https://" + tag + ".example.com"}
	service := create("/services", map[string]any{"name": tag, "display_name": "Files", "description": "files", "version": "v1", "status": "active"})["service_id"]
	api := create("/apis", map[string]any{"name": tag, "display_name": "Files API", "description": "files", "status": "active", "service_id": service, "identifier": o.audience})["api_id"]

	o.app = registerClient(t, op, adm, clientSpec{
		name: tag + "-app", clientType: "traditional", authMethod: "client_secret_post",
		grants: []string{"authorization_code", "refresh_token", grantDevice, grantCIBA, grantExchange},
		scopes: []string{"openid", "offline_access"}, redirectURIs: []string{spaRedirect}, domain: "app.rp-example.test",
	})
	backend := create("/clients", map[string]any{
		"name": tag + "-backend", "display_name": "Files backend", "client_type": "m2m", "domain": tag + ".example.com", "status": "active",
		"identity_provider_id": adm.IdentityProvUUID, "service_id": service,
		"config": map[string]any{"grant_types": []string{"client_credentials", grantExchange}, "token_endpoint_auth_method": "client_secret_post", "allowed_scopes": []string{"openid", "offline_access"}},
	})
	c, s := backend["client"].(map[string]any), backend["credentials"].(map[string]any)
	o.backend = registered{UUID: c["client_id"].(string), ClientID: c["identifier"].(string), Secret: s["client_secret"].(string)}
	for _, id := range []string{o.app.UUID, o.backend.UUID} {
		create("/clients/"+id+"/apis", map[string]any{"api_ids": []any{api}})
	}
	return o
}

// token asks the token endpoint as client c.
func (o offboardingApps) token(t *testing.T, c registered, form url.Values) response {
	t.Helper()
	form.Set("client_id", c.ClientID)
	form.Set("client_secret", c.Secret)
	return newAgent(t).do(http.MethodPost, pub("/api/v1/oauth/token"), "", form)
}

func (o offboardingApps) tokens(t *testing.T, c registered, form url.Values) tokenSet {
	t.Helper()
	res := o.token(t, c, form)
	require.Equal(t, http.StatusOK, res.status, "%s: %s", form.Get("grant_type"), res.body)
	var ts tokenSet
	res.decode(t, &ts)
	require.NotEmpty(t, ts.AccessToken)
	return ts
}

func (o offboardingApps) exchange(subject string, extra url.Values) url.Values {
	form := url.Values{"grant_type": {grantExchange}, "subject_token": {subject}, "subject_token_type": {typeAccess}}
	for k, v := range extra {
		form[k] = v
	}
	return form
}

// active asks introspection, as the files backend does for each request.
func (o offboardingApps) active(t *testing.T, token string) bool {
	t.Helper()
	res := newAgent(t).do(http.MethodPost, pub("/api/v1/oauth/introspect"), "", url.Values{
		"token": {token}, "client_id": {o.backend.ClientID}, "client_secret": {o.backend.Secret},
	})
	require.Equal(t, http.StatusOK, res.status, string(res.body))
	var out struct {
		Active *bool `json:"active"`
	}
	res.decode(t, &out)
	require.NotNil(t, out.Active, string(res.body))
	return *out.Active
}

// code signs the user of browser b in to the app.
func (o offboardingApps) code(t *testing.T, b *agent) (code, verifier string) {
	t.Helper()
	verifier = oauth2.GenerateVerifier()
	back := authorizeInBrowser(t, b, "https://identity.example/oauth/authorize?"+url.Values{
		"response_type": {"code"}, "client_id": {o.app.ClientID}, "redirect_uri": {spaRedirect}, "audience": {o.audience},
		"scope": {"openid offline_access"}, "state": {"s"}, "nonce": {"n"},
		"code_challenge": {oauth2.S256ChallengeFromVerifier(verifier)}, "code_challenge_method": {"S256"},
	}.Encode())
	code = back.Query().Get("code")
	require.NotEmpty(t, code, back.String())
	return code, verifier
}

// device has the user of browser b approve a device, and returns its code.
func (o offboardingApps) device(t *testing.T, b *agent) string {
	t.Helper()
	res := newAgent(t).do(http.MethodPost, pub("/api/v1/oauth/device_authorization"), "", url.Values{
		"client_id": {o.app.ClientID}, "client_secret": {o.app.Secret}, "scope": {"openid offline_access"}, "audience": {o.audience}})
	require.Equal(t, http.StatusOK, res.status, string(res.body))
	var da struct {
		DeviceCode string `json:"device_code"`
		UserCode   string `json:"user_code"`
	}
	res.decode(t, &da)
	res = b.do(http.MethodPost, pub("/api/v1/oauth/device"), "", url.Values{"user_code": {da.UserCode}})
	require.Equal(t, http.StatusOK, res.status, string(res.body))
	return da.DeviceCode
}

// backchannel starts a sign-in that the user of browser b approves (CIBA).
func (o offboardingApps) backchannel(t *testing.T, b *agent, email string) string {
	t.Helper()
	res := newAgent(t).do(http.MethodPost, pub("/api/v1/oauth/ciba"), "", url.Values{
		"client_id": {o.app.ClientID}, "client_secret": {o.app.Secret}, "scope": {"openid offline_access"}, "login_hint": {email}, "audience": {o.audience}})
	require.Equal(t, http.StatusOK, res.status, string(res.body))
	var out struct {
		AuthReqID string `json:"auth_req_id"`
	}
	res.decode(t, &out)
	res = b.do(http.MethodPost, pub("/api/v1/oauth/ciba/approve"), "", url.Values{"auth_req_id": {out.AuthReqID}})
	require.Equal(t, http.StatusOK, res.status, string(res.body))
	return out.AuthReqID
}

// TestOffboarding is the day somebody leaves the company: an administrator
// closes the account, and nothing the person signed in to works any more,
// however they signed in to it (OAU-052).
func TestOffboarding(t *testing.T) {
	for _, tc := range []struct {
		name, method string
		status       string
		signedUp     bool // by the person, not made by an administrator
	}{
		{"suspended", http.MethodPatch, "suspended", false},
		{"suspended after signing up", http.MethodPatch, "suspended", true},
		{"deactivated", http.MethodPatch, "inactive", false},
		{"deleted", http.MethodDelete, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			adm, op := admin(t)
			o := newOffboardingApps(t, op, adm)
			logoutURL, loggedOut := harness.BackchannelReceiver(t)
			require.NoError(t, env.DB.Exec(`UPDATE clients SET backchannel_logout_uri = ? WHERE identifier = ?`, logoutURL+"/backchannel-logout", o.app.ClientID).Error)
			user, pass := newUser(t, op)
			var userUUID string
			require.NoError(t, env.DB.Raw(`SELECT user_uuid::text FROM users WHERE username = ?`, user).Scan(&userUUID).Error)
			if tc.signedUp {
				// The sign-up form gives the identity an id of its own, not the user's.
				require.NoError(t, env.DB.Exec(`UPDATE user_identities SET sub = gen_random_uuid()::text WHERE user_id = (SELECT user_id FROM users WHERE username = ?)`, user).Error)
			}
			b := browserLogin(t, identityClientID(t), user, pass)

			code, verifier := o.code(t, b)
			redeemCode := func(code, verifier string) url.Values {
				return url.Values{"grant_type": {"authorization_code"}, "code": {code}, "code_verifier": {verifier}, "redirect_uri": {spaRedirect}}
			}
			browser := o.tokens(t, o.app, redeemCode(code, verifier))
			device := o.tokens(t, o.app, url.Values{"grant_type": {grantDevice}, "device_code": {o.device(t, b)}})
			ciba := o.tokens(t, o.app, url.Values{"grant_type": {grantCIBA}, "auth_req_id": {o.backchannel(t, b, user+"@e2e.test")}})
			machine := o.tokens(t, o.backend, url.Values{"grant_type": {"client_credentials"}})
			// The backend calls the next service for the user, by itself and named as the actor.
			actor := url.Values{"actor_token": {machine.AccessToken}, "actor_token_type": {typeAccess}}

			access := map[string]string{
				"browser token":           browser.AccessToken,
				"device token":            device.AccessToken,
				"ciba token":              ciba.AccessToken,
				"exchanged browser token": o.tokens(t, o.backend, o.exchange(browser.AccessToken, nil)).AccessToken,
				"exchanged device token":  o.tokens(t, o.backend, o.exchange(device.AccessToken, nil)).AccessToken,
				"delegated browser token": o.tokens(t, o.backend, o.exchange(browser.AccessToken, actor)).AccessToken,
				"delegated device token":  o.tokens(t, o.backend, o.exchange(device.AccessToken, actor)).AccessToken,
				"twice exchanged token":   o.tokens(t, o.backend, o.exchange(o.tokens(t, o.backend, o.exchange(browser.AccessToken, nil)).AccessToken, nil)).AccessToken,
			}
			machines := map[string]string{
				"machine":           machine.AccessToken,
				"exchanged machine": o.tokens(t, o.backend, o.exchange(machine.AccessToken, nil)).AccessToken,
			}
			for name, token := range access {
				assert.True(t, o.active(t, token), "%s of somebody who works here", name)
			}
			for name, token := range machines {
				assert.True(t, o.active(t, token), "%s token", name)
			}
			// Started before the account is closed, finished after.
			lateCode, lateVerifier := o.code(t, b)
			lateDevice, lateCIBA := o.device(t, b), o.backchannel(t, b, user+"@e2e.test")

			var body any
			if tc.status != "" {
				body = map[string]string{"status": tc.status}
			}
			path := "/api/v1/users/" + userUUID
			if tc.method == http.MethodPatch {
				path += "/status"
			}
			res := newAgent(t).do(tc.method, internal(path), op, body)
			require.Less(t, res.status, http.StatusMultipleChoices, string(res.body))

			for name, token := range access {
				assert.False(t, o.active(t, token), "%s after the account is closed", name)
			}
			for name, token := range machines {
				assert.True(t, o.active(t, token), "a %s token has no person behind it", name)
			}
			for name, token := range map[string]string{"browser": browser.AccessToken, "device": device.AccessToken, "ciba": ciba.AccessToken} {
				assert.Equal(t, http.StatusUnauthorized, newAgent(t).do(http.MethodGet, pub("/api/v1/oauth/userinfo"), token, nil).status, "userinfo with the %s token", name)
			}
			assert.Equal(t, http.StatusUnauthorized, live(b), "the browser is signed out")

			for name, form := range map[string]url.Values{
				"refresh the browser token":       {"grant_type": {"refresh_token"}, "refresh_token": {browser.RefreshToken}},
				"refresh the device token":        {"grant_type": {"refresh_token"}, "refresh_token": {device.RefreshToken}},
				"refresh the ciba token":          {"grant_type": {"refresh_token"}, "refresh_token": {ciba.RefreshToken}},
				"redeem a code from before":       redeemCode(lateCode, lateVerifier),
				"redeem an approved device":       {"grant_type": {grantDevice}, "device_code": {lateDevice}},
				"redeem an approved ciba request": {"grant_type": {grantCIBA}, "auth_req_id": {lateCIBA}},
				"exchange the browser token":      o.exchange(browser.AccessToken, nil),
				"exchange the device token":       o.exchange(device.AccessToken, nil),
			} {
				res := o.token(t, o.app, form)
				assert.Equal(t, http.StatusBadRequest, res.status, "%s: %s", name, res.body)
				assert.NotContains(t, string(res.body), "access_token", name)
			}
			for name, form := range map[string]url.Values{
				"exchange the browser token as the backend": o.exchange(browser.AccessToken, nil),
				"exchange the device token as the backend":  o.exchange(device.AccessToken, nil),
				"exchange an exchanged token again":         o.exchange(access["exchanged browser token"], nil),
				"exchange an exchanged device token again":  o.exchange(access["exchanged device token"], nil),
				"delegate the device token":                 o.exchange(device.AccessToken, actor),
			} {
				res := o.token(t, o.backend, form)
				assert.Equal(t, http.StatusBadRequest, res.status, "%s: %s", name, res.body)
			}
			assert.NotEqual(t, http.StatusOK, passwordLogin(t, user, pass).status, "no new sign-in")

			select {
			case <-loggedOut:
			case <-time.After(10 * time.Second):
				t.Error("the app was not told that the person is signed out")
			}

			if tc.status == "" {
				return
			}
			// The person comes back: a new sign-in works, the old one stays closed.
			res = newAgent(t).do(http.MethodPatch, internal(path), op, map[string]string{"status": "active"})
			require.Equal(t, http.StatusOK, res.status, string(res.body))
			assert.Equal(t, http.StatusUnauthorized, live(b))
			assert.False(t, o.active(t, browser.AccessToken), "the old browser token stays closed")
			res = o.token(t, o.app, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {device.RefreshToken}})
			assert.Equal(t, http.StatusBadRequest, res.status, "the old refresh token stays closed: %s", res.body)
			assert.Equal(t, http.StatusOK, live(browserLogin(t, identityClientID(t), user, pass)))
		})
	}
}

// A person signs out everywhere: tokens of that session are not vouched for and
// not traded any more, though the account is fine (OAU-052).
func TestSignedOut_TokensAreNotTraded(t *testing.T) {
	adm, op := admin(t)
	o := newOffboardingApps(t, op, adm)
	user, pass := newUser(t, op)
	b := browserLogin(t, identityClientID(t), user, pass)
	code, verifier := o.code(t, b)
	ts := o.tokens(t, o.app, url.Values{"grant_type": {"authorization_code"}, "code": {code}, "code_verifier": {verifier}, "redirect_uri": {spaRedirect}})
	delegated := o.exchange(ts.AccessToken, url.Values{"actor_token": {o.tokens(t, o.backend, url.Values{"grant_type": {"client_credentials"}}).AccessToken}, "actor_token_type": {typeAccess}})
	require.True(t, o.active(t, o.tokens(t, o.backend, delegated).AccessToken))

	res := b.do(http.MethodPost, pub("/api/v1/logout"), "", map[string]any{})
	require.Less(t, res.status, http.StatusMultipleChoices, string(res.body))

	assert.False(t, o.active(t, ts.AccessToken))
	for name, form := range map[string]url.Values{"as the backend": o.exchange(ts.AccessToken, nil), "for the user": delegated} {
		res := o.token(t, o.backend, form)
		assert.Equal(t, http.StatusBadRequest, res.status, "%s: %s", name, res.body)
		assert.Contains(t, string(res.body), "invalid_grant", name)
	}
}
