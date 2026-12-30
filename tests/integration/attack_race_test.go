//go:build integration

package integration_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// MFA-A01, PWD-A01: guess many passwords or codes at the same moment. A limit
// that is read before the guess and written after it lets every guess of the
// burst through (CVE-2024-4629 of Keycloak).
func TestAttack_PWD_A01_ParallelPasswordGuesses(t *testing.T) {
	admin, op := operator(t)
	uuid, password := createUser(t, op, fmt.Sprintf("burst-%d", time.Now().UnixNano()%1_000_000_000))
	username := scalar(t, `SELECT username FROM users WHERE user_uuid = ?`, uuid)
	env.ClearIPRateLimits()

	var compared atomic.Int64
	raceN(40, func(i int) {
		_, body, err := harness.Do(http.MethodPost, env.Public.URL+"/api/v1/login?client_id="+url.QueryEscape(admin.ConsoleClientID), "",
			map[string]string{"username": username, "password": fmt.Sprintf("Wrong-Guess-%d!", i)})
		if err == nil && strings.Contains(string(body), "invalid_credentials") {
			compared.Add(1)
		}
	})
	assert.LessOrEqual(t, compared.Load(), int64(security.MaxLoginAttempts), "guesses compared before the account locked")
	_, err := env.Login(admin.ConsoleClientID, username, password)
	assert.ErrorContains(t, err, "account_locked", "and the account is locked afterwards")
}

func TestAttack_MFA_A01_ParallelCodeGuesses(t *testing.T) {
	admin, op := operator(t)
	uuid, password := createUser(t, op, fmt.Sprintf("codeburst-%d", time.Now().UnixNano()%1_000_000_000))
	username := scalar(t, `SELECT username FROM users WHERE user_uuid = ?`, uuid)
	userID := scalarInt(t, `SELECT user_id FROM users WHERE user_uuid = ?`, uuid)
	client := identityClient(t, admin.TenantID)
	token, err := env.Login(client, username, password)
	require.NoError(t, err)
	enrolTOTP(t, token)
	env.ClearIPRateLimits()

	_, body, err := harness.Do(http.MethodPost, env.Public.URL+"/api/v1/login?client_id="+url.QueryEscape(client), "",
		map[string]string{"username": username, "password": password})
	require.NoError(t, err)
	var ch struct {
		Token string `json:"mfa_challenge_token"`
	}
	require.NoError(t, json.Unmarshal(unwrap(body), &ch))
	require.NotEmpty(t, ch.Token, string(body))

	for method, key := range map[string]string{"totp": "totp", "backup_code": "backup_code"} {
		raceN(40, func(i int) {
			_, _, _ = harness.Do(http.MethodPost, env.Public.URL+"/api/v1/login/mfa/verify?client_id="+url.QueryEscape(client), "",
				map[string]string{"mfa_challenge_token": ch.Token, "method": method, "code": fmt.Sprintf("%06d", i)})
		})
		// Every compared guess is counted, so the counter says how many were.
		id := security.RateLimitKey(fmt.Sprintf("%s:%d", key, userID), "verify")
		count, _ := strconv.Atoi(env.Redis.Get(context.Background(), "rl:count:"+id).Val())
		assert.LessOrEqual(t, count, security.MaxLoginAttempts, "%s guesses compared", method)
		env.ClearIPRateLimits()
	}
}

// OAU-A11: send one stolen DPoP proof many times at the same moment.
func TestAttack_OAU_A11_ParallelProofReplay(t *testing.T) {
	a := newAttackApp(t)
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	target := env.Public.URL + "/api/v1/oauth/token"
	send := func(rawURL, method, proof, bearer string, form url.Values) (int, string) {
		req, err := http.NewRequest(method, rawURL, strings.NewReader(form.Encode()))
		if err != nil {
			return 0, err.Error()
		}
		if form != nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		if bearer != "" {
			req.Header.Set("Authorization", "DPoP "+bearer)
		}
		req.Header.Set("DPoP", proof)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return 0, err.Error()
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	env.ClearIPRateLimits()
	status, body := send(target, http.MethodPost, dpopProof(t, key, http.MethodPost, target, ""), "", a.redeem(a.code(t)))
	require.Equal(t, http.StatusOK, status, body)
	var tokens tokenSet
	require.NoError(t, json.Unmarshal([]byte(body), &tokens))

	userinfo := env.Public.URL + "/api/v1/oauth/userinfo"
	most := int64(0)
	for range 5 {
		proof := dpopProof(t, key, http.MethodGet, userinfo, "", tokens.AccessToken)
		var accepted atomic.Int64
		raceN(20, func(int) {
			if status, _ := send(userinfo, http.MethodGet, proof, tokens.AccessToken, nil); status == http.StatusOK {
				accepted.Add(1)
			}
		})
		most = max(most, accepted.Load())
	}
	assert.Equal(t, int64(1), most, "a proof is accepted once")
}
