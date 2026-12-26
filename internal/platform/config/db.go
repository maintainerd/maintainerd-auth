package config

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/retry"
	"github.com/uptrace/opentelemetry-go-extra/otelgorm"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// slowQueryThreshold is the duration above which a statement is logged.
const slowQueryThreshold = 200 * time.Millisecond

// newGormLogger sends GORM's failed and slow statements to the server's own
// logger. GORM's default writes plain text to stdout with the bound values in
// it, so emails and token hashes bypassed the PII redaction (PLT-057).
func newGormLogger(l *slog.Logger) gormlogger.Interface {
	return statementLogger{gormlogger.NewSlogLogger(l, gormlogger.Config{
		LogLevel:                  gormlogger.Warn,
		SlowThreshold:             slowQueryThreshold,
		IgnoreRecordNotFoundError: true, // a miss is an answer, not a fault
		ParameterizedQueries:      true,
	})}
}

// statementLogger leaves out the failures that are an answer to the caller, not
// a fault: a unique index refusing a duplicate, and a caller that hung up.
type statementLogger struct{ gormlogger.Interface }

func (l statementLogger) LogMode(level gormlogger.LogLevel) gormlogger.Interface {
	return statementLogger{l.Interface.LogMode(level)}
}

func (l statementLogger) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	if errors.Is(err, gorm.ErrDuplicatedKey) || errors.Is(err, context.Canceled) {
		err = nil
	}
	l.Interface.Trace(ctx, begin, fc, err)
}

// ParamsFilter is what keeps bound values out of the statement; embedding the
// interface alone would lose it.
func (l statementLogger) ParamsFilter(ctx context.Context, sql string, params ...any) (string, []any) {
	return sql, nil
}

// InitDB opens a connection to the PostgreSQL database, waits for it to be
// reachable (retrying with exponential backoff), enforces SSL in production,
// applies connection-pool limits, and registers the OTel plugin.
func InitDB(ctx context.Context) (*gorm.DB, error) {
	if err := checkDBSSLMode(AppEnv, DBSSLMode); err != nil {
		return nil, err
	}

	// gorm.Open with the postgres driver is lazy — it does not dial the server.
	// The actual connection attempt happens on the first Ping or query.
	// TranslateError maps driver-specific errors onto gorm's portable sentinels
	// (ErrDuplicatedKey, ErrForeignKeyViolated). Without it a unique-index
	// violation reaches the transport layer untyped and becomes a 500 — every
	// table with a unique index depends on this to return 409 instead.
	db, err := gorm.Open(postgres.Open(GetDBConnectionString()), &gorm.Config{TranslateError: true, Logger: newGormLogger(slog.Default())}) // nosemgrep
	if err != nil {
		return nil, fmt.Errorf("failed to open database driver: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("failed to get underlying sql.DB: %w", err)
	}

	// Apply pool limits before the ping attempts so they are active from the
	// first connection the pool establishes.
	sqlDB.SetMaxOpenConns(DBMaxOpenConns)
	sqlDB.SetMaxIdleConns(DBMaxIdleConns)
	sqlDB.SetConnMaxLifetime(time.Duration(DBConnMaxLifetimeSec) * time.Second)
	sqlDB.SetConnMaxIdleTime(90 * time.Second)

	if err := retry.WithBackoff(ctx, "postgres", 10, 2*time.Second, func() error {
		pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		return sqlDB.PingContext(pingCtx)
	}); err != nil {
		return nil, fmt.Errorf("failed to connect to database: %w", err)
	}

	if err := db.Use(otelgorm.NewPlugin()); err != nil {
		return nil, fmt.Errorf("failed to register otelgorm plugin: %w", err)
	}

	slog.InfoContext(ctx, "Database connected",
		"max_open_conns", DBMaxOpenConns,
		"max_idle_conns", DBMaxIdleConns,
		"conn_max_lifetime_sec", DBConnMaxLifetimeSec,
		"statement_timeout_ms", DBStatementTimeoutMs,
	)
	return db, nil
}

// checkDBSSLMode refuses, in production, the sslmodes that can fall back to
// plaintext under an active attacker (disable, allow, prefer). "require"
// encrypts without verifying the server certificate: allowed, but warned about;
// verify-full is the setting to use (PLT-020).
func checkDBSSLMode(appEnv, mode string) error {
	if appEnv != EnvProduction {
		return nil
	}
	switch mode {
	case "verify-full", "verify-ca":
		return nil
	case "require":
		slog.Warn("DB_SSLMODE=require encrypts but does not verify the database certificate; use verify-full in production")
		return nil
	default:
		return fmt.Errorf("DB_SSLMODE=%q can fall back to plaintext; production needs verify-full (or verify-ca / require)", mode)
	}
}

func GetDBConnectionString() string {
	// Every value is quoted and escaped: a generated password containing a
	// space, quote or backslash broke the keyword/value DSN (PLT-020). The
	// `options` value has a space, so it needs the quotes anyway.
	return fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=%s options=%s",
		dsnQuote(DBHost), dsnQuote(DBPort), dsnQuote(DBUser), dsnQuote(DBPassword), dsnQuote(DBName), dsnQuote(DBSSLMode),
		dsnQuote(fmt.Sprintf("-c statement_timeout=%d", DBStatementTimeoutMs)),
	)
}

// dsnQuote single-quotes a libpq keyword/value DSN value, escaping \ and '.
func dsnQuote(v string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(v) + "'"
}
