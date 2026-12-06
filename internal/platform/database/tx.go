package database

import (
	"context"

	"gorm.io/gorm"
)

type txKey struct{}

// RunInTx runs fn in one transaction and hands it a context that carries the
// transaction, so every repository reached through Conn joins it (ADR-0005).
// A ctx that already carries a transaction reuses it: fn's error then rolls
// back the outer transaction. fn's error, or a panic, rolls back; nil commits.
func RunInTx(ctx context.Context, db *gorm.DB, fn func(ctx context.Context) error) error {
	if _, ok := ctx.Value(txKey{}).(*gorm.DB); ok {
		return fn(ctx)
	}
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(context.WithValue(ctx, txKey{}, tx))
	})
}

// Conn returns the handle a repository uses for ctx, bound to ctx. A db that is
// already a transaction (a repository built with WithTx) is kept; otherwise the
// transaction RunInTx put in ctx wins, and db is the fallback.
func Conn(ctx context.Context, db *gorm.DB) *gorm.DB {
	if !isTx(db) {
		if tx, ok := ctx.Value(txKey{}).(*gorm.DB); ok {
			return tx.WithContext(ctx)
		}
	}
	return db.WithContext(ctx)
}

func isTx(db *gorm.DB) bool {
	if db.Statement == nil {
		return false
	}
	_, ok := db.Statement.ConnPool.(gorm.TxCommitter)
	return ok
}
