package oauth

import (
	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
)

func (r *OAuthPARRequestDTO) Validate() error {
	r.ResponseType = security.SanitizeInput(r.ResponseType)
	r.ClientID = security.SanitizeInput(r.ClientID)
	r.RedirectURI = security.SanitizeInput(r.RedirectURI)
	r.Scope = security.SanitizeInput(r.Scope)
	r.State = security.SanitizeInput(r.State)
	r.Nonce = security.SanitizeInput(r.Nonce)
	r.CodeChallenge = security.SanitizeInput(r.CodeChallenge)
	r.CodeChallengeMethod = security.SanitizeInput(r.CodeChallengeMethod)
	r.ClientSecret = security.SanitizeInput(r.ClientSecret)

	return validation.ValidateStruct(r,
		validation.Field(&r.ResponseType,
			validation.Required.Error("response_type is required"),
			validation.In("code").Error("response_type must be 'code'"),
		),
		validation.Field(&r.ClientID,
			validation.Required.Error("client_id is required"),
			validation.RuneLength(1, 255).Error("client_id must not exceed 255 characters"),
		),
		validation.Field(&r.RedirectURI,
			validation.Required.Error("redirect_uri is required"),
			validation.RuneLength(1, 2048).Error("redirect_uri must not exceed 2048 characters"),
		),
		validation.Field(&r.CodeChallenge,
			validation.When(r.CodeChallenge != "",
				validation.RuneLength(43, 128).Error("code_challenge must be between 43 and 128 characters"),
			),
		),
		validation.Field(&r.CodeChallengeMethod,
			validation.When(r.CodeChallengeMethod != "",
				validation.In("S256").Error("code_challenge_method must be 'S256'"),
			),
		),
		validation.Field(&r.State,
			validation.RuneLength(0, 512).Error("state must not exceed 512 characters"),
		),
		validation.Field(&r.Scope,
			validation.RuneLength(0, 1024).Error("scope must not exceed 1024 characters"),
		),
		validation.Field(&r.DPoPJKT, validation.Match(jwkThumbprintPattern).Error("dpop_jkt must be a base64url SHA-256 JWK thumbprint")),
		validation.Field(&r.Nonce,
			validation.RuneLength(0, 512).Error("nonce must not exceed 512 characters"),
		),
	)
}
