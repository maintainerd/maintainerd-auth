//go:build integration

package integration_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// maxRefreshStatements is what one refresh grant may send, BEGIN and COMMIT not
// counted (GORM does not report them). It may only go down (DAT-028).
const maxRefreshStatements = 13

// TestRefreshGrant_StatementCount pins what one refresh costs the database: it is
// most of the traffic of a fleet of single-page apps, and every round trip is CPU
// on both sides (DAT-028).
func TestRefreshGrant_StatementCount(t *testing.T) {
	clientID, refreshToken := refreshableTokens(t, "https://statements.external.test/callback")
	env.ClearIPRateLimits()

	all := env.Statements.Record(func() {
		status, body, err := harness.Do(http.MethodPost, env.Public.URL+"/api/v1/oauth/token", "", url.Values{
			"grant_type": {"refresh_token"}, "refresh_token": {refreshToken}, "client_id": {clientID},
		})
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, status, string(body))
	})

	// The background workers share the pool: keep what a grant can send.
	var sent []string
	for _, sql := range all {
		if !strings.Contains(sql, "outbox") && !strings.Contains(sql, "webhook") && !strings.Contains(sql, "pg_try_advisory") {
			sent = append(sent, sql)
		}
	}
	require.NotEmpty(t, sent)
	assert.LessOrEqual(t, len(sent), maxRefreshStatements, "statements of one refresh:\n%s", strings.Join(sent, "\n"))
}
