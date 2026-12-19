package shared

// APIPermissionRef is a permission as another domain grants it: the API it
// belongs to and the name the escalation guard checks. iam owns the table and
// hands these out (ADR-0005).
type APIPermissionRef struct {
	PermissionID int64
	APIID        int64
	Name         string
}
