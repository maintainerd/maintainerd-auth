package notifier

import (
	"strings"

	validation "github.com/go-ozzo/ozzo-validation/v4"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/valid"
)

// Trim removes the whitespace around the values a person types into a form. The
// auth token is a secret and is left as sent (PLT-047).
func (r *SMSConfigUpdateRequestDTO) Trim() {
	r.Provider = strings.TrimSpace(r.Provider)
	r.AccountSID = strings.TrimSpace(r.AccountSID)
	r.FromNumber = strings.TrimSpace(r.FromNumber)
	r.SenderID = strings.TrimSpace(r.SenderID)
}

// fromNumberRule accepts a phone number the way the console form does, so the
// server is never looser than the form it backs.
var fromNumberRule = validation.By(func(value any) error {
	s, _ := value.(string)
	if s == "" || valid.IsValidPhoneNumber(s) {
		return nil
	}
	return validation.NewError("validation_phone", "From number must be a valid phone number")
})

// smsProviders are the providers NewProvider can build. "log" writes messages
// (OTPs) to the logs and is accepted only in development; messagebird has no
// implementation (PLT-006).
func smsProviders() []any {
	providers := []any{"twilio", "sns", "vonage"}
	if config.AppEnv == config.EnvDevelopment {
		providers = append(providers, "log")
	}
	return providers
}

// allowedSMSProviders lists smsProviders as strings for the config response.
func allowedSMSProviders() []string {
	out := []string{}
	for _, p := range smsProviders() {
		if name, ok := p.(string); ok {
			out = append(out, name)
		}
	}
	return out
}

// Validate validates the SMS config update request.
func (r SMSConfigUpdateRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Provider,
			validation.Required.Error("Provider is required"),
			validation.In(smsProviders()...).Error("Provider must be one of: twilio, sns, vonage"),
		),
		validation.Field(&r.AccountSID,
			validation.RuneLength(0, 255).Error("Account SID must not exceed 255 characters"),
		),
		validation.Field(&r.FromNumber,
			validation.RuneLength(0, 50).Error("From number must not exceed 50 characters"),
			fromNumberRule,
		),
		// A negative limit was read by the send budget as "no limit".
		validation.Field(&r.DailySendLimit,
			validation.By(func(value any) error {
				if p, ok := value.(*int); ok && p != nil && *p < 0 {
					return validation.NewError("validation_min", "Daily send limit must not be negative")
				}
				return nil
			}),
		),
		validation.Field(&r.SenderID,
			validation.RuneLength(0, 50).Error("Sender ID must not exceed 50 characters"),
		),
	)
}
