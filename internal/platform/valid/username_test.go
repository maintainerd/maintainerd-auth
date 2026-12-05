package valid

import (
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
