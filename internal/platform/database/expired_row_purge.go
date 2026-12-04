package database

import (
	"context"
	"time"
)

// ExpiredRowPurge deletes one table's expired rows. The table's owner domain
// provides it from its own repository, so a cleanup job never touches a table
// it does not own (ARC-004). Purge runs on the runner's ctx, so shutdown
// cancels an in-flight delete (DAT-012).
type ExpiredRowPurge struct {
	Table string
	Purge func(ctx context.Context, now time.Time) (int64, error)
}
