package database

import "gorm.io/gorm"

// CleanupBatchSize bounds each cleanup DELETE so one run never holds a long
// lock or writes one huge WAL burst on a hot table.
const CleanupBatchSize = 10000

// DeleteInBatches hard-deletes the rows of model matching where, at most
// batchSize per statement, and returns how many went. Postgres has no
// DELETE ... LIMIT and GORM silently drops Limit() on a delete, so each batch is
// bounded by a primary-key subquery. Unscoped: an expired ephemeral row is
// removed, not soft-deleted and re-scanned forever (DAT-008).
func DeleteInBatches(db *gorm.DB, model any, pk string, batchSize int, where string, args ...any) (int64, error) {
	var total int64
	for {
		batch := db.Unscoped().Model(model).Select(pk).Where(where, args...).Limit(batchSize)
		result := db.Unscoped().Where(pk+" IN (?)", batch).Delete(model)
		if result.Error != nil {
			return total, result.Error
		}
		total += result.RowsAffected
		if result.RowsAffected < int64(batchSize) {
			return total, nil
		}
	}
}
