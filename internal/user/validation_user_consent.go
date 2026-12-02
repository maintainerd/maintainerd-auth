package user

import (
	"errors"

	validation "github.com/go-ozzo/ozzo-validation/v4"
)

var (
	errConsentTypeRequired   = errors.New("consent_type is required")
	errPolicyVersionRequired = errors.New("policy_version is required")
	errPolicyVersionTooLong  = errors.New("policy_version must be at most 50 characters")
	errInvalidConsentType    = errors.New("consent_type must be one of: terms_of_service, privacy_policy, data_processing")
)

// Validate validates the consent withdrawal request.
func (r WithdrawConsentRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.ConsentType, validation.Required.Error("consent_type is required"),
			validation.In("terms_of_service", "privacy_policy", "data_processing").Error("Invalid consent_type")),
	)
}
