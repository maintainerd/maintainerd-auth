package shared

import (
	"testing"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/stretchr/testify/assert"
)

func TestNotBlank(t *testing.T) {
	blank, text := "   ", "x"
	cases := []struct {
		name    string
		value   any
		wantErr bool
	}{
		{"empty", "", true},
		{"spaces", "        ", true},
		{"tab and newline", "\t\n", true},
		{"text", "x", false},
		{"padded text", "  x  ", false},
		{"nil pointer", (*string)(nil), false},
		{"blank pointer", &blank, true},
		{"text pointer", &text, false},
		{"non string", 42, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := validation.Validate(c.value, NotBlank("must not be blank"))
			if c.wantErr {
				assert.EqualError(t, err, "must not be blank")
			} else {
				assert.NoError(t, err)
			}
		})
	}
}
