package invite

import (
	validation "github.com/go-ozzo/ozzo-validation/v4"

	"github.com/maintainerd/maintainerd-auth/internal/platform/valid"
)

// Validate validates the invite request fields.
func (r SendInviteRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Email,
			validation.Required.Error("Email is required"),
			validation.RuneLength(3, 100).Error("Email must be between 3 and 100 characters"),
			valid.Email.Error("Invalid email format"),
		),
	)
}
