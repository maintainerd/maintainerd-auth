package iam

import (
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"net/url"
	"regexp"
	"strings"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/go-ozzo/ozzo-validation/v4/is"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// resourceSlugPattern is the name rule the console enforces for an API and a
// service: lowercase letters, digits and hyphens. The name is used "for
// communications and events", so the server holds every caller to it (IAM-036,
// IAM-041) instead of trusting the console form.
var resourceSlugPattern = regexp.MustCompile(`^[a-z0-9-]+$`)

func (r APICreateRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Name,
			validation.Required.Error("API name is required"),
			validation.RuneLength(3, 50).Error("API name must be between 3 and 50 characters"),
			validation.Match(resourceSlugPattern).Error("API name must contain only lowercase letters, numbers, and hyphens"),
		),
		validation.Field(&r.DisplayName,
			validation.Required.Error("Display name is required"),
			shared.NotBlank("Display name is required"),
			validation.RuneLength(3, 50).Error("Display name must be between 3 and 50 characters"),
		),
		validation.Field(&r.Description,
			validation.RuneLength(0, 200).Error("Description must be at most 200 characters"),
		),
		validation.Field(&r.Status,
			validation.Required.Error("Status is required"),
			validation.In(shared.StatusActive, shared.StatusInactive).Error("Status must be one of: active, inactive"),
		),

		validation.Field(&r.ServiceUUID,
			validation.Required.Error("Service ID is required"),
			is.UUID.Error("Service ID must be a valid UUID"),
		),
		validation.Field(&r.Identifier,
			validation.RuneLength(0, 255).Error("Identifier must be at most 255 characters"),
			validation.By(validateAPIIdentifier),
		),
	)
}

// validateAPIIdentifier admits an empty value (generated) or an absolute
// https:// URI or URN without a fragment: what RFC 8707 `resource` can name.
func validateAPIIdentifier(value any) error {
	s, _ := value.(string)
	if s == "" {
		return nil
	}
	u, err := url.Parse(s)
	if err != nil || u.Fragment != "" || strings.TrimSpace(s) != s ||
		(u.Scheme != "https" || u.Host == "") && (u.Scheme != "urn" || u.Opaque == "") {
		return validation.NewError("validation_error", "Identifier must be an absolute https:// URI or a urn: without a fragment")
	}
	return nil
}

func (r APIUpdateRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Name,
			validation.Required.Error("API name is required"),
			validation.RuneLength(3, 50).Error("API name must be between 3 and 50 characters"),
			validation.Match(resourceSlugPattern).Error("API name must contain only lowercase letters, numbers, and hyphens"),
		),
		validation.Field(&r.DisplayName,
			validation.Required.Error("Display name is required"),
			shared.NotBlank("Display name is required"),
			validation.RuneLength(3, 50).Error("Display name must be between 3 and 50 characters"),
		),
		validation.Field(&r.Description,
			validation.RuneLength(0, 200).Error("Description must be at most 200 characters"),
		),
		validation.Field(&r.Status,
			validation.Required.Error("Status is required"),
			validation.In(shared.StatusActive, shared.StatusInactive).Error("Status must be one of: active, inactive"),
		),
		validation.Field(&r.ServiceUUID,
			validation.Required.Error("Service ID is required"),
			is.UUID.Error("Service ID must be a valid UUID"),
		),
	)
}

func (f APIFilterDTO) Validate() error {
	return validation.ValidateStruct(&f,
		validation.Field(&f.Search,
			validation.When(f.Search != nil,
				validation.RuneLength(0, database.MaxSearchLength).Error("Search must be at most 100 characters"),
			),
		),
		validation.Field(&f.Status,
			validation.When(len(f.Status) > 0,
				validation.Each(validation.In(shared.StatusActive, shared.StatusInactive).Error("Status must be 'active' or 'inactive'")),
			),
		),
		validation.Field(&f.PaginationRequestDTO),
	)
}

func (r APIStatusUpdateDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Status,
			validation.Required.Error("Status is required"),
			validation.In(shared.StatusActive, shared.StatusInactive).Error("Status must be one of: active, inactive"),
		),
	)
}
