package user

import (
	"errors"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/platform/valid"
)

func (r *ChangeEmailRequestDTO) Validate() error {
	r.NewEmail = security.SanitizeInput(r.NewEmail)
	return validation.ValidateStruct(r,
		validation.Field(&r.NewEmail, validation.Required, valid.Email),
		validation.Field(&r.CurrentPassword, validation.Required),
	)
}

func (r *VerifyEmailChangeDTO) Validate() error {
	return validation.ValidateStruct(r,
		validation.Field(&r.OTP, validation.Required, validation.RuneLength(6, 6)),
	)
}

func (r *ChangeUsernameDTO) Validate() error {
	r.NewUsername = security.SanitizeInput(r.NewUsername)
	return validation.ValidateStruct(r,
		validation.Field(&r.NewUsername, validation.Required, validation.By(valid.UsernameLength), validation.By(valid.UsernameCharset)),
		validation.Field(&r.CurrentPassword, validation.Required),
	)
}

// Validate checks only presence. SanitizeInput is deliberately NOT applied to
// either password — it strips and rewrites characters, which would silently
// mutate the secret being set. Length and composition are the tenant policy's
// job (security.ValidatePasswordPolicyForUser); declaring them here too would
// give two sources of truth that drift.
func (r *ChangePasswordDTO) Validate() error {
	return validation.ValidateStruct(r,
		validation.Field(&r.CurrentPassword, validation.Required),
		validation.Field(&r.NewPassword, validation.Required),
	)
}

// Validate accepts an empty current_password: a password-less (federated)
// account has none (IDP-020); DeleteAccount still requires it for a password
// account.
func (r *AccountDeleteDTO) Validate() error {
	return validation.ValidateStruct(r,
		validation.Field(&r.CurrentPassword, validation.RuneLength(0, 1024)),
	)
}

func (r *AccountDeletionCancelDTO) Validate() error {
	return validation.ValidateStruct(r,
		validation.Field(&r.Token, validation.Required, validation.RuneLength(1, 256)),
	)
}

func (r *SendPhoneVerificationDTO) Validate() error {
	r.Phone = valid.StoredPhone(security.SanitizeInput(r.Phone))
	return validation.ValidateStruct(r,
		validation.Field(&r.Phone, validation.Required, validation.By(validateAccountPhoneNumber)),
	)
}

func (r *VerifyPhoneDTO) Validate() error {
	r.Phone = valid.StoredPhone(security.SanitizeInput(r.Phone))
	r.Code = security.SanitizeInput(r.Code)
	return validation.ValidateStruct(r,
		validation.Field(&r.Phone, validation.Required, validation.By(validateAccountPhoneNumber)),
		validation.Field(&r.Code, validation.Required),
	)
}

// validateAccountPhoneNumber checks basic E.164-ish phone format. The Required
// rule handles emptiness, so an empty value passes here (no double error).
func validateAccountPhoneNumber(value any) error {
	s, _ := value.(string)
	if s == "" {
		return nil
	}
	if !valid.IsValidPhoneNumber(s) {
		return errors.New("must be a valid phone number")
	}
	return nil
}

// Validate requires a password alongside the backup code. A backup code is a
// recovery SECOND factor, not a standalone primary credential: without the
// password this endpoint minted a full access + refresh token set from an email
// address and one 8–10 character code, which bypasses the tenant's enforced-MFA
// policy outright. SanitizeInput is deliberately NOT applied to the password —
// it rewrites characters, which would mutate the secret being compared.
func (r *VerifyBackupCodeDTO) Validate() error {
	r.Email = security.SanitizeInput(r.Email)
	return validation.ValidateStruct(r,
		validation.Field(&r.Email, validation.Required, valid.Email),
		validation.Field(&r.Password, validation.Required),
		validation.Field(&r.Code, validation.Required),
		validation.Field(&r.ClientID, validation.Required),
	)
}
