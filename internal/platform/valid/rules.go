package valid

import validation "github.com/go-ozzo/ozzo-validation/v4"

// Email and Phone are the one email and phone rule for request DTOs (PLT-030),
// so a value accepted on one route is accepted on every other. Empty values
// pass; combine with validation.Required where the field is mandatory.
// Unlike ozzo's is.Email, Email does no DNS (MX) lookup.
var (
	Email = validation.NewStringRule(IsValidEmail, "must be a valid email address")
	Phone = validation.NewStringRule(IsValidPhoneNumber, "must be a valid phone number")
)
