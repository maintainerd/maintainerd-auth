package notifier

import (
	"regexp"
	"strings"

	validation "github.com/go-ozzo/ozzo-validation/v4"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/valid"
)

// The SMS providers a tenant can choose.
const (
	providerTwilio = "twilio"
	providerSNS    = "sns"
	providerVonage = "vonage"
)

// Trim removes the whitespace around the values a person types into a form. The
// auth token is a secret and is left as sent (PLT-047).
func (r *SMSConfigUpdateRequestDTO) Trim() {
	r.Provider = strings.TrimSpace(r.Provider)
	r.AccountSID = strings.TrimSpace(r.AccountSID)
	r.FromNumber = strings.TrimSpace(r.FromNumber)
	r.SenderID = strings.TrimSpace(r.SenderID)
	r.Region = strings.TrimSpace(r.Region)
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
	providers := []any{providerTwilio, providerSNS, providerVonage}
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

// A sender name a phone can show instead of a number.
var (
	alphanumericSender = regexp.MustCompile(`^[A-Za-z0-9]{1,11}$`)
	hasLetter          = regexp.MustCompile(`[A-Za-z]`)
)

const maxDailySendLimit = 1_000_000

const senderIDRule = "Sender ID must be 1 to 11 letters and digits, with at least one letter"

// awsRegion is the shape of an AWS region name, such as ap-southeast-1.
var awsRegion = regexp.MustCompile(`^[a-z]{2}(-[a-z]+)+-\d$`)

// Validate validates the SMS config update request. What the provider needs
// beyond a stored secret is checked here, so a configuration that can never
// send is refused with the field that is missing (PLT-065).
func (r SMSConfigUpdateRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Provider,
			validation.Required.Error("Provider is required"),
			validation.In(smsProviders()...).Error("Provider must be one of: twilio, sns, vonage"),
		),
		validation.Field(&r.AccountSID,
			validation.RuneLength(0, 255).Error("Account SID must not exceed 255 characters"),
			validation.When(r.Provider == providerTwilio, validation.Required.Error("Account SID is required")),
			validation.When(r.Provider == providerVonage, validation.Required.Error("API key is required")),
		),
		validation.Field(&r.FromNumber,
			validation.RuneLength(0, 50).Error("From number must not exceed 50 characters"),
			fromNumberRule,
			validation.When(r.Provider == providerTwilio, validation.Required.Error("From number is required")),
			validation.When(r.Provider == providerVonage && r.SenderID == "", validation.Required.Error("From number or sender ID is required")),
		),
		// A negative limit was read by the send budget as "no limit"; 0 is how to
		// say that.
		validation.Field(&r.DailySendLimit,
			validation.By(func(value any) error {
				if p, ok := value.(*int); ok && p != nil && *p < 0 {
					return validation.NewError("validation_min", "Daily send limit must not be negative")
				}
				if p, ok := value.(*int); ok && p != nil && *p > maxDailySendLimit {
					return validation.NewError("validation_max", "Daily send limit must not exceed 1000000; use 0 for no limit")
				}
				return nil
			}),
		),
		validation.Field(&r.SenderID,
			validation.RuneLength(0, 50).Error("Sender ID must not exceed 50 characters"),
			// The GSM limit for an alphanumeric sender, which both services apply.
			validation.When(r.Provider == providerSNS || r.Provider == providerVonage,
				validation.Match(alphanumericSender).Error(senderIDRule), validation.Match(hasLetter).Error(senderIDRule)),
		),
		validation.Field(&r.Region,
			validation.When(r.Provider == providerSNS,
				validation.Required.Error("Region is required"),
				validation.Match(awsRegion).Error("Region must be an AWS region, e.g. us-east-1")),
			validation.RuneLength(0, 50).Error("Region must not exceed 50 characters"),
		),
	)
}
