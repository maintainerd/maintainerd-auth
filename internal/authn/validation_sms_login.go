package authn

import (
	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/platform/valid"
)

func (r *SMSLoginSendDTO) Validate() error {
	r.Phone = valid.StoredPhone(security.SanitizeInput(r.Phone))
	return validation.ValidateStruct(r,
		validation.Field(&r.Phone, validation.Required, validation.RuneLength(1, 20), valid.Phone),
	)
}

func (r *SMSLoginVerifyDTO) Validate() error {
	r.Phone = valid.StoredPhone(security.SanitizeInput(r.Phone))
	return validation.ValidateStruct(r,
		validation.Field(&r.Phone, validation.Required, validation.RuneLength(1, 20), valid.Phone),
		validation.Field(&r.OTP, validation.Required, validation.RuneLength(6, 6)),
	)
}
