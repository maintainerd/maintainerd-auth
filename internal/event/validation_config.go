package event

import (
	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/go-ozzo/ozzo-validation/v4/is"
)

// Validate validates the tenant event-type toggle.
func (r tenantEventTypeRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.EventTypeUUID, validation.Required.Error("event_type_id is required"), is.UUID.Error("event_type_id must be a UUID")),
	)
}

// Validate validates the event-route request. Update sends only "enabled", so
// event_type_id is required by the create handler, not here.
func (r eventRouteRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.EventTypeUUID, is.UUID.Error("event_type_id must be a UUID")),
	)
}

// ValidateUpdate validates the event-route update: it states the new value, so
// `enabled` is required. A missing or null field used to default to true and
// turned a disabled route back on (PLT-045).
func (r eventRouteRequestDTO) ValidateUpdate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Enabled, validation.NotNil.Error("enabled is required")),
		validation.Field(&r.EventTypeUUID, is.UUID.Error("event_type_id must be a UUID")),
	)
}
