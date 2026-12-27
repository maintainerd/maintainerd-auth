package authn

import (
	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/platform/valid"
)

func (r *SendEmailVerificationRequestDTO) Validate() error {
	r.Email = security.SanitizeInput(r.Email)

	return validation.ValidateStruct(r,
		validation.Field(&r.Email,
			validation.Required.Error("Email is required"),
			valid.Email.Error("Email must be a valid email address"),
			validation.RuneLength(1, 255).Error("Email must not exceed 255 characters"),
		),
	)
}

func (r *VerifyEmailRequestDTO) Validate() error {
	r.Email = security.SanitizeInput(r.Email)
	r.OTP = security.SanitizeInput(r.OTP)
	r.Phone = valid.StoredPhone(security.SanitizeInput(r.Phone))

	return validation.ValidateStruct(r,
		validation.Field(&r.Email,
			validation.Required.Error("Email is required"),
			valid.Email.Error("Email must be a valid email address"),
			validation.RuneLength(1, 255).Error("Email must not exceed 255 characters"),
		),
		validation.Field(&r.OTP,
			validation.Required.Error("Verification code is required"),
			validation.RuneLength(4, 12).Error("Verification code must be between 4 and 12 characters"),
		),
		validation.Field(&r.Phone, validation.RuneLength(0, 20).Error("Phone must not exceed 20 characters")),
	)
}
