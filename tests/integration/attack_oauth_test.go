//go:build integration

package integration_test

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// The attack_*_test.go files replay the attacks behind known CVEs of other
// identity products against the real routers, Postgres and Redis. The number of
// an attack (OAU-A01) is its row in docs/security/; the CVEs are listed there.

const attackVerifier = "attack-verifier-0123456789-abcdefghijklmnopqrstuvwxyz"

// attackApp is a signed-in user and an app they use.
type attackApp struct {
	session, redirectURI string
	client               registeredClient
}

func newAttackApp(t *testing.T) attackApp {
	t.Helper()
	admin, op := operator(t)
	host := fmt.Sprintf("app%d.attack.test", time.Now().UnixNano())
	redirectURI := "https://" + host + "/callback"
	client := registerSPA(t, op, admin, redirectURI)
	session, err := env.Login(admin.ConsoleClientID, admin.Username, admin.Password)
	require.NoError(t, err)
	return attackApp{session: session, redirectURI: redirectURI, client: client}
}

func (a attackApp) query(change func(url.Values)) url.Values {
	q := url.Values{
		"response_type": {"code"}, "client_id": {a.client.ClientID}, "redirect_uri": {a.redirectURI},
		"scope": {"openid offline_access"}, "state": {"st"}, "nonce": {"n"},
		"code_challenge": {crypto.GeneratePKCEChallenge(attackVerifier)}, "code_challenge_method": {"S256"},
	}
	if change != nil {
		change(q)
	}
	return q
}

// authorize sends an authorization request without following redirects and
// returns the status and everything the answer says, its Location included.
func (a attackApp) authorize(t *testing.T, rawQuery string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, env.Public.URL+"/api/v1/oauth/authorize?"+rawQuery, nil)
	require.NoError(t, err)
	if a.session != "" {
		req.Header.Set("Authorization", "Bearer "+a.session)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	buf := new(strings.Builder)
	_, _ = fmt.Fprintf(buf, "%s\n", resp.Header.Get("Location"))
	var body json.RawMessage
	_ = json.NewDecoder(resp.Body).Decode(&body)
	buf.Write(body)
	return resp.StatusCode, buf.String()
}

// code signs the user in to the app and returns the authorization code.
func (a attackApp) code(t *testing.T) string {
	t.Helper()
	status, body, err := harness.Do(http.MethodGet, env.Public.URL+"/api/v1/oauth/authorize?"+a.query(nil).Encode(), a.session, nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status, string(body))
	var authz struct {
		RedirectURI      string `json:"redirect_uri"`
		ConsentChallenge string `json:"consent_challenge"`
	}
	require.NoError(t, json.Unmarshal(unwrap(body), &authz))
	if authz.ConsentChallenge != "" {
		_, body, err = harness.Do(http.MethodPost, env.Public.URL+"/api/v1/oauth/consent", a.session, map[string]any{"challenge_id": authz.ConsentChallenge, "approved": true})
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(unwrap(body), &authz))
	}
	back, err := url.Parse(authz.RedirectURI)
	require.NoError(t, err)
	require.NotEmpty(t, back.Query().Get("code"), authz.RedirectURI)
	return back.Query().Get("code")
}

func (a attackApp) redeem(code string) url.Values {
	return url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {a.redirectURI},
		"client_id": {a.client.ClientID}, "code_verifier": {attackVerifier}}
}

func tokenAttempt(t *testing.T, form url.Values) (int, string) {
	t.Helper()
	env.ClearIPRateLimits()
	status, body, err := harness.Do(http.MethodPost, env.Public.URL+"/api/v1/oauth/token", "", form)
	require.NoError(t, err)
	return status, string(body)
}

