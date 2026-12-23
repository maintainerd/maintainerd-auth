package database

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestEscapeLike(t *testing.T) {
	assert.Equal(t, `plain`, EscapeLike("plain"))
	assert.Equal(t, `100\%`, EscapeLike("100%"))
	assert.Equal(t, `a\_b`, EscapeLike("a_b"))
	assert.Equal(t, `c:\\dir`, EscapeLike(`c:\dir`))
	assert.Equal(t, `\\\%\_`, EscapeLike(`\%_`))
}

func TestApplySearch_Statement(t *testing.T) {
	dry, err := gorm.Open(postgres.New(postgres.Config{DSN: "host=localhost", PreferSimpleProtocol: true}),
		&gorm.Config{DryRun: true, DisableAutomaticPing: true, Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Skipf("dry-run dialector unavailable: %v", err)
	}
	type row struct{ Name, Description string }
	build := func(term *string) *gorm.DB {
		q := dry.Model(&row{}).Where("tenant_id = ?", 7)
		return ApplySearch(q, term, "name", "description").Find(&[]row{})
	}

	t.Run("ORs every column inside one group that ANDs with the other filters", func(t *testing.T) {
		term := "Ab_%"
		stmt := build(&term).Statement
		sql := stmt.SQL.String()
		assert.Contains(t, sql, `tenant_id = $1 AND ((LOWER(name) LIKE $2 ESCAPE '\' OR LOWER(description) LIKE $3 ESCAPE '\'))`)
		assert.Equal(t, []any{7, `%ab\_\%%`, `%ab\_\%%`}, stmt.Vars, "the term is bound, lower-cased and escaped")
		assert.NotContains(t, sql, "Ab_%", "the term is never interpolated")
	})
	t.Run("nil, empty and column-less searches add nothing", func(t *testing.T) {
		empty := ""
		for _, term := range []*string{nil, &empty} {
			assert.NotContains(t, build(term).Statement.SQL.String(), "LIKE")
		}
		x := "x"
		q := ApplySearch(dry.Model(&row{}), &x).Find(&[]row{})
		assert.False(t, strings.Contains(q.Statement.SQL.String(), "LIKE"))
	})
}

// The search matches any column and treats % and _ literally. Opt-in, like the
// other real-database tests:
//
//	MIGCHECK_DSN="host=... dbname=<throwaway>" go test ./internal/platform/database/ -run RealDB
func TestApplySearch_RealDB(t *testing.T) {
	dsn := os.Getenv("MIGCHECK_DSN")
	if dsn == "" {
		t.Skip("MIGCHECK_DSN not set")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	require.NoError(t, db.Exec(`CREATE TEMP TABLE search_probe (id int, name text, description text)`).Error)
	require.NoError(t, db.Exec(`INSERT INTO search_probe VALUES
		(1,'alpha','first'),(2,'beta','mentions ALPHA'),(3,'100% done',''),(4,'1000 done',''),(5,'a_b',''),(6,'axb','')`).Error)
	// A pooled connection would not see the TEMP table; pin one.
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)

	ids := func(term string) []int {
		var out []int
		require.NoError(t, ApplySearch(db.WithContext(context.Background()).Table("search_probe"), &term, "name", "description").
			Order("id").Pluck("id", &out).Error)
		return out
	}
	assert.Equal(t, []int{1, 2}, ids("alpha"), "matches the name or the description, any case")
	assert.Equal(t, []int{3}, ids("0%"), "% is a literal percent, not a wildcard")
	assert.Equal(t, []int{5}, ids("a_b"), "_ is a literal underscore, not a single-character wildcard")
	assert.Empty(t, ids("nothing-like-this"))
}
