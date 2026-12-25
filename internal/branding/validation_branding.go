package branding

import (
	"net/url"
	"strings"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/go-ozzo/ozzo-validation/v4/is"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

var httpURL = validation.By(func(value any) error {
	raw, _ := value.(string)
	if raw == "" {
		return nil
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return validation.NewError("validation_url", "must be a valid URL")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return validation.NewError("validation_http_url", "must use http or https")
	}
	return nil
})

// validBrandingName requires a trimmed name of 2-100 characters: the console
// addresses a theme by it (delete confirmation, search, sort) (PLT-053).
func validBrandingName(value any) error {
	name, _ := value.(string)
	return validation.Validate(strings.TrimSpace(name),
		validation.Required.Error("Name is required"),
		validation.RuneLength(2, 100).Error("Name must be between 2 and 100 characters"),
	)
}

// Validate validates the branding update request.
func (r BrandingUpdateRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.CompanyName,
			validation.RuneLength(0, 255).Error("Company name must not exceed 255 characters"),
		),
		validation.Field(&r.LogoLabel,
			validation.RuneLength(0, 255).Error("Logo label must not exceed 255 characters"),
		),
		validation.Field(&r.LogoDetail,
			validation.RuneLength(0, 255).Error("Logo detail must not exceed 255 characters"),
		),
		validation.Field(&r.IdentityLogoLabel,
			validation.RuneLength(0, 255).Error("Identity logo label must not exceed 255 characters"),
		),
		validation.Field(&r.LogoURL,
			validation.RuneLength(0, 2048).Error("Logo URL must not exceed 2048 characters"),
			validation.When(r.LogoURL != "", is.URL.Error("Logo URL must be a valid URL"), httpURL),
		),
		validation.Field(&r.FaviconURL,
			validation.RuneLength(0, 2048).Error("Favicon URL must not exceed 2048 characters"),
			validation.When(r.FaviconURL != "", is.URL.Error("Favicon URL must be a valid URL"), httpURL),
		),
		validation.Field(&r.Name, validation.By(validBrandingName)),
		validation.Field(&r.Layout,
			validation.In(
				shared.BrandingLayoutCentered,
				shared.BrandingLayoutFullPage,
				shared.BrandingLayoutSplit,
			).Error("Layout must be centered, full_page, or split"),
		),
		validation.Field(&r.SupportURL,
			validation.RuneLength(0, 2048).Error("Support URL must not exceed 2048 characters"),
			validation.When(r.SupportURL != "", is.URL.Error("Support URL must be a valid URL"), httpURL),
		),
		validation.Field(&r.PrivacyPolicyURL,
			validation.RuneLength(0, 2048).Error("Privacy policy URL must not exceed 2048 characters"),
			validation.When(r.PrivacyPolicyURL != "", is.URL.Error("Privacy policy URL must be a valid URL"), httpURL),
		),
		validation.Field(&r.TermsOfServiceURL,
			validation.RuneLength(0, 2048).Error("Terms of service URL must not exceed 2048 characters"),
			validation.When(r.TermsOfServiceURL != "", is.URL.Error("Terms of service URL must be a valid URL"), httpURL),
		),
	)
}
