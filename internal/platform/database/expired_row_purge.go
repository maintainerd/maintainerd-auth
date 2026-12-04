package database

import "time"

// ExpiredRowPurge deletes one table's expired rows. The table's owner domain
// provides it from its own repository, so a cleanup job never touches a table
// it does not own (ARC-004).
type ExpiredRowPurge struct {
	Table string
	Purge func(now time.Time) (int64, error)
}
