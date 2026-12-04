package seeder

import (
	"database/sql/driver"
	"encoding/json"
	"os"
	"reflect"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// jsonEqual matches a driver argument holding JSON equal (ignoring key order
// and whitespace) to want.
type jsonEqual string

func (want jsonEqual) Match(v driver.Value) bool {
	var raw []byte
	switch x := v.(type) {
	case []byte:
		raw = x
	case string:
		raw = []byte(x)
	default:
		return false
	}
	var a, b any
	return json.Unmarshal(raw, &a) == nil && json.Unmarshal([]byte(want), &b) == nil && reflect.DeepEqual(a, b)
}

// UIX-211: an unedited system theme still on an older released default moves
// to the current default; an edited one is not written at all.
func TestRefreshSystemBranding_UpgradesOnlyUneditedSystemThemes(t *testing.T) {
	released, err := os.ReadFile("testdata/branding_default_bd7f46d7.json")
	require.NoError(t, err)
	edited := `{"layout":"split","colors":{"primary":"#7c3aed"}}`

	db, mock := newSeederMockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM "branding" WHERE (is_system = $1 AND name IN ($2,$3,$4)) AND "branding"."deleted_at" IS NULL`)).
		WithArgs(true, "default", "light", "dark").
		WillReturnRows(sqlmock.NewRows([]string{"branding_id", "tenant_id", "name", "is_system", "metadata"}).
			AddRow(int64(1), int64(7), "default", true, released).
			AddRow(int64(2), int64(7), "light", true, []byte(edited)).
			AddRow(int64(3), int64(7), "dark", true, []byte(systemBrandingMetadata("dark"))))
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "branding" SET "metadata"=$1,"updated_at"=$2 WHERE "branding"."deleted_at" IS NULL AND "branding_id" = $3`)).
		WithArgs(jsonEqual(systemBrandingMetadata("default")), sqlmock.AnyArg(), int64(1)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	require.NoError(t, RefreshSystemBranding(db))
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestLegacyRename_UsesSharedDefaults(t *testing.T) {
	for _, legacy := range legacySystemBrandingThemes() {
		assert.NotEmpty(t, legacy.metadata)
		assert.Equal(t, systemBrandingMetadata(legacy.replacementName), legacy.metadata, legacy.name)
	}
}
