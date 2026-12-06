package shared

import "time"

// SessionAuthContext is what a login established for a browser session: when
// it happened and by which factors. authn owns user_sessions and fills it;
// oauth reads it to stamp acr/amr/auth_time on tokens (ADR-0005).
type SessionAuthContext struct {
	ACR      string
	AMR      []string
	AuthTime time.Time
}
