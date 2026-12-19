package shared

// ServiceRef is the cross-domain view of a services row that a client binds
// to: its id, status and whether setup owns it. The iam domain owns the table
// and hands these out (ADR-0005).
type ServiceRef struct {
	ServiceID int64
	Status    string
	IsSystem  bool
}
