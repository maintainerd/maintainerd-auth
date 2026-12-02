package config

import (
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetDBConnectionString(t *testing.T) {
	origHost := DBHost
	origPort := DBPort
	origUser := DBUser
	origPass := DBPassword
	origName := DBName
	origSSL := DBSSLMode
	origTimeout := DBStatementTimeoutMs
	t.Cleanup(func() {
		DBHost = origHost
		DBPort = origPort
		DBUser = origUser
		DBPassword = origPass
		DBName = origName
		DBSSLMode = origSSL
		DBStatementTimeoutMs = origTimeout
	})

	DBHost = "db.example.com"
	DBPort = "5432"
	DBUser = "admin"
	DBPassword = "s3cret"
	DBName = "mydb"
	DBSSLMode = "require"
	DBStatementTimeoutMs = 30000

	got := GetDBConnectionString()
	assert.Equal(t, "host='db.example.com' port='5432' user='admin' password='s3cret' dbname='mydb' sslmode='require' options='-c statement_timeout=30000'", got)

	// PLT-020: a generated password with a space, quote and backslash must reach
	// the driver intact (it used to split the DSN).
	DBPassword = `p a'ss\word`
	cfg, err := pgconn.ParseConfig(GetDBConnectionString())
	require.NoError(t, err)
	assert.Equal(t, `p a'ss\word`, cfg.Password)
	assert.Equal(t, "mydb", cfg.Database)
	assert.Equal(t, "-c statement_timeout=30000", cfg.RuntimeParams["options"])
}

// PLT-020: production refuses sslmodes that can fall back to plaintext.
func TestCheckDBSSLMode(t *testing.T) {
	for _, mode := range []string{"disable", "allow", "prefer", ""} {
		assert.Error(t, checkDBSSLMode("production", mode), mode)
	}
	for _, mode := range []string{"verify-full", "verify-ca", "require"} {
		assert.NoError(t, checkDBSSLMode("production", mode), mode)
	}
	assert.NoError(t, checkDBSSLMode("development", "disable"))
}
