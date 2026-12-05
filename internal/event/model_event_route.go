package event

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// EventRoute represents a per-tenant broker (RabbitMQ) routing configuration.
type EventRoute struct {
	EventRouteID   int64     `gorm:"column:event_route_id;primaryKey;autoIncrement"`
	EventRouteUUID uuid.UUID `gorm:"column:event_route_uuid;type:uuid;uniqueIndex;not null"`
	TenantID       int64     `gorm:"column:tenant_id;not null"`
	EventTypeID    int64     `gorm:"column:event_type_id;not null"`
	Channel        string    `gorm:"column:channel;type:varchar(50);not null;default:'rabbitmq'"`
	Enabled        bool      `gorm:"column:enabled;not null;default:true"`
	CreatedAt      time.Time `gorm:"column:created_at;autoCreateTime"`
	UpdatedAt      time.Time `gorm:"column:updated_at;autoUpdateTime"`
}

func (EventRoute) TableName() string { return "event_routes" }

func (er *EventRoute) BeforeCreate(tx *gorm.DB) error {
	if er.EventRouteUUID == uuid.Nil {
		er.EventRouteUUID = uuid.Must(uuid.NewV7())
	}
	return nil
}
