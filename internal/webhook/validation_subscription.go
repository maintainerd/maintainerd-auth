package webhook

import (
	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/go-ozzo/ozzo-validation/v4/is"
)

// Validate validates the subscription request; event_type_id must be a UUID.
func (r subscriptionRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.EventTypeUUID, validation.Required.Error("event_type_id is required"), is.UUID.Error("event_type_id must be a UUID")),
	)
}

// Validate validates the replay request.
func (r replayRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.EventID, validation.Required.Error("event_id is required"), is.UUID.Error("event_id must be a UUID")),
		validation.Field(&r.WebhookEndpointID, is.UUID.Error("webhook_endpoint_id must be a UUID")),
	)
}
