package valid

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestIsValidEmail(t *testing.T) {
	tests := []struct {
		name  string
		email string
		want  bool
	}{
		{"valid simple", "user@example.com", true},
		{"valid with subdomain", "user@mail.example.com", true},
		{"valid with plus", "user+tag@example.com", true},
		{"empty", "", false},
		{"missing at", "userexample.com", false},
		{"missing domain", "user@", false},
		{"missing tld", "user@example", false},
		{"too long", string(make([]byte, 255)), false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, IsValidEmail(tc.email))
		})
	}
}

func TestIsValidPhoneNumber(t *testing.T) {
	tests := []struct {
		name  string
		phone string
		want  bool
	}{
		{"valid international", "+12345678901", true},
		{"valid local", "1234567", true},
		{"too short", "123", false},
		{"empty", "", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, IsValidPhoneNumber(tc.phone))
		})
	}
}

func TestNormalizePhone(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"display format", "+1 (202) 555-0143", "+12025550143"},
		{"already E.164", "+12025550143", "+12025550143"},
		{"dots and hyphens", "+44 20.7946-0958", "+442079460958"},
		{"national stays national", "202-555-0143", "2025550143"},
		{"surrounding spaces", "  +12025550143 ", "+12025550143"},
		{"empty", "", ""},
		{"plus alone", "+", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, NormalizePhone(tc.in))
		})
	}
}

func TestStoredPhone(t *testing.T) {
	for typed, want := range map[string]string{
		"+63 917 555 0142": "+639175550142",
		"+639175550142":    "+639175550142",
		"123-456 7890":     "1234567890",
		"call 1234567890":  "call 1234567890", // left for the validator to refuse
		"":                 "",
	} {
		if got := StoredPhone(typed); got != want {
			t.Errorf("StoredPhone(%q) = %q, want %q", typed, got, want)
		}
	}
}
