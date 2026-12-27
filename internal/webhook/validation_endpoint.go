package webhook

import (
	"context"
	"strings"
	"time"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/go-ozzo/ozzo-validation/v4/is"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// webhookURLMaxLength is the width of the webhook_endpoints.url column.
const webhookURLMaxLength = 2048

var webhookURLRule = validation.By(func(value any) error {
	raw, _ := value.(string)
	if raw == "" {
		return nil
	}
	// Structural checks always apply: https-only + literal-IP blocklist.
	if err := validateWebhookURL(context.Background(), raw, false, nil); err != nil {
		return webhookURLError(err)
	}
	// Best-effort DNS check for early rejection of internal hostnames. Bounded so
	// it cannot become a DoS vector, and non-blocking on DNS failure (the
	// delivery-time pinned dial is the authoritative SSRF guard).
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := ValidateResolvedHostSafe(ctx, raw); err != nil {
		return webhookURLError(err)
	}
	return nil
})

// webhookURLError is the sentence shown under the address field.
func webhookURLError(err error) error {
	msg := err.Error()
	return validation.NewError("validation_webhook_url", strings.ToUpper(msg[:1])+msg[1:])
}

// Validate validates the webhook endpoint create request.
func (r WebhookEndpointCreateRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.URL,
			validation.Required.Error("URL is required"),
			validation.RuneLength(0, webhookURLMaxLength).Error("URL must not exceed 2048 characters"),
			is.URL.Error("URL must be a valid URL"),
			webhookURLRule,
		),
		validation.Field(&r.MaxRetries,
			validation.When(r.MaxRetries != nil, validation.Min(0).Error("Max retries must be at least 0"), validation.Max(10).Error("Max retries must not exceed 10")),
		),
		validation.Field(&r.TimeoutSeconds,
			validation.When(r.TimeoutSeconds != nil, validation.Required.Error("Timeout must be at least 1 second"), validation.Min(1).Error("Timeout must be at least 1 second"), validation.Max(120).Error("Timeout must not exceed 120 seconds")),
		),
		validation.Field(&r.Description,
			validation.RuneLength(0, 500).Error("Description must not exceed 500 characters"),
		),
		validation.Field(&r.Status,
			validation.When(r.Status != nil, validation.In(shared.StatusActive, shared.StatusInactive).Error("Status must be 'active' or 'inactive'")),
		),
	)
}

// Validate validates the webhook endpoint update request.
func (r WebhookEndpointUpdateRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.URL,
			validation.Required.Error("URL is required"),
			validation.RuneLength(0, webhookURLMaxLength).Error("URL must not exceed 2048 characters"),
			is.URL.Error("URL must be a valid URL"),
			webhookURLRule,
		),
		validation.Field(&r.MaxRetries,
			validation.When(r.MaxRetries != nil, validation.Min(0).Error("Max retries must be at least 0"), validation.Max(10).Error("Max retries must not exceed 10")),
		),
		validation.Field(&r.TimeoutSeconds,
			validation.When(r.TimeoutSeconds != nil, validation.Required.Error("Timeout must be at least 1 second"), validation.Min(1).Error("Timeout must be at least 1 second"), validation.Max(120).Error("Timeout must not exceed 120 seconds")),
		),
		validation.Field(&r.Description,
			validation.RuneLength(0, 500).Error("Description must not exceed 500 characters"),
		),
		validation.Field(&r.Status,
			validation.When(r.Status != nil, validation.In(shared.StatusActive, shared.StatusInactive).Error("Status must be 'active' or 'inactive'")),
		),
	)
}

// Validate validates the webhook endpoint status update request.
func (r WebhookEndpointUpdateStatusRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Status,
			validation.Required.Error("Status is required"),
			validation.In(shared.StatusActive, shared.StatusInactive).Error("Status must be 'active' or 'inactive'"),
		),
	)
}

// Validate validates the webhook endpoint filter.
func (f WebhookEndpointFilterDTO) Validate() error {
	return validation.ValidateStruct(&f,
		validation.Field(&f.PaginationRequestDTO),
	)
}
