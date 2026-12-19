package oauth

import (
	"errors"
	"net/url"
	"strings"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
)

func (r *OAuthClientRegistrationRequestDTO) Validate() error {
	r.ClientName = security.SanitizeInput(r.ClientName)
	r.Scope = security.SanitizeInput(r.Scope)
	r.TokenEndpointAuthMethod = security.SanitizeInput(r.TokenEndpointAuthMethod)
	r.LogoURI = security.SanitizeInput(r.LogoURI)
	r.PolicyURI = security.SanitizeInput(r.PolicyURI)
	r.TOSURI = security.SanitizeInput(r.TOSURI)

	for i, u := range r.RedirectURIs {
		r.RedirectURIs[i] = security.SanitizeInput(u)
	}
	for i, g := range r.GrantTypes {
		r.GrantTypes[i] = security.SanitizeInput(g)
	}
	for i, rt := range r.ResponseTypes {
		r.ResponseTypes[i] = security.SanitizeInput(rt)
	}

	return validation.ValidateStruct(r,
		validation.Field(&r.ClientName,
			validation.Required.Error("client_name is required"),
			validation.RuneLength(1, 255).Error("client_name must not exceed 255 characters"),
		),
		validation.Field(&r.RedirectURIs,
			validation.Required.Error("redirect_uris is required"),
			validation.RuneLength(1, 10).Error("between 1 and 10 redirect_uris are allowed"),
		),
		validation.Field(&r.TokenEndpointAuthMethod,
			validation.In("client_secret_basic", "client_secret_post", TokenAuthMethodNone, "").
				Error("token_endpoint_auth_method must be client_secret_basic, client_secret_post, or none"),
		),
		validation.Field(&r.Scope,
			validation.RuneLength(0, 1024).Error("scope must not exceed 1024 characters"),
		),
		validation.Field(&r.LogoURI, validation.By(clientDisplayURI("logo_uri"))),
		validation.Field(&r.PolicyURI, validation.By(clientDisplayURI("policy_uri"))),
		validation.Field(&r.TOSURI, validation.By(clientDisplayURI("tos_uri"))),
		validation.Field(&r.IdentityProviderID,
			validation.Required.Error("identity_provider_id is required"),
			validation.Min(int64(1)).Error("identity_provider_id must be a positive integer"),
		),
	)
}

// clientDisplayURI checks an RFC 7591 §2 display link (logo_uri, policy_uri,
// tos_uri): optional, but when set an absolute https URL of at most 2048
// characters (the column) with no userinfo, since the consent screen shows it.
func clientDisplayURI(field string) validation.RuleFunc {
	return func(value any) error {
		raw, _ := value.(string)
		if raw == "" {
			return nil
		}
		if len(raw) > 2048 {
			return errors.New(field + " must be at most 2048 characters")
		}
		u, err := url.Parse(raw)
		if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Host == "" || u.User != nil {
			return errors.New(field + " must be an https URL without credentials")
		}
		return nil
	}
}
