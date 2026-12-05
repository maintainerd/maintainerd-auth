package app

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// ARC-004: the cleanup runner's non-oauth purges come from the owners'
// repositories through the composition root. Every table the runner cleaned
// before the move is still cleaned, in the same way.
func TestExpiredRowPurges_CoverTheOtherDomainsTables(t *testing.T) {
	var tables []string
	for _, p := range expiredRowPurges(initRepos(nil, nil), nil) {
		assert.NotNil(t, p.Purge, p.Table)
		tables = append(tables, p.Table)
	}
	assert.Equal(t, []string{
		"user_tokens",
		"user_otps",
		"invites",
		"webauthn_challenges",
		"account_link_requests",
		"user_sessions",
		"user_trusted_devices",
		"user_lockouts (reset)",
		"user_lockouts (stale)",
		"account_link_requests",
	}, tables)
}
