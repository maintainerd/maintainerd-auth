package shared

// ClientRef is the cross-domain view of a clients row: its owner tenant, its
// status and the public identifier a link carries ("" when it has none). The
// client domain owns the table and hands these out (ADR-0005).
type ClientRef struct {
	ClientID   int64
	TenantID   int64
	Identifier string
	Status     string
}
