package notifier

import (
	"errors"

	"gorm.io/gorm"
)

// firstOrNil runs q for one row: nil, nil when there is none.
func firstOrNil[T any](q *gorm.DB) (*T, error) {
	var row T
	if err := q.First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}
