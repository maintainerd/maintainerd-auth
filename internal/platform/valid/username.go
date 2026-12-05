package valid

import "errors"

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
