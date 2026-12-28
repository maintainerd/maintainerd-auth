package branding

import (
	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

func (r EmailTemplateUpdateRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Subject,
			validation.Required.Error("Subject is required"),
			validation.By(notBlank("Subject is required")),
			validation.RuneLength(1, emailSubjectMaxLength).Error("Subject must be between 1 and 255 characters"),
			validation.By(plainSubject),
		),
		validation.Field(&r.BodyHTML,
			validation.Required.Error("Body HTML is required"),
			validation.By(notBlank("Body HTML is required")),
			validation.RuneLength(1, emailBodyMaxLength).Error("Body HTML must not exceed 100000 characters"),
			validation.By(parsesAsHTMLTemplate("Body HTML")),
		),
		validation.Field(&r.BodyPlain,
			validation.RuneLength(0, emailBodyMaxLength).Error("Body plain must not exceed 100000 characters"),
			validation.By(parsesAsTextTemplate("Body plain")),
		),
		validation.Field(&r.Status,
			validation.In(shared.StatusActive, shared.StatusInactive).Error("Status must be 'active' or 'inactive'"),
		),
	)
}

func (r EmailTemplateUpdateStatusRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Status,
			validation.Required.Error("Status is required"),
			validation.In(shared.StatusActive, shared.StatusInactive).Error("Status must be 'active' or 'inactive'"),
		),
	)
}

func (f EmailTemplateFilterDTO) Validate() error {
	return validation.ValidateStruct(&f,
		validation.Field(&f.Status,
			validation.When(len(f.Status) > 0,
				validation.Each(validation.In(shared.StatusActive, shared.StatusInactive).Error("Status must be 'active' or 'inactive'")),
			),
		),
		validation.Field(&f.PaginationRequestDTO),
	)
}
