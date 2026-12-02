package oauth

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"gorm.io/gorm"
)

// A redirect/logout URI deleted in the console is a soft delete. The
// projection must carry DeletedAt or GORM never adds the scope, and the
// removed URI keeps passing /authorize, PAR and end-session (DAT-004).
func TestClientURIProjection_ExcludesSoftDeletedRows(t *testing.T) {
	db, _ := newMockDB(t)
	stmt := db.Session(&gorm.Session{DryRun: true}).
		Where("client_id = ?", 7).Find(&[]ClientURI{}).Statement
	assert.Contains(t, stmt.SQL.String(), `"client_uris"."deleted_at" IS NULL`)
}
