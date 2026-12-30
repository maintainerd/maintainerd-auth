package jwt

import (
	"fmt"

	jwtlib "github.com/golang-jwt/jwt/v5"
)

// RefuseCritical refuses a token whose header lists extensions the receiver must
// understand (RFC 7515 §4.1.11). This server implements none and golang-jwt does
// not look at the header, so without this such a token would be read as if the
// extension were not there. Every parser of a token calls it before its key.
func RefuseCritical(t *jwtlib.Token) error {
	if crit, ok := t.Header[jwtlib.HeaderCritical]; ok {
		return fmt.Errorf("token needs unsupported critical extensions: %v", crit)
	}
	return nil
}
