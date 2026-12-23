package valid

import (
	"errors"
	"strings"

	"github.com/google/uuid"
)

// Username length bounds shared by every path that creates or derives one.
const (
	MinUsernameLen = 3
	MaxUsernameLen = 50
)

// UsernameFromEmail derives a username that satisfies UsernameCharset from an
// email address: the lower-cased local part with every character outside the
// allowlist dropped, at most MaxUsernameLen long. An address whose local part
// leaves fewer than MinUsernameLen characters gets a random "user_xxxxxxxx".
// Hosted sign-up, invitation acceptance and first-run setup identify a person
// by email, so none of them asks for a username (AUN-023); the sign-in accepts
// the email as typed, so the derived name is never something the person has to
// know. The caller makes it unique (WithUsernameSuffix).
func UsernameFromEmail(email string) string {
	local, _, _ := strings.Cut(strings.TrimSpace(email), "@")
	var b strings.Builder
	for _, r := range strings.ToLower(local) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '.', r == '_', r == '-':
			b.WriteRune(r)
		}
		if b.Len() == MaxUsernameLen {
			break
		}
	}
	if b.Len() < MinUsernameLen {
		return "user_" + uuid.NewString()[:8]
	}
	return b.String()
}

// WithUsernameSuffix returns base with a short random suffix, still within
// MaxUsernameLen, for when base is already taken.
func WithUsernameSuffix(base string) string {
	if len(base) > MaxUsernameLen-7 {
		base = base[:MaxUsernameLen-7]
	}
	return base + "_" + uuid.NewString()[:6]
}

// UsernameCharset rejects a username that could be mistaken for an email
// address at login time. It is the one rule for registration (authn) and
// rename/create (user), ARC-005: a rule enforced at only one of them is
// bypassed through the other.
//
// authn.findLoginUser resolves the USERNAME column first and only falls back to
// email, and the two columns carry separate uniqueness indexes. Without this
// rule Mallory could register or rename to "alice@corp.com": nothing collides,
// but Alice's own email login then resolves to Mallory's row and Alice is locked
// out for good. The allowlist (letters, digits, dot, underscore, hyphen)
// excludes '@' by construction rather than banning one character an encoding
// trick could smuggle past.
//
// Use with validation.By; an empty value passes (Required handles emptiness).
func UsernameCharset(value any) error {
	s, _ := value.(string)
	if s == "" {
		return nil
	}
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '.' || r == '_' || r == '-':
		default:
			return errors.New("username may only contain letters, digits, and . _ -")
		}
	}
	return nil
}
