package shared

import "github.com/google/uuid"

// PersonRef names a user in another package's list, such as the sign-in log.
type PersonRef struct {
	UserID   int64     `gorm:"column:user_id" json:"-"`
	UserUUID uuid.UUID `gorm:"column:user_uuid" json:"user_id"`
	Name     string    `gorm:"column:name" json:"name"`
	// Login is the email, or the username of an account without one.
	Login string `gorm:"column:login" json:"login"`
}
