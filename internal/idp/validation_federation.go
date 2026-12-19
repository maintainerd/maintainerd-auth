package idp

import (
	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/go-ozzo/ozzo-validation/v4/is"
)

// Validate validates the federation token exchange request.
func (r FederationTokenRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.ProviderIdentifier, validation.Required.Error("provider_identifier is required"), validation.RuneLength(1, 255)),
		validation.Field(&r.ExternalToken, validation.Required.Error("external_token is required"), validation.RuneLength(1, 16384)),
		validation.Field(&r.ClientID, validation.Required.Error("client_id is required"), validation.RuneLength(1, 255)),
		validation.Field(&r.Audience, validation.RuneLength(0, 2048)),
		validation.Field(&r.Resource, validation.RuneLength(0, 2048)),
	)
}

// Validate validates the link-by-token request.
func (r LinkIdentityRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.ProviderIdentifier, validation.Required.Error("provider_identifier is required"), validation.RuneLength(1, 255)),
		validation.Field(&r.ExternalToken, validation.Required.Error("external_token is required"), validation.RuneLength(1, 16384)),
	)
}

// Validate bounds the unsaved IdP fields a connection test probes.
func (r TestConnectionRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Provider, validation.Required.Error("provider is required"), validation.RuneLength(1, 50)),
		validation.Field(&r.ClientID, validation.RuneLength(0, 255)),
		validation.Field(&r.ClientSecret, validation.RuneLength(0, 1024)),
		validation.Field(&r.DiscoveryURL, validation.RuneLength(0, 2048), is.URL),
	)
}

// Validate validates the start of a browser identity link.
func (r startIdentityLinkRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.ProviderIdentifier, validation.Required.Error("provider_identifier is required"), validation.RuneLength(1, 255)),
		validation.Field(&r.RedirectURI, validation.Required.Error("redirect_uri is required"), validation.RuneLength(1, 2048)),
	)
}

// Validate validates the completion of a browser identity link.
func (r completeIdentityLinkRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.State, validation.Required.Error("state is required"), validation.RuneLength(1, 512)),
		validation.Field(&r.Code, validation.Required.Error("code is required"), validation.RuneLength(1, 2048)),
		validation.Field(&r.RedirectURI, validation.Required.Error("redirect_uri is required"), validation.RuneLength(1, 2048)),
	)
}
