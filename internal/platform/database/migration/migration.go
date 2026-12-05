package migration

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"gorm.io/gorm"
)

// Migration is the SQL one schema migration executes: its statements, in
// order. The runner executes exactly these strings and checksums exactly these
// strings, so what is recorded in schema_migrations is what ran.
type Migration []string

// Checksum is the hex SHA-256 of the migration's statements, in order. Each
// statement is length-prefixed so moving text across a statement boundary
// changes the sum. Go drops '\r' from raw string literals, so a CRLF checkout
// hashes the same as an LF one.
func (m Migration) Checksum() string {
	h := sha256.New()
	for _, stmt := range m {
		_, _ = fmt.Fprintf(h, "%d:%s", len(stmt), stmt) // hash.Hash.Write never returns an error
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Apply executes the statements in order and stops at the first error.
func (m Migration) Apply(db *gorm.DB) error {
	for i, stmt := range m {
		if err := db.Exec(stmt).Error; err != nil {
			return fmt.Errorf("statement %d: %w", i+1, err)
		}
	}
	return nil
}
