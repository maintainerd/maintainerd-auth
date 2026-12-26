package shared

import "github.com/google/uuid"

// MutationActor is the principal a management write is attributed to: a human
// administrator (UserUUID) or a service acting alone (ServiceName), never both.
// The zero value is no principal, and every service refuses it.
type MutationActor struct {
	UserUUID    *uuid.UUID
	ServiceName string
}

// UserActor wraps a human administrator's UUID as the acting principal.
func UserActor(userUUID uuid.UUID) MutationActor {
	return MutationActor{UserUUID: &userUUID}
}

// ServiceActor names a service principal as the acting principal.
func ServiceActor(name string) MutationActor {
	return MutationActor{ServiceName: name}
}
