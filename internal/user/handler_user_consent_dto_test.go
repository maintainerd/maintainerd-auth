package user

import (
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
