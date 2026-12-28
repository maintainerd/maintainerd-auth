package authn

import (
	"errors"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/platform/valid"
)

func (r *RegisterRequestDTO) Validate() error {
	// Sanitize inputs first
	r.Username = security.SanitizeInput(r.Username)
	r.Fullname = security.SanitizeInput(r.Fullname)
	r.Password = security.SanitizeInput(r.Password)
	if r.Email != nil {
		*r.Email = security.SanitizeInput(*r.Email)
	}
	if r.Phone != nil {
		*r.Phone = valid.StoredPhone(security.SanitizeInput(*r.Phone))
	}

	return validation.ValidateStruct(r,
		validation.Field(&r.Username,
			// Optional when an email is given: the server derives it from the
			// email (valid.UsernameFromEmail), so no form has to invent one (AUN-023).
			validation.Required.When(r.Email == nil || *r.Email == "").Error("Username is required"),
			validation.RuneLength(0, 255).Error("Username must not exceed 255 characters"),
			validation.By(func(any) error { return valid.Username(r.Username, ptr.Deref(r.Email)) }),
		),
		validation.Field(&r.Fullname,
			validation.RuneLength(0, 255).Error("Fullname must not exceed 255 characters"),
		),
		validation.Field(&r.Email,
			validation.When(r.Email != nil,
				validation.By(func(value interface{}) error {
					if email, _ := value.(*string); email != nil && *email != "" {
						if !valid.IsValidEmail(*email) {
							return errors.New("email must be a valid email address")
						}
					}
					return nil
				}),
			),
		),
		validation.Field(&r.Phone,
			validation.When(r.Phone != nil,
				validation.By(func(value interface{}) error {
					if phone, _ := value.(*string); phone != nil && *phone != "" {
						if !valid.IsValidPhoneNumber(*phone) {
							return errors.New("phone must be a valid phone number")
						}
					}
					return nil
				}),
			),
		),
		validation.Field(&r.Password,
			validation.Required.Error("Password is required"),
			validation.RuneLength(8, 128).Error("Password must be between 8 and 128 characters"),
		),
	)
}

// ValidateForRegistration validates with additional password strength requirements
func (r *RegisterRequestDTO) ValidateForRegistration() error {
	// First do standard validation (includes sanitization)
	if err := r.Validate(); err != nil {
		return err
	}

	// Deliberately NO password-strength check here.
	//
	// This used to call security.ValidatePasswordStrength, which applies the
	// hardcoded security.DefaultPasswordPolicy (upper+lower+digit+special, min 8).
	// That silently overrode the TENANT's policy: a tenant that correctly disabled
	// composition rules still had them enforced on /register, and a tenant that
	// raised its minimum to 16 still only had 8 enforced at this layer. The service
	// layer loads and applies the tenant's real policy — that is the single
	// authoritative check, and every other password path already relies on it alone.

	return nil
}

// Validate sanitizes and checks the invitation form. Anything wrong with the
// username is a validation answer here, never a database error (AUN-023).
func (r *RegisterInviteRequestDTO) Validate() error {
	r.Username = security.SanitizeInput(r.Username)
	r.Password = security.SanitizeInput(r.Password)

	return validation.ValidateStruct(r,
		validation.Field(&r.Username,
			validation.RuneLength(0, 255).Error("Username must not exceed 255 characters"),
			validation.By(valid.UsernameCharset),
		),
		validation.Field(&r.Password,
			validation.Required.Error("Password is required"),
			validation.RuneLength(1, 128).Error("Password must not exceed 128 characters"),
		),
	)
}

func (q *RegisterQueryDTO) Validate() error {
	// Sanitize inputs first
	q.ClientID = security.SanitizeInput(q.ClientID)
	q.TenantID = security.SanitizeInput(q.TenantID)
	q.RegistrationFlow = security.SanitizeInput(q.RegistrationFlow)

	return validation.ValidateStruct(q,
		validation.Field(&q.ClientID,
			validation.RuneLength(0, 255).Error("Client ID must not exceed 255 characters"),
		),
		validation.Field(&q.TenantID,
			validation.RuneLength(0, 255).Error("Tenant ID must not exceed 255 characters"),
		),
		validation.Field(&q.RegistrationFlow,
			validation.RuneLength(0, 255).Error("Registration flow identifier must not exceed 255 characters"),
		),
	)
}

func (q *RegisterInviteQueryDTO) Validate() error {
	// Sanitize inputs first
	q.ClientID = security.SanitizeInput(q.ClientID)
	q.TenantID = security.SanitizeInput(q.TenantID)
	q.InviteToken = security.SanitizeInput(q.InviteToken)
	q.Expires = security.SanitizeInput(q.Expires)
	q.Sig = security.SanitizeInput(q.Sig)

	return validation.ValidateStruct(q,
		validation.Field(&q.ClientID,
			validation.RuneLength(0, 255).Error("Client ID must not exceed 255 characters"),
		),
		validation.Field(&q.TenantID,
			validation.RuneLength(0, 255).Error("Tenant ID must not exceed 255 characters"),
		),
		validation.Field(&q.InviteToken,
			validation.Required.Error("Invite token is required"),
			validation.RuneLength(1, 500).Error("Invite token must not exceed 500 characters"),
		),
		validation.Field(&q.Expires,
			validation.Required.Error("Expires parameter is required"),
			validation.RuneLength(1, 50).Error("Expires parameter must not exceed 50 characters"),
		),
		validation.Field(&q.Sig,
			validation.Required.Error("Signature is required"),
			validation.RuneLength(1, 500).Error("Signature must not exceed 500 characters"),
		),
	)
}