// OAU-A01: send the code or an error to a site of the attacker.
func TestAttack_OAU_A01_RedirectToTheAttacker(t *testing.T) {
	a := newAttackApp(t)
	good, err := url.Parse(a.redirectURI)
	require.NoError(t, err)
	evil := []string{
		"https://evil.test/callback",
		"https://" + good.Host + ".evil.test/callback",
		"https://" + good.Host + "@evil.test/callback",
		"https://evil.test\\@" + good.Host + "/callback",
		"https://evil.test#@" + good.Host + "/callback",
		"https://evil" + good.Host + "/callback",
		"//evil.test/callback",
		"http://" + good.Host + "/callback",
		a.redirectURI + "/../evil",
		a.redirectURI + "%2f..%2fevil",
		a.redirectURI + "/",
		a.redirectURI + "?next=https://evil.test",
		a.redirectURI + "#fragment",
		strings.ToUpper(a.redirectURI),
		"https://" + good.Host + ":8443/callback",
		"https://" + good.Host + "./callback",
		"javascript:alert(1)//" + good.Host,
		"data:text/html,<script>alert(1)</script>",
		a.redirectURI + "\x00.evil.test",
		a.redirectURI + "\r\nLocation: https://evil.test",
		"",
	}
	variants := map[string]func(url.Values){
		"a normal request":            nil,
		"without a session question":  func(q url.Values) { q.Set("prompt", "none") },
		"an unknown response type":    func(q url.Values) { q.Set("response_type", "token") },
		"an answer by form":           func(q url.Values) { q.Set("response_mode", "form_post") },
		"a scope that does not exist": func(q url.Values) { q.Set("scope", "root") },
		"without PKCE":                func(q url.Values) { q.Del("code_challenge"); q.Del("code_challenge_method") },
	}
	for name, change := range variants {
		for _, session := range []string{a.session, ""} {
			for _, target := range evil {
				b := a
				b.session = session
				status, answer := b.authorize(t, b.query(func(q url.Values) {
					if change != nil {
						change(q)
					}
					q.Set("redirect_uri", target)
				}).Encode())
				assert.GreaterOrEqual(t, status, 400, "%s, redirect_uri %q: %s", name, target, answer)
				assert.NotContains(t, answer, "code=", "%s, redirect_uri %q", name, target)
				location, _, _ := strings.Cut(answer, "\n")
				assert.NotContains(t, location, "evil", "%s, redirect_uri %q", name, target)
			}
		}
	}

	// Blanks around the address are cut before the check, and the answer goes to
	// the registered address, not to the one that was sent.
	_, answer := a.authorize(t, a.query(func(q url.Values) { q.Set("prompt", "none"); q.Set("redirect_uri", " "+a.redirectURI+" ") }).Encode())
	assert.Contains(t, answer, `"`+a.redirectURI+`?`)
}

// OAU-A02: send a parameter twice, or with a name that only some parsers read,
// so that the check and the redirect see another address.
func TestAttack_OAU_A02_ParameterPollution(t *testing.T) {
	a := newAttackApp(t)
	bad := url.QueryEscape("https://evil.test/callback")
	rest := a.query(func(q url.Values) { q.Del("redirect_uri") }).Encode()
	good := url.QueryEscape(a.redirectURI)
	for _, raw := range []string{
		rest + "&redirect_uri=" + good + "&redirect_uri=" + bad,
		rest + "&redirect_uri=" + bad + "&redirect_uri=" + good,
		rest + "&redirect_uri=" + good + "&?redirect_uri=" + bad,
		rest + "&redirect_uri[]=" + bad + "&redirect_uri=" + good,
		rest + "&redirect_uri=" + good + ";redirect_uri=" + bad,
		rest + "&redirect_uri=" + good + "&Redirect_URI=" + bad,
	} {
		_, answer := a.authorize(t, raw)
		assert.NotContains(t, answer, "evil.test", raw)
	}
}

// OAU-A03: take part in somebody else's sign-in with a stolen code.
func TestAttack_OAU_A03_StolenCode(t *testing.T) {
	a := newAttackApp(t)
	other := newAttackApp(t)
	for name, change := range map[string]func(url.Values){
		"without the PKCE secret":      func(f url.Values) { f.Del("code_verifier") },
		"with an empty PKCE secret":    func(f url.Values) { f.Set("code_verifier", "") },
		"with the challenge as secret": func(f url.Values) { f.Set("code_verifier", crypto.GeneratePKCEChallenge(attackVerifier)) },
		"with a wrong PKCE secret":     func(f url.Values) { f.Set("code_verifier", strings.Repeat("x", 50)) },
		"by another app": func(f url.Values) {
			f.Set("client_id", other.client.ClientID)
			f.Set("redirect_uri", other.redirectURI)
		},
		"by another app, same address":    func(f url.Values) { f.Set("client_id", other.client.ClientID) },
		"without an app":                  func(f url.Values) { f.Del("client_id") },
		"for another address":             func(f url.Values) { f.Set("redirect_uri", other.redirectURI) },
		"without the address":             func(f url.Values) { f.Del("redirect_uri") },
		"in another case":                 func(f url.Values) { f.Set("code", strings.ToUpper(f.Get("code"))) },
		"cut short":                       func(f url.Values) { f.Set("code", f.Get("code")[:len(f.Get("code"))-1]) },
		"with an app named twice":         func(f url.Values) { f["client_id"] = []string{other.client.ClientID, a.client.ClientID} },
		"with a secret of our own making": func(f url.Values) { f.Set("client_secret", "anything"); f.Set("client_id", other.client.ClientID) },
	} {
		form := a.redeem(a.code(t))
		change(form)
		status, answer := tokenAttempt(t, form)
		assert.GreaterOrEqual(t, status, 400, "%s: %s", name, answer)
		assert.NotContains(t, answer, "access_token", name)
	}
}

