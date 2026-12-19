package notifier

import (
	validation "github.com/go-ozzo/ozzo-validation/v4"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
)

// smsProviders are the providers NewProvider can build. "log" writes messages
// (OTPs) to the logs and is accepted only in development; messagebird has no
// implementation (PLT-006).
func smsProviders() []any {
	providers := []any{"twilio", "sns", "vonage"}
	if config.AppEnv == "development" {
		providers = append(providers, "log")
	}
	return providers
}

// allowedSMSProviders lists smsProviders as strings for the config response.
func allowedSMSProviders() []string {
	out := []string{}
	for _, p := range smsProviders() {
		out = append(out, p.(string))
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
		),
		validation.Field(&r.SenderID,
			validation.RuneLength(0, 50).Error("Sender ID must not exceed 50 characters"),
		),
	)
}
