package oauth

import validation "github.com/go-ozzo/ozzo-validation/v4"

// Validate validates the continue-authorize request.
func (r ContinueAuthorizeRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.RequestID, validation.Required.Error("request_id is required"), validation.RuneLength(1, 255)),
	)
}
