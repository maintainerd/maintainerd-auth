package setup

import (
	"crypto/sha256"
	"encoding/base64"
	"regexp"
	"strings"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/valid"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/go-ozzo/ozzo-validation/v4/is"
	"github.com/maintainerd/maintainerd-auth/internal/tenant"
)

func (dto TenantMetadataDTO) Validate() error {
	return validation.ValidateStruct(&dto,
		validation.Field(&dto.ApplicationLogoURL,
			validation.When(dto.ApplicationLogoURL != nil,
				is.URL.Error("Application logo URL must be a valid URL"),
				validation.RuneLength(0, 500).Error("Application logo URL must not exceed 500 characters"),
			),
		),
		validation.Field(&dto.FaviconURL,
			validation.When(dto.FaviconURL != nil,
				is.URL.Error("Favicon URL must be a valid URL"),
				validation.RuneLength(0, 500).Error("Favicon URL must not exceed 500 characters"),
			),
		),
		validation.Field(&dto.Language,
			validation.When(dto.Language != nil,
				validation.RuneLength(2, 10).Error("Language must be between 2 and 10 characters"),
				validation.Match(regexp.MustCompile(`^[a-zA-Z]{2}(-[a-zA-Z]{2})?$`)).Error("Language must be in format 'en' or 'en-US'"),
			),
		),
		validation.Field(&dto.Timezone,
			validation.When(dto.Timezone != nil,
				validation.RuneLength(0, 50).Error("Timezone must not exceed 50 characters"),
			),
		),
		validation.Field(&dto.DateFormat,
			validation.When(dto.DateFormat != nil,
				validation.RuneLength(0, 20).Error("Date format must not exceed 20 characters"),
			),
		),
		validation.Field(&dto.TimeFormat,
			validation.When(dto.TimeFormat != nil,
				validation.RuneLength(0, 20).Error("Time format must not exceed 20 characters"),
			),
		),
		validation.Field(&dto.PrivacyPolicyURL,
			validation.When(dto.PrivacyPolicyURL != nil,
				is.URL.Error("Privacy policy URL must be a valid URL"),
				validation.RuneLength(0, 500).Error("Privacy policy URL must not exceed 500 characters"),
			),
		),
		validation.Field(&dto.TermOfServiceURL,
			validation.When(dto.TermOfServiceURL != nil,
				is.URL.Error("Terms of service URL must be a valid URL"),
				validation.RuneLength(0, 500).Error("Terms of service URL must not exceed 500 characters"),
			),
		),
	)
}

// tenantSlugPattern mirrors internal/tenant's tenantNamePattern: the tenant name
// is a DNS label, not a title — it becomes the tenant subdomain and is what
// ResolveTenantHost matches an incoming Host against.
//
// Setup used to accept `^[a-zA-Z0-9\s\-_\.]+$` up to 100 characters, which let
// the one unauthenticated bootstrap call mint the system tenant as "My Company".
// The tenant package then rejects that same name on every update, so the console
// could never save a tenant edit again — a fresh install locked out of its own
// tenant record.
var tenantSlugPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`)

func (dto CreateTenantRequestDTO) Validate() error {
	return validation.ValidateStruct(&dto,
		validation.Field(&dto.Name,
			validation.Required.Error("Tenant name is required"),
			validation.RuneLength(3, 63).Error("Tenant name must be between 3 and 63 characters"),
			validation.Match(tenantSlugPattern).Error("Tenant name must be a DNS-safe slug: lowercase letters, numbers, and hyphens, starting and ending with an alphanumeric"),
			validation.By(func(value any) error {
				if name, _ := value.(string); tenant.IsReservedSlug(name) {
					return validation.NewError("validation_reserved_slug", "Tenant name is reserved and cannot be used")
				}
				return nil
			}),
		),
		validation.Field(&dto.DisplayName,
			validation.Required.Error("Display name is required"),
			validation.RuneLength(2, 100).Error("Display name must be between 2 and 100 characters"),
		),
		validation.Field(&dto.Description,
			validation.When(dto.Description != nil,
				// 200, not 500: the tenant update DTO caps descriptions at 200, and the
				// console pre-fills its edit form from the stored value — a longer one
				// seeded here comes back as a validation error the operator did not type.
				validation.RuneLength(0, 200).Error("Description must not exceed 200 characters"),
			),
		),
		validation.Field(&dto.Metadata,
			validation.When(dto.Metadata != nil,
				validation.By(func(value any) error {
					metadata, _ := value.(*TenantMetadataDTO)
					return metadata.Validate()
				}),
			),
		),
	)
}

func (dto RegisterControlServiceRequestDTO) Validate() error {
	return validation.ValidateStruct(&dto,
		validation.Field(&dto.Name,
			validation.Required.Error("Service name is required"),
			validation.RuneLength(2, 100).Error("Service name must be between 2 and 100 characters"),
			validation.Match(regexp.MustCompile(`^[a-zA-Z0-9\-_\.]+$`)).Error("Service name contains invalid characters"),
		),
		validation.Field(&dto.DisplayName,
			validation.Required.Error("Display name is required"),
			validation.RuneLength(2, 100).Error("Display name must be between 2 and 100 characters"),
		),
		validation.Field(&dto.Description,
			validation.When(dto.Description != nil,
				validation.RuneLength(0, 500).Error("Description must not exceed 500 characters"),
			),
		),
		validation.Field(&dto.Version,
			validation.When(dto.Version != "",
				validation.RuneLength(1, 50).Error("Version must be between 1 and 50 characters"),
				validation.Match(regexp.MustCompile(`^[a-zA-Z0-9\-_\.]+$`)).Error("Version contains invalid characters"),
			),
		),
	)
}

func (dto CreateAdminRequestDTO) Validate() error {
	return validation.ValidateStruct(&dto,
		// Optional: the wizard asks for an email, and the service derives the
		// username from it (AUN-023, UIX-259). One that is given still obeys the
		// rule, and never has an '@': users.username carries
		// chk_users_username_no_at (IDP-013).
		validation.Field(&dto.Username,
			validation.When(dto.Username != "",
				validation.RuneLength(3, 50).Error("Username must be between 3 and 50 characters"),
				validation.Match(regexp.MustCompile(`^[a-zA-Z0-9_\-\.]+$`)).Error("Username contains invalid characters"),
			),
		),
		validation.Field(&dto.Password,
			validation.Required.Error("Password is required"),
			validation.RuneLength(8, 100).Error("Password must be between 8 and 100 characters"),
		),
		validation.Field(&dto.Email,
			validation.Required.Error("Email is required"),
			valid.Email.Error("Invalid email format"),
			validation.RuneLength(0, 100).Error("Email must not exceed 100 characters"),
		),
	)
}

// controlClientCertBinding is the RFC 8705 thumbprint the control client's
// tokens are bound to (ECO-039): the one the request names, else the verified
// certificate the bootstrap call arrived with. The control plane forces mTLS,
// so only an in-process caller has no certificate; its client stays unbound.
func controlClientCertBinding(req EnsureControlClientRequestDTO) (string, error) {
	named := strings.TrimSpace(req.BoundCertThumbprint)
	if named == "" {
		return req.PeerCertThumbprint, nil
	}
	if raw, err := base64.RawURLEncoding.DecodeString(named); err != nil || len(raw) != sha256.Size {
		return "", apperror.NewValidation("bound_cert_thumbprint must be the base64url-encoded SHA-256 thumbprint of the certificate (43 characters)")
	}
	return named, nil
}
