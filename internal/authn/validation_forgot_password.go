package authn

import (
	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/go-ozzo/ozzo-validation/v4/is"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/platform/valid"
)

func (r *ForgotPasswordRequestDTO) Validate() error {
	// Sanitize inputs first
	r.Email = security.SanitizeInput(r.Email)

	return validation.ValidateStruct(r,
		validation.Field(&r.Email,
			validation.Required.Error("Email is required"),
			valid.Email.Error("Email must be a valid email address"),
			validation.RuneLength(1, 255).Error("Email must not exceed 255 characters"),
		),
		validation.Field(&r.RequestID, is.UUID.Error("request_id must be a UUID")),
	)
}
