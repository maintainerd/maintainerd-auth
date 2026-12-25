//go:build integration

package integration_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm/logger"

	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// maxRefreshStatements is what one refresh grant may send, BEGIN and COMMIT not
// counted (GORM does not report them). It may only go down (DAT-028).
const maxRefreshStatements = 13

// statementLog records every statement GORM sends.
type statementLog struct {
	logger.Interface
	mu   sync.Mutex
	sent []string
}

func (l *statementLog) LogMode(logger.LogLevel) logger.Interface { return l }

func (l *statementLog) Trace(_ context.Context, _ time.Time, fc func() (string, int64), _ error) {
	sql, _ := fc()
	l.mu.Lock()
	l.sent = append(l.sent, strings.Join(strings.Fields(sql), " "))
	l.mu.Unlock()
}

// TestRefreshGrant_StatementCount pins what one refresh costs the database: it is
// most of the traffic of a fleet of single-page apps, and every round trip is CPU
// on both sides (DAT-028).
func TestRefreshGrant_StatementCount(t *testing.T) {
	clientID, refreshToken := refreshableTokens(t, "https://statements.external.test/callback")
	env.ClearIPRateLimits()

	rec := &statementLog{Interface: logger.Discard}
	previous := env.DB.Logger
	env.DB.Logger = rec
	t.Cleanup(func() { env.DB.Logger = previous })
	status, body, err := harness.Do(http.MethodPost, env.Public.URL+"/api/v1/oauth/token", "", url.Values{
		"grant_type": {"refresh_token"}, "refresh_token": {refreshToken}, "client_id": {clientID},
	})
	env.DB.Logger = previous
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status, string(body))

	rec.mu.Lock()
	defer rec.mu.Unlock()
	// The background workers share the pool: keep what a grant can send.
	var sent []string
	for _, sql := range rec.sent {
		if !strings.Contains(sql, "outbox") && !strings.Contains(sql, "webhook") && !strings.Contains(sql, "pg_try_advisory") {
			sent = append(sent, sql)
		}
	}
	require.NotEmpty(t, sent)
	assert.LessOrEqual(t, len(sent), maxRefreshStatements, "statements of one refresh:\n%s", strings.Join(sent, "\n"))
}
