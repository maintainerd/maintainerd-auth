package database

import (
	"context"

	"gorm.io/gorm"
)

type txKey struct{}

type afterCommitKey struct{}

// RunInTx runs fn in one transaction and hands it a context that carries the
// transaction, so every repository reached through Conn joins it (ADR-0005).
// A ctx that already carries a transaction reuses it: fn's error then rolls
// back the outer transaction. fn's error, or a panic, rolls back; nil commits.
// Once the outermost transaction commits, the AfterCommit hooks run in order.
func RunInTx(ctx context.Context, db *gorm.DB, fn func(ctx context.Context) error) error {
	if _, ok := ctx.Value(txKey{}).(*gorm.DB); ok {
		return fn(ctx)
	}
	var hooks []func()
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txCtx := context.WithValue(context.WithValue(ctx, txKey{}, tx), afterCommitKey{}, &hooks)
		return fn(txCtx)
	})
	if err == nil {
		for _, h := range hooks {
			h()
		}
	}
	return err
}

// AfterCommit runs fn once the transaction ctx carries has committed, or at
// once when ctx carries none. A rolled-back transaction drops fn, so a fact
// that only holds if the write landed (an audit row exists) is never claimed
// for a write that did not.
func AfterCommit(ctx context.Context, fn func()) {
	if hooks, ok := ctx.Value(afterCommitKey{}).(*[]func()); ok {
		*hooks = append(*hooks, fn)
		return
	}
	fn()
}

// WithoutTx returns ctx without the transaction RunInTx put in it, so a read
// made with it (a process-wide cache fill) neither joins nor can abort the
// caller's transaction.
func WithoutTx(ctx context.Context) context.Context {
	return context.WithValue(context.WithValue(ctx, txKey{}, nil), afterCommitKey{}, nil)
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
