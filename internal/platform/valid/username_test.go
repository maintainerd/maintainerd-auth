package valid

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUsernameCharset(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		value   any
		wantErr bool
	}{
		{"empty string passes (Required handles emptiness)", "", false},
		{"non-string value passes as empty", 42, false},
		{"nil passes as empty", nil, false},
		{"lowercase letters", "alice", false},
		{"uppercase letters", "ALICE", false},
		{"digits", "user123", false},
		{"dot underscore hyphen", "a.b_c-d", false},
		{"an email address", "alice+1@corp.com", false},
		{"other symbols", "a+b!#$^~", false},
		{"at sign that is no email rejected", "al@ice", true},
		{"space rejected", "alice smith", true},
		{"markup rejected", "<b>", true},
		{"unicode letter rejected", "ålice", true},
		{"fullwidth at sign rejected", "alice＠corp.com", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := UsernameCharset(tc.value)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			assert.NoError(t, err)
		})
	}
}

func TestUsername_EmailMustBeOwn(t *testing.T) {
	t.Parallel()
	assert.NoError(t, Username("alice", ""))
	assert.NoError(t, Username("Alice@corp.com", "alice@corp.com"))
	require.Error(t, Username("alice@corp.com", ""), "no email on the account")
	require.Error(t, Username("alice@corp.com", "eve@corp.com"))
	require.Error(t, Username("alice smith", "alice@corp.com"))
}

func TestUsernameLength(t *testing.T) {
	t.Parallel()
	for _, ok := range []string{"", "abc", strings.Repeat("x", 50), strings.Repeat("x", 60) + "@corp.com"} {
		assert.NoError(t, UsernameLength(ok), ok)
	}
	for _, bad := range []string{"ab", strings.Repeat("x", 51), strings.Repeat("x", 250) + "@corp.com"} {
		assert.Error(t, UsernameLength(bad), bad)
	}
}

func TestUsernameFromEmail(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "alice.smith", UsernameFromEmail("Alice.Smith@corp.com"))
	assert.Equal(t, "a_b-c", UsernameFromEmail("a+_b-c@corp.com"), "characters outside the allowlist are dropped")
	long := UsernameFromEmail(strings.Repeat("x", 80) + "@corp.com")
	assert.Len(t, long, MaxUsernameLen)
	for _, in := range []string{"ab@corp.com", "@corp.com", "", "+++@corp.com"} {
		got := UsernameFromEmail(in)
		assert.True(t, strings.HasPrefix(got, "user_"), in)
	}
	assert.Equal(t, "alice", UsernameFromEmail("  alice  "), "no @: the whole input is the local part")
	for _, in := range []string{"x@e2e.test", "Alice@corp.com", "ab@c.d"} {
		require.NoError(t, UsernameCharset(UsernameFromEmail(in)), in)
	}
}

func TestWithUsernameSuffix(t *testing.T) {
	t.Parallel()
	got := WithUsernameSuffix("alice")
	assert.True(t, strings.HasPrefix(got, "alice_"))
	assert.NoError(t, UsernameCharset(got))
	long := WithUsernameSuffix(strings.Repeat("x", MaxUsernameLen))
	assert.LessOrEqual(t, len(long), MaxUsernameLen)
	assert.NotEqual(t, WithUsernameSuffix("alice"), WithUsernameSuffix("alice"))
}
