package mfa

import (
	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/go-ozzo/ozzo-validation/v4/is"

	"github.com/maintainerd/maintainerd-auth/internal/platform/valid"
)

// Validate validates the TOTP enrolment confirmation (6 or 8 digits).
func (r TOTPVerifyRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Code, validation.Required.Error("Code is required"), validation.RuneLength(6, 8), is.Digit),
	)
}

// Validate validates the SMS enrolment destination before any code is sent.
func (r *SMSEnrollRequestDTO) Validate() error {
	r.Phone = valid.StoredPhone(r.Phone)
	return validation.ValidateStruct(r,
		validation.Field(&r.Phone, validation.Required.Error("Phone is required"), valid.Phone),
	)
}

// Validate validates the SMS enrolment confirmation.
func (r *SMSVerifyRequestDTO) Validate() error {
	r.Phone = valid.StoredPhone(r.Phone)
	return validation.ValidateStruct(r,
		validation.Field(&r.Phone, validation.Required.Error("Phone is required"), valid.Phone),
		validation.Field(&r.Code, validation.Required.Error("Code is required"), validation.RuneLength(4, 10)),
	)
}

// Validate validates the email-OTP enrolment destination before any code is sent.
func (r EmailOTPEnrollRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Email, validation.Required.Error("Email is required"), validation.RuneLength(3, 254), valid.Email),
	)
}

// Validate validates the email-OTP enrolment confirmation.
func (r EmailOTPVerifyRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Email, validation.Required.Error("Email is required"), validation.RuneLength(3, 254), valid.Email),
		validation.Field(&r.Code, validation.Required.Error("Code is required"), validation.RuneLength(4, 10)),
	)
}

// Validate validates a step-up verification. The method-specific checks stay
// in the service; this bounds the inputs.
func (r StepUpVerifyRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.ChallengeToken, validation.Required.Error("Challenge token is required"), validation.RuneLength(1, 2048)),
		validation.Field(&r.Method, validation.Required.Error("Method is required"), validation.RuneLength(1, 32)),
		validation.Field(&r.Code, validation.RuneLength(0, 64)),
	)
}
