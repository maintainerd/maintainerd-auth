package auditlog

import (
	"unicode/utf8"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
)

const searchTooLongMessage = "Search must be at most 100 characters"

// searchTermAllowed reports whether a free-text search term is within the
// list endpoints' shared bound (counted in characters, not bytes).
func searchTermAllowed(term string) bool {
	return utf8.RuneCountInString(term) <= database.MaxSearchLength
}
