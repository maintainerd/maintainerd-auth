package authn

import (
	validation "github.com/go-ozzo/ozzo-validation/v4"
)

// Validate validates a request that only carries the MFA challenge token.
func (r MFALoginChallengeRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.ChallengeToken, validation.Required.Error("MFA challenge token is required"), validation.RuneLength(1, 2048)),
	)
}

// Validate validates the second-factor step of a login. The method-specific
// checks stay in the service; this bounds the inputs.
func (r MFALoginVerifyRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.ChallengeToken, validation.Required.Error("MFA challenge token is required"), validation.RuneLength(1, 2048)),
		validation.Field(&r.Method, validation.Required.Error("Method is required"), validation.RuneLength(1, 32)),
		validation.Field(&r.Code, validation.RuneLength(0, 64)),
	)
}

// Validate validates the token refresh request. The body token is optional
// (cookie clients send none), so only its size is bounded here.
func (r RefreshTokenRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.RefreshToken, validation.RuneLength(0, 4096)),
	)
}