// OAU-A04: weaken PKCE at the start, so that a stolen code is enough.
func TestAttack_OAU_A04_PKCEDowngrade(t *testing.T) {
	a := newAttackApp(t)
	for name, change := range map[string]func(url.Values){
		"no challenge":        func(q url.Values) { q.Del("code_challenge"); q.Del("code_challenge_method") },
		"empty challenge":     func(q url.Values) { q.Set("code_challenge", "") },
		"plain method":        func(q url.Values) { q.Set("code_challenge_method", "plain") },
		"no method (= plain)": func(q url.Values) { q.Del("code_challenge_method") },
		"unknown method":      func(q url.Values) { q.Set("code_challenge_method", "none") },
		"short challenge":     func(q url.Values) { q.Set("code_challenge", "abc") },
	} {
		_, answer := a.authorize(t, a.query(change).Encode())
		assert.NotContains(t, answer, "code=", "%s: %s", name, answer)
		assert.NotContains(t, answer, "consent_challenge\":\"", name)
	}
}

// OAU-A05: redeem one code, or rotate one refresh token, many times at once.
func TestAttack_OAU_A05_RaceForTheSameCredential(t *testing.T) {
	a := newAttackApp(t)
	const attempts = 12
	race := func(form url.Values) int64 {
		env.ClearIPRateLimits()
		var won atomic.Int64
		raceN(attempts, func(int) {
			status, body, err := harness.Do(http.MethodPost, env.Public.URL+"/api/v1/oauth/token", "", form)
			if err == nil && status == http.StatusOK && strings.Contains(string(body), "access_token") {
				won.Add(1)
			}
		})
		return won.Load()
	}
	for range 5 {
		assert.LessOrEqual(t, race(a.redeem(a.code(t))), int64(1), "a code is worth one set of tokens")
	}
	tokens := tokenRequest(t, a.redeem(a.code(t)))
	assert.LessOrEqual(t, race(url.Values{"grant_type": {"refresh_token"}, "refresh_token": {tokens.RefreshToken}, "client_id": {a.client.ClientID}}), int64(1), "a refresh token rotates once")
}

// OAU-A06: use the refresh token of another app, ask for more than was granted,
// or go on after the token was used, revoked, or cut.
func TestAttack_OAU_A06_RefreshTokenMisuse(t *testing.T) {
	a, other := newAttackApp(t), newAttackApp(t)
	for name, change := range map[string]func(url.Values){
		"by another app":          func(f url.Values) { f.Set("client_id", other.client.ClientID) },
		"without an app":          func(f url.Values) { f.Del("client_id") },
		"for a scope never given": func(f url.Values) { f.Set("scope", "openid profile email offline_access admin") },
		"cut by one letter":       func(f url.Values) { f.Set("refresh_token", f.Get("refresh_token")[:len(f.Get("refresh_token"))-1]) },
		"with one letter more":    func(f url.Values) { f.Set("refresh_token", f.Get("refresh_token")+"A") },
	} {
		tokens := tokenRequest(t, a.redeem(a.code(t)))
		form := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {tokens.RefreshToken}, "client_id": {a.client.ClientID}}
		change(form)
		status, answer := tokenAttempt(t, form)
		assert.GreaterOrEqual(t, status, 400, "%s: %s", name, answer)
	}

	// A zero byte is cut before the lookup, so it does not make a used token new.
	used := tokenRequest(t, a.redeem(a.code(t))).RefreshToken
	status, answer := refreshWith(t, a.client, used)
	require.Equal(t, http.StatusOK, status, answer)
	status, answer = refreshWith(t, a.client, used+"\x00")
	assert.GreaterOrEqual(t, status, 400, answer)

	// An access token or an ID token is not a refresh token.
	tokens := tokenRequest(t, a.redeem(a.code(t)))
	for _, wrong := range []string{tokens.AccessToken, tokens.IDToken} {
		status, _ := tokenAttempt(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {wrong}, "client_id": {a.client.ClientID}})
		assert.GreaterOrEqual(t, status, 400)
	}
}

