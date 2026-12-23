package shared

import "github.com/google/uuid"

// WorkloadClientRef is the cross-domain view of the clients row a workload
// identity federation maps to: what the keyless token exchange needs to decide
// and to mint. The client domain owns the table and hands these out
// (ADR-0005).
type WorkloadClientRef struct {
	ClientID   int64
	ClientUUID uuid.UUID
	TenantID   int64
	// Identifier is the public client_id, "" when the client has none.
	Identifier     string
	Status         string
	AccessTokenTTL *int
	// AllowedScopes is the client's own scope allow-list, the one /oauth/token
	// enforces.
	AllowedScopes []string
	// ServiceID is the service principal the client is bound to, nil when none.
	ServiceID *int64
}

// ClientLogoutTarget is the cross-domain view of a relying party's back-channel
// logout registration: the client's public identifier and its logout URI.
type ClientLogoutTarget struct {
	ClientID   int64
	Identifier string
	LogoutURI  string
}
