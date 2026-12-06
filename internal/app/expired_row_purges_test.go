package app

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// ARC-004 / ARC-014: the cleanup runner's purges, oauth's first, come from the
// owners' repositories through the composition root. Every table the runner cleaned
// before the move is still cleaned, in the same way.
func TestExpiredRowPurges_CoverTheOtherDomainsTables(t *testing.T) {
	var tables []string
	for _, p := range expiredRowPurges(initRepos(nil, nil), nil) {
		assert.NotNil(t, p.Purge, p.Table)
		tables = append(tables, p.Table)
	}
	assert.Equal(t, []string{
		"oauth_authorization_codes",
		"oauth_refresh_tokens",
		"oauth_consent_challenges",
		"oauth_par_requests",
		"oauth_ciba_requests",
		"oauth_device_codes",
		"oauth_authorize_requests",
		"oauth_token_revocations",
		"oauth_dpop_nonces",
		"oauth_broker_sessions",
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
