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
		{"at sign rejected (email look-alike)", "alice@corp.com", true},
		{"space rejected", "alice smith", true},
		{"plus rejected", "alice+1", true},
		{"unicode letter rejected", "ålice", true},
		{"fullwidth at sign rejected", "alice＠corp.com", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := UsernameCharset(tc.value)
			if tc.wantErr {
				require.Error(t, err)
				assert.Contains(t, err.Error(), "letters, digits")
				return
			}
			assert.NoError(t, err)
		})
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
