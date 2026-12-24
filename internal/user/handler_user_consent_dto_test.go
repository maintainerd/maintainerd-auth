package user

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// IDP-045: a whitespace-only policy_version is refused, and a padded one is stored trimmed.
func TestRecordConsentRequestDTO_Validate_Whitespace(t *testing.T) {
	blank := RecordConsentRequestDTO{ConsentType: "privacy_policy", PolicyVersion: "   "}
	assert.ErrorIs(t, blank.Validate(), errPolicyVersionRequired)

	padded := RecordConsentRequestDTO{ConsentType: "privacy_policy", PolicyVersion: "  v1 "}
	require.NoError(t, padded.Validate())
	assert.Equal(t, "v1", padded.PolicyVersion)
}

// IDP-047: policy_version counts characters (the column is VARCHAR(50)), not bytes.
func TestRecordConsentRequestDTO_Validate_CountsCharacters(t *testing.T) {
	ok := RecordConsentRequestDTO{ConsentType: "privacy_policy", PolicyVersion: strings.Repeat("é", 50)}
	assert.NoError(t, ok.Validate(), "50 two-byte characters fit the column")

	long := RecordConsentRequestDTO{ConsentType: "privacy_policy", PolicyVersion: strings.Repeat("é", 51)}
	assert.ErrorIs(t, long.Validate(), errPolicyVersionTooLong)
}
