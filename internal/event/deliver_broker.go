package event

import (
	"context"
	"encoding/json"
)

// DeliveryBody is the JSON body of an outbox event as webhooks and the broker
// deliver it.
func DeliveryBody(ctx context.Context, outbox *Outbox, publicIDs PublicIDResolver) ([]byte, error) {
	payload, err := OutboxPayload(ctx, outbox, publicIDs)
	if err != nil {
		return nil, err
	}
	return json.Marshal(payload)
}

// NewBrokerDeliverFn builds the relay's broker (RabbitMQ) delivery arm. It only
// publishes an event when the tenant has an enabled event_route for that type,
// or when the platform feed carries the type (IAM-032), and no-ops when the
// publisher is disabled (no AMQP config) — so the broker channel is
// structurally complete and activates once an AMQP publishFunc is injected
// into the RabbitMQPublisher.
func NewBrokerDeliverFn(
	publisher *RabbitMQPublisher,
	eventTypeRepo EventTypeRepository,
	eventRouteRepo EventRouteRepository,
	publicIDs PublicIDResolver,
	feed PlatformFeed,
) func(ctx context.Context, outbox *Outbox) error {
	return func(ctx context.Context, outbox *Outbox) error {
		if !publisher.IsEnabled() {
			return nil
		}
		if feed.Carries(outbox.EventType) {
			return publishBody(ctx, publisher, outbox, publicIDs)
		}
		et, err := eventTypeRepo.FindByKeyAndTenantID(ctx, outbox.EventType, outbox.TenantID)
		if err != nil {
			return err
		}
		if et == nil {
			return nil
		}
		route, err := eventRouteRepo.FindByTenantIDAndEventTypeID(ctx, outbox.TenantID, et.EventTypeID)
		if err != nil {
			return err
		}
		if route == nil || !route.Enabled {
			return nil // no enabled broker route for this tenant + event type
		}
		return publishBody(ctx, publisher, outbox, publicIDs)
	}
}

func publishBody(ctx context.Context, publisher *RabbitMQPublisher, outbox *Outbox, publicIDs PublicIDResolver) error {
	payload, err := DeliveryBody(ctx, outbox, publicIDs)
	if err != nil {
		return err
	}
	return publisher.Publish(ctx, outbox, payload)
}
