package secpolicy

import (
	"net"
	"strings"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// ipOrCIDR accepts what the INET column stores and the matcher evaluates: an
// IPv4 or IPv6 address, or a CIDR range (TEN-021). The DTO used to take only a
// single IPv4 address, so office ranges and IPv6 clients could not be expressed.
func ipOrCIDR(value any) error {
	s, _ := value.(string)
	if s == "" || net.ParseIP(s) != nil {
		return nil
	}
	if _, _, err := net.ParseCIDR(s); err == nil {
		return nil
	}
	return validation.NewError("validation_ip_or_cidr", "IP address must be an IPv4/IPv6 address or CIDR range")
}

// ipRuleDescriptionMaxLength is the most characters a rule description holds.
const ipRuleDescriptionMaxLength = 500

// notBlankIfSet refuses a text that is set but only whitespace. An empty text is
// "not provided" and stays the caller's choice (PLT-046).
func notBlankIfSet(message string) validation.RuleFunc {
	return func(value any) error {
		s, _ := value.(string)
		if s != "" && strings.TrimSpace(s) == "" {
			return validation.NewError("validation_blank", message)
		}
		return nil
	}
}

// Validate validates the IP restriction rule create request.
func (r IPRestrictionRuleCreateRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Description,
			validation.RuneLength(0, ipRuleDescriptionMaxLength).Error("Description must not exceed 500 characters"),
			validation.By(notBlankIfSet("Description must not be blank")),
		),
		validation.Field(&r.Type,
			validation.Required.Error("Type is required"),
			validation.In(shared.IPRuleTypeAllow, shared.IPRuleTypeDeny).Error("Type must be 'allow' or 'deny'"),
		),
		validation.Field(&r.IPAddress,
			validation.Required.Error("IP address is required"),
			validation.By(ipOrCIDR),
			validation.RuneLength(1, 50).Error("IP address must be between 1 and 50 characters"),
		),
		validation.Field(&r.Status,
			validation.In(shared.StatusActive, shared.StatusInactive).Error("Status must be 'active' or 'inactive'"),
		),
	)
}

// Validate validates the IP restriction rule update request.
func (r IPRestrictionRuleUpdateRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Description,
			validation.RuneLength(0, ipRuleDescriptionMaxLength).Error("Description must not exceed 500 characters"),
			validation.By(notBlankIfSet("Description must not be blank")),
		),
		validation.Field(&r.Type,
			validation.Required.Error("Type is required"),
			validation.In(shared.IPRuleTypeAllow, shared.IPRuleTypeDeny).Error("Type must be 'allow' or 'deny'"),
		),
		validation.Field(&r.IPAddress,
			validation.Required.Error("IP address is required"),
			validation.By(ipOrCIDR),
			validation.RuneLength(1, 50).Error("IP address must be between 1 and 50 characters"),
		),
		validation.Field(&r.Status,
			validation.In(shared.StatusActive, shared.StatusInactive).Error("Status must be 'active' or 'inactive'"),
		),
	)
}

// Validate validates the IP restriction rule status update request.
func (r IPRestrictionRuleUpdateStatusRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Status,
			validation.Required.Error("Status is required"),
			validation.In(shared.StatusActive, shared.StatusInactive).Error("Status must be 'active' or 'inactive'"),
		),
	)
}

// Validate validates the IP restriction rule filter parameters.
func (f IPRestrictionRuleFilterDTO) Validate() error {
	return validation.ValidateStruct(&f,
		validation.Field(&f.Type,
			validation.When(f.Type != nil, validation.In(shared.IPRuleTypeAllow, shared.IPRuleTypeDeny).Error("Type must be 'allow' or 'deny'")),
		),
		validation.Field(&f.PaginationRequestDTO),
	)
}
