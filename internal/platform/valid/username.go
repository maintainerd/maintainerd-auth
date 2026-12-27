package valid

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Username length bounds shared by every path that creates or derives one.
const (
	MinUsernameLen = 3
	MaxUsernameLen = 50
	maxEmailLen    = 254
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

// UsernameCharset is the format of a username: letters, digits and
// . _ - + ! # $ ^ ~, or an email address. It is the one rule for registration
// (authn) and rename/create (user), ARC-005: a rule enforced at only one of
// them is bypassed through the other. Which address an email-shaped username
// may be is UsernameOwnsEmail's half of the rule; Username applies both.
//
// Use with validation.By; an empty value passes (Required handles emptiness).
func UsernameCharset(value any) error {
	s, _ := value.(string)
	if strings.Contains(s, "@") {
		if !IsValidEmail(s) {
			return errors.New("a username with an @ must be a valid email address")
		}
		return nil
	}
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case strings.ContainsRune("._-+!#$^~", r):
		default:
			return errors.New("username may only contain letters, digits, and . _ - + ! # $ ^ ~, or be your email address")
		}
	}
	return nil
}

// UsernameLength bounds a username: MinUsernameLen to MaxUsernameLen, or an
// email address of any valid length. Use with validation.By.
func UsernameLength(value any) error {
	s, _ := value.(string)
	n := utf8.RuneCountInString(s)
	if s == "" || (n > MaxUsernameLen && strings.Contains(s, "@") && n <= maxEmailLen) {
		return nil
	}
	if n < MinUsernameLen || n > MaxUsernameLen {
		return fmt.Errorf("the length must be between %d and %d", MinUsernameLen, MaxUsernameLen)
	}
	return nil
}

// UsernameOwnsEmail refuses an email-shaped username that is not the account's
// own email (IDP-013, IDP-051). Someone holding "alice@corp.com" as a username
// could capture Alice's login or pass for her in apps that show the username.
// chk_users_username_own_email enforces the same in the database.
func UsernameOwnsEmail(username, email string) error {
	if strings.Contains(username, "@") && !strings.EqualFold(username, email) {
		return errors.New("a username that is an email address must be the account's own email")
	}
	return nil
}

// Username is the whole rule for an account with this email.
func Username(username, email string) error {
	if err := UsernameCharset(username); err != nil {
		return err
	}
	return UsernameOwnsEmail(username, email)
}
