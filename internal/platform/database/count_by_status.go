package database

import "gorm.io/gorm"

// CountByStatus counts the rows of query, only those whose column equals
// status when status is not "". column is a constant from the repository.
func CountByStatus(query *gorm.DB, column, status string) (int64, error) {
	if status != "" {
		query = query.Where(column+" = ?", status)
	}
	var n int64
	err := query.Count(&n).Error
	return n, err
}
