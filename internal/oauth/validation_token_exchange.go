package oauth

import (
	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
)

func (r *OAuthTokenExchangeRequestDTO) Validate() error {
	r.SubjectToken = security.SanitizeInput(r.SubjectToken)
	r.SubjectTokenType = security.SanitizeInput(r.SubjectTokenType)
	r.ActorToken = security.SanitizeInput(r.ActorToken)
	r.ActorTokenType = security.SanitizeInput(r.ActorTokenType)
	r.RequestedTokenType = security.SanitizeInput(r.RequestedTokenType)
	r.Resource = security.SanitizeInput(r.Resource)
	r.Audience = security.SanitizeInput(r.Audience)
	r.Scope = security.SanitizeInput(r.Scope)
	r.ClientID = security.SanitizeInput(r.ClientID)
	r.ClientSecret = security.SanitizeInput(r.ClientSecret)
	r.SubjectIssuer = security.SanitizeInput(r.SubjectIssuer)

	const (
		tokenTypeAccessToken  = "urn:ietf:params:oauth:token-type:access_token"  // #nosec G101 -- a protocol identifier or name, not a credential
		tokenTypeRefreshToken = "urn:ietf:params:oauth:token-type:refresh_token" // #nosec G101 -- a protocol identifier or name, not a credential
		tokenTypeIDToken      = "urn:ietf:params:oauth:token-type:id_token"      // #nosec G101 -- a protocol identifier or name, not a credential
		tokenTypeJWT          = "urn:ietf:params:oauth:token-type:jwt"           // #nosec G101 -- a protocol identifier or name, not a credential
	)

	return validation.ValidateStruct(r,
		validation.Field(&r.SubjectToken,
			validation.Required.Error("subject_token is required"),
		),
		validation.Field(&r.SubjectTokenType,
			validation.Required.Error("subject_token_type is required"),
			validation.In(tokenTypeAccessToken, tokenTypeRefreshToken, tokenTypeIDToken, tokenTypeJWT).
				Error("subject_token_type must be a valid token type URI"),
		),
		validation.Field(&r.RequestedTokenType,
			validation.In(tokenTypeAccessToken, tokenTypeRefreshToken, tokenTypeIDToken, tokenTypeJWT, "").
				Error("requested_token_type must be a valid token type URI"),
		),
		validation.Field(&r.ClientID,
			validation.Required.Error("client_id is required"),
		),
		validation.Field(&r.ActorTokenType,
			validation.When(r.ActorToken != "",
				validation.Required.Error("actor_token_type is required when actor_token is present"),
			),
		),
		validation.Field(&r.ActorToken,
			validation.When(r.ActorTokenType != "",
				validation.Required.Error("actor_token is required when actor_token_type is present"),
			),
		),
		validation.Field(&r.Scope,
			validation.RuneLength(0, 1024).Error("scope must not exceed 1024 characters"),
		),
	)
}
