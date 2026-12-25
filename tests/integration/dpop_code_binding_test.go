//go:build integration

package integration_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// TestAuthorizationCode_BoundToDPoPKey (RFC 9449 §10, TST-016): a code asked for
// with dpop_jkt, on the authorize request, in a pushed one, or through the DPoP
// proof of the push, is redeemed only with a proof signed by that key. The
// first authorization goes through the consent screen, the later ones do not,
// so both places that write a code are covered.
func TestAuthorizationCode_BoundToDPoPKey(t *testing.T) {
	admin, op := operator(t)
	const redirect = "https://dpop-code.external.test/cb"
	const verifier = "dpop-verifier-0123456789-abcdefghijklmnopqrstuvwxyz"
	reg := registerSPA(t, op, admin, redirect)
	session, err := env.Login(admin.ConsoleClientID, admin.Username, admin.Password)
	require.NoError(t, err)

	newKey := func() *ecdsa.PrivateKey {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		require.NoError(t, err)
		return key
	}
	key, other := newKey(), newKey()
	b64 := base64.RawURLEncoding.EncodeToString
	sum := sha256.Sum256([]byte(fmt.Sprintf(`{"crv":"P-256","kty":"EC","x":"%s","y":"%s"}`,
		b64(key.X.FillBytes(make([]byte, 32))), b64(key.Y.FillBytes(make([]byte, 32))))))
	jkt := b64(sum[:])

	post := func(path string, form url.Values, signer *ecdsa.PrivateKey) (int, map[string]any) {
		t.Helper()
		target := env.Public.URL + "/api/v1/oauth/" + path
		req, err := http.NewRequest(http.MethodPost, target, strings.NewReader(form.Encode()))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if signer != nil {
			req.Header.Set("DPoP", dpopProof(t, signer, http.MethodPost, target, ""))
		}
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		raw, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		var out map[string]any
		require.NoError(t, json.Unmarshal(raw, &out), string(raw))
		return resp.StatusCode, out
	}
	// userinfo calls the resource with that many valid proofs of the bound key.
	userinfo := func(token string, proofs int) int {
		t.Helper()
		target := env.Public.URL + "/api/v1/oauth/userinfo"
		req, err := http.NewRequest(http.MethodGet, target, nil)
		require.NoError(t, err)
		req.Header.Set("Authorization", "DPoP "+token)
		for range proofs {
			req.Header.Add("DPoP", dpopProof(t, key, http.MethodGet, target, "", token))
		}
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		resp.Body.Close()
		return resp.StatusCode
	}
	params := func(extra url.Values) url.Values {
		q := url.Values{"response_type": {"code"}, "client_id": {reg.ClientID}, "redirect_uri": {redirect}, "scope": {"openid"},
			"state": {"s"}, "code_challenge": {crypto.GeneratePKCEChallenge(verifier)}, "code_challenge_method": {"S256"}}
		for k, v := range extra {
			q[k] = v
		}
		return q
	}
	consented := 0
	authorize := func(q url.Values) string {
		t.Helper()
		status, body, err := harness.Do(http.MethodGet, env.Public.URL+"/api/v1/oauth/authorize?"+q.Encode(), session, nil)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, status, string(body))
		var out struct {
			RedirectURI      string `json:"redirect_uri"`
			ConsentChallenge string `json:"consent_challenge"`
		}
		require.NoError(t, json.Unmarshal(unwrap(body), &out))
		if out.ConsentChallenge != "" {
			consented++
			status, body, err = harness.Do(http.MethodPost, env.Public.URL+"/api/v1/oauth/consent", session,
				map[string]any{"challenge_id": out.ConsentChallenge, "approved": true})
			require.NoError(t, err)
			require.Equal(t, http.StatusOK, status, string(body))
			require.NoError(t, json.Unmarshal(unwrap(body), &out))
		}
		back, err := url.Parse(out.RedirectURI)
		require.NoError(t, err)
		require.NotEmpty(t, back.Query().Get("code"), out.RedirectURI)
		return back.Query().Get("code")
	}
	pushed := func(form url.Values, signer *ecdsa.PrivateKey) string {
		t.Helper()
		status, out := post("par", form, signer)
		require.Equal(t, http.StatusCreated, status, "%v", out)
		return authorize(url.Values{"client_id": {reg.ClientID}, "request_uri": {out["request_uri"].(string)}})
	}

	for _, tc := range []struct {
		name string
		code func() string
	}{
		{"authorize parameter", func() string { return authorize(params(url.Values{"dpop_jkt": {jkt}})) }},
		{"authorize parameter, consent already given", func() string { return authorize(params(url.Values{"dpop_jkt": {jkt}})) }},
		{"pushed parameter", func() string { return pushed(params(url.Values{"dpop_jkt": {jkt}}), nil) }},
		{"proof on the push", func() string { return pushed(params(nil), key) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			form := url.Values{"grant_type": {"authorization_code"}, "code": {tc.code()}, "redirect_uri": {redirect},
				"client_id": {reg.ClientID}, "code_verifier": {verifier}}
			for name, signer := range map[string]*ecdsa.PrivateKey{"no proof": nil, "another key": other} {
				status, out := post("token", form, signer)
				assert.Equal(t, http.StatusBadRequest, status, name)
				assert.Equal(t, "invalid_grant", out["error"], name)
			}
			status, out := post("token", form, key)
			require.Equal(t, http.StatusOK, status, "%v", out)
			assert.Equal(t, "DPoP", out["token_type"])
			assert.Equal(t, http.StatusOK, userinfo(out["access_token"].(string), 1), "one proof")
			assert.Equal(t, http.StatusUnauthorized, userinfo(out["access_token"].(string), 2), "two proofs")
		})
	}

	assert.Equal(t, 1, consented, "one code comes from the consent screen, the rest do not")

	t.Run("proof and dpop_jkt of different keys", func(t *testing.T) {
		status, out := post("par", params(url.Values{"dpop_jkt": {jkt}}), other)
		assert.Equal(t, http.StatusBadRequest, status)
		assert.Equal(t, "invalid_dpop_proof", out["error"])
	})
	// RFC 9449 §4.3: one proof per request; two valid ones are refused, not the
	// first one used.
	t.Run("two proofs", func(t *testing.T) {
		for path, form := range map[string]url.Values{
			"par":   params(nil),
			"token": {"grant_type": {"refresh_token"}, "refresh_token": {"x"}, "client_id": {reg.ClientID}},
		} {
			target := env.Public.URL + "/api/v1/oauth/" + path
			req, err := http.NewRequest(http.MethodPost, target, strings.NewReader(form.Encode()))
			require.NoError(t, err)
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Add("DPoP", dpopProof(t, key, http.MethodPost, target, ""))
			req.Header.Add("DPoP", dpopProof(t, key, http.MethodPost, target, ""))
			resp, err := http.DefaultClient.Do(req)
			require.NoError(t, err)
			raw, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			assert.Equal(t, http.StatusBadRequest, resp.StatusCode, path)
			assert.Contains(t, string(raw), "invalid_dpop_proof", path)
		}
	})
	t.Run("malformed dpop_jkt", func(t *testing.T) {
		status, out := post("par", params(url.Values{"dpop_jkt": {"short"}}), nil)
		assert.Equal(t, http.StatusBadRequest, status)
		assert.Equal(t, "invalid_request", out["error"])
	})
}
