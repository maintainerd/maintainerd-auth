package authn

import (
	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
)

func (r *LoginRequestDTO) Validate() error {
	// Sanitize inputs first
	r.Username = security.SanitizeInput(r.Username)
	r.Password = security.SanitizeInput(r.Password)

	return validation.ValidateStruct(r,
		validation.Field(&r.Username,
			validation.Required.Error("Username is required"),
			validation.RuneLength(1, 255).Error("Username must not exceed 255 characters"),
		),
		validation.Field(&r.Password,
			validation.Required.Error("Password is required"),
			validation.RuneLength(1, 128).Error("Password must not exceed 128 characters"),
		),
	)
}

func (q *LoginQueryDTO) Validate() error {
	// Sanitize inputs first
	q.ClientID = security.SanitizeInput(q.ClientID)
	q.TenantID = security.SanitizeInput(q.TenantID)

	return validation.ValidateStruct(q,
		validation.Field(&q.ClientID,
			validation.RuneLength(0, 255).Error("Client ID must not exceed 255 characters"),
		),
		validation.Field(&q.TenantID,
			validation.RuneLength(0, 255).Error("Tenant ID must not exceed 255 characters"),
		),
	)
}
