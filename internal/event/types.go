package event

import (
	"time"

	"github.com/google/uuid"
)

// EventTypeServiceDataResult is the service-layer representation of an event type.
type EventTypeServiceDataResult struct {
	EventTypeUUID uuid.UUID
	Key           string
	Category      string
	Description   string
	Version       int
	IsActive      bool
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// eventRouteRequestDTO is the request body for creating/updating an event route.
type eventRouteRequestDTO struct {
	EventTypeUUID string `json:"event_type_id"`
	Enabled       *bool  `json:"enabled"`
}

type eventRouteResponseDTO struct {
	UUID          string    `json:"uuid"`
	EventTypeUUID string    `json:"event_type_id"`
	EventTypeKey  string    `json:"event_type_key"`
	Channel       string    `json:"channel"`
	Enabled       bool      `json:"enabled"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}
