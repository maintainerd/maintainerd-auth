package iam

import (
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"net/url"
	"strings"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/go-ozzo/ozzo-validation/v4/is"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

func (r APICreateRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Name,
			validation.Required.Error("API name is required"),
			validation.Length(3, 50).Error("API name must be between 3 and 50 characters"),
		),
		validation.Field(&r.DisplayName,
			validation.Required.Error("Display name is required"),
			validation.Length(3, 50).Error("Display name must be between 3 and 50 characters"),
		),
		validation.Field(&r.Description,
			validation.Length(0, 200).Error("Description must be at most 200 characters"),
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
			validation.Length(0, 255).Error("Identifier must be at most 255 characters"),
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
			validation.Length(3, 50).Error("API name must be between 3 and 50 characters"),
		),
		validation.Field(&r.DisplayName,
			validation.Required.Error("Display name is required"),
			validation.Length(3, 50).Error("Display name must be between 3 and 50 characters"),
		),
		validation.Field(&r.Description,
			validation.Length(0, 200).Error("Description must be at most 200 characters"),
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
