package tenant

import (
	"errors"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/go-ozzo/ozzo-validation/v4/is"
	"github.com/google/uuid"
)

func (r TenantMemberAddMemberRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.UserUUID,
			validation.By(requiredUUID("User ID is required")),
		),
		validation.Field(&r.Role,
			validation.Required.Error("Role is required"),
			validation.In("owner", "admin", "member").Error("Role must be 'owner', 'admin', or 'member'"),
		),
	)
}

func (r TenantMemberInviteRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Email,
			validation.Required.Error("Email is required"),
			is.EmailFormat.Error("Email must be a valid email address"),
			validation.RuneLength(3, 255).Error("Email must be at most 255 characters"),
		),
		validation.Field(&r.Role,
			validation.Required.Error("Role is required"),
			validation.In("owner", "admin", "member").Error("Role must be 'owner', 'admin', or 'member'"),
		),
	)
}

func requiredUUID(message string) validation.RuleFunc {
	return func(value any) error {
		id, ok := value.(uuid.UUID)
		if !ok || id == uuid.Nil {
			return errors.New(message)
		}
		return nil
	}
}

func (r TenantMemberUpdateRoleRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Role,
			validation.Required.Error("Role is required"),
			validation.In("owner", "admin", "member").Error("Role must be 'owner', 'admin', or 'member'"),
		),
	)
}

func (r TenantMemberFilterDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Role,
			validation.When(r.Role != nil,
				validation.In("owner", "admin", "member").Error("Role must be 'owner', 'admin', or 'member'"),
			),
		),
		validation.Field(&r.Search, validation.RuneLength(0, 255).Error("Search must not exceed 255 characters")),
		validation.Field(&r.PaginationRequestDTO),
	)
}