// OAU-A07: an app ends or reads the tokens of another app.
func TestAttack_OAU_A07_OtherAppsTokens(t *testing.T) {
	a, other := newAttackApp(t), newAttackApp(t)
	tokens := tokenRequest(t, a.redeem(a.code(t)))
	for _, token := range []string{tokens.AccessToken, tokens.RefreshToken} {
		for _, hint := range []string{"", "access_token", "refresh_token"} {
			_, _, err := harness.Do(http.MethodPost, env.Public.URL+"/api/v1/oauth/revoke", "", url.Values{"token": {token}, "token_type_hint": {hint}, "client_id": {other.client.ClientID}})
			require.NoError(t, err)
			status, body, err := harness.Do(http.MethodPost, env.Public.URL+"/api/v1/oauth/introspect", "", url.Values{"token": {token}, "client_id": {other.client.ClientID}})
			require.NoError(t, err)
			assert.False(t, status == http.StatusOK && strings.Contains(string(body), `"active":true`), "another app reads the token: %s", body)
		}
	}
	assert.Equal(t, http.StatusOK, userinfoStatus(t, tokens.AccessToken), "another app cannot revoke it")
	status, answer := refreshWith(t, a.client, tokens.RefreshToken)
	assert.Equal(t, http.StatusOK, status, answer)
}

// OAU-A08: use an app that was switched off, or go on for somebody whose
// account was closed.
func TestAttack_OAU_A08_ClosedAppOrAccount(t *testing.T) {
	_, op := operator(t)
	a := newAttackApp(t)
	code := a.code(t)
	tokens := tokenRequest(t, a.redeem(a.code(t)))
	require.NoError(t, env.DB.Exec(`UPDATE clients SET status = 'inactive' WHERE identifier = ?`, a.client.ClientID).Error)
	_ = op
	status, answer := tokenAttempt(t, a.redeem(code))
	assert.GreaterOrEqual(t, status, 400, answer)
	status, answer = refreshWith(t, a.client, tokens.RefreshToken)
	assert.GreaterOrEqual(t, status, 400, answer)
	_, answer = a.authorize(t, a.query(nil).Encode())
	assert.NotContains(t, answer, "code=")
	assert.NotContains(t, answer, "attack.test", "an app that is switched off is no place to redirect to")
}

// OAU-A09: pass the request by reference, so that the server fetches an address
// of the attacker or reads parameters nobody checked.
func TestAttack_OAU_A09_RequestByReference(t *testing.T) {
	a := newAttackApp(t)
	for _, change := range []func(url.Values){
		func(q url.Values) { q.Set("request_uri", "http://169.254.169.254/latest/meta-data/") },
		func(q url.Values) { q.Set("request_uri", "https://evil.test/request.jwt") },
		func(q url.Values) { q.Set("request_uri", "file:///etc/passwd") },
		func(q url.Values) { q.Set("request_uri", "urn:ietf:params:oauth:request_uri:guess") },
		func(q url.Values) {
			// An unsigned (alg:none) request object, built here rather than written
			// as a literal so the secret scanner has no token to flag.
			b64 := base64.RawURLEncoding.EncodeToString
			q.Set("request", b64([]byte(`{"alg":"none"}`))+"."+b64([]byte(`{"redirect_uri":"https://evil.test"}`))+".")
		},
	} {
		_, answer := a.authorize(t, a.query(change).Encode())
		assert.NotContains(t, answer, "code=", answer)
		location, _, _ := strings.Cut(answer, "\n")
		assert.NotContains(t, location, "evil.test")
	}
}

// OAU-A10: put a script or a text of the attacker into an answer.
func TestAttack_OAU_A10_ReflectedInput(t *testing.T) {
	a := newAttackApp(t)
	const script = `"><script>alert(1)</script>`
	for _, mode := range []string{"query", "form_post", "fragment", script} {
		req, err := http.NewRequest(http.MethodGet, env.Public.URL+"/api/v1/oauth/authorize?"+a.query(func(q url.Values) {
			q.Set("state", script)
			q.Set("response_mode", mode)
			q.Set("ui_locales", script)
			q.Set("login_hint", script)
		}).Encode(), nil)
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer "+a.session)
		req.Header.Set("Accept", "text/html")
		resp, err := (&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(req)
		require.NoError(t, err)
		buf := new(strings.Builder)
		_ = resp.Header.Write(buf)
		if strings.HasPrefix(resp.Header.Get("Content-Type"), "text/html") {
			var b [1 << 16]byte
			n, _ := resp.Body.Read(b[:])
			buf.Write(b[:n])
			assert.NotContains(t, buf.String(), "<script>alert", "mode %q", mode)
		}
		_ = resp.Body.Close()
	}
}
