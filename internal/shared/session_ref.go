package shared

import "github.com/google/uuid"

// SessionRef names one user_sessions row: whose it is and its public uuid.
// authn owns the table and hands these out (ADR-0005).
type SessionRef struct {
	UserID      int64
	SessionUUID uuid.UUID
}
