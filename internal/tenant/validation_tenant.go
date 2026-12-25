package tenant

import (
	"regexp"
	"strings"
	"unicode/utf8"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// tenantNamePattern enforces a DNS-safe subdomain slug: lowercase alphanumerics
// and hyphens, must start and end with an alphanumeric. The name is used as the
// tenant subdomain ({tenant}.auth.maintainerd.local).
var tenantNamePattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`)

var billingReasonPattern = regexp.MustCompile(`^[^\x00-\x1f\x7f]*$`)

// reservedTenantSlugs are names that would shadow a platform host and must never
// be assigned to a tenant. Rejecting them is security-critical: a tenant named
// "console" would otherwise resolve to the system console host.
var reservedTenantSlugs = map[string]struct{}{
	"system":      {},
	"console":     {},
	"api":         {},
	"control-api": {},
	"control":     {},
	"auth":        {},
	"www":         {},
	"admin":       {},
	"root":        {},
	"rabbitmq":    {},
	"prometheus":  {},
	"grafana":     {},
	"signoz":      {},
}

// validateTenantSlug validates a tenant name as a DNS-safe subdomain slug and
// rejects reserved platform slugs. It is enforced at the service layer (create
// and update) so both REST and gRPC creation paths are covered.
func validateTenantSlug(name string) error {
	if name == "" {
		return apperror.NewValidation("Name is required")
	}
	if len(name) > 63 {
		return apperror.NewValidation("Name must not exceed 63 characters")
	}
	if !tenantNamePattern.MatchString(name) {
		return apperror.NewValidation("Name must be a DNS-safe slug: lowercase letters, numbers, and hyphens, starting and ending with an alphanumeric")
	}
	if _, reserved := reservedTenantSlugs[name]; reserved {
		return apperror.NewValidation("Name is reserved and cannot be used")
	}
	return nil
}

// IsReservedSlug reports whether name would shadow a platform host. Setup
// applies it to the system tenant's name too, or the install could never save a
// tenant edit (TEN-020).
func IsReservedSlug(name string) bool {
	_, reserved := reservedTenantSlugs[name]
	return reserved
}

// reservedSlugRule is an ozzo-validation rule that rejects reserved tenant slugs
// at the DTO layer (before the request reaches the service).
func reservedSlugRule(value any) error {
	name, _ := value.(string)
	if _, reserved := reservedTenantSlugs[name]; reserved {
		return validation.NewError("validation_reserved_slug", "Name is reserved and cannot be used")
	}
	return nil
}

// notWhitespaceOnly refuses a non-empty string made only of whitespace: ozzo's
// Required and RuneLength count spaces as characters (UIX-261). An empty string
// passes — whether it is allowed is the field's own Required rule.
func notWhitespaceOnly(message string) validation.RuleFunc {
	return func(value any) error {
		text, _ := value.(string)
		if text != "" && strings.TrimSpace(text) == "" {
			return validation.NewError("validation_blank", message)
		}
		return nil
	}
}

// trimmedRuneLength checks the character count of the string without its
// leading and trailing whitespace, so spaces cannot satisfy a minimum.
func trimmedRuneLength(minLen, maxLen int, message string) validation.RuleFunc {
	return func(value any) error {
		text, _ := value.(string)
		n := utf8.RuneCountInString(strings.TrimSpace(text))
		if n < minLen || n > maxLen {
			return validation.NewError("validation_length", message)
		}
		return nil
	}
}

func (r TenantCreateRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Name,
			validation.Required.Error("Name is required"),
			validation.RuneLength(3, 63).Error("Name must be between 3 and 63 characters"),
			validation.Match(tenantNamePattern).Error("Name must be a DNS-safe slug: lowercase letters, numbers, and hyphens, starting and ending with an alphanumeric"),
			validation.By(reservedSlugRule),
		),
		// tenants.display_name is VARCHAR(255): count characters, not bytes, as the
		// column does (TEN-029). A longer one reached the database and answered 500.
		validation.Field(&r.DisplayName,
			validation.RuneLength(0, 255).Error("Display name must not exceed 255 characters"),
			validation.By(notWhitespaceOnly("Display name cannot be only spaces")),
		),
		validation.Field(&r.Description,
			validation.Required.Error("Description is required"),
			validation.By(trimmedRuneLength(8, 200, "Description must be between 8 and 200 characters")),
		),
		// Status is accepted for compatibility and ignored: a tenant is always
		// created pending (MTN-018).
		validation.Field(&r.Status,
			validation.In(shared.StatusActive, shared.StatusInactive, shared.StatusPending, shared.StatusSuspended).Error("Status must be active, inactive, pending, or suspended"),
		),
	)
}

func (r TenantUpdateRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Name,
			validation.Required.Error("Name is required"),
			validation.RuneLength(3, 63).Error("Name must be between 3 and 63 characters"),
			validation.Match(tenantNamePattern).Error("Name must be a DNS-safe slug: lowercase letters, numbers, and hyphens, starting and ending with an alphanumeric"),
			// No reserved-slug rule here: the service checks it on a rename only,
			// so the root keeps its reserved name and edits its display name (MTN-022).
		),
		// tenants.display_name is VARCHAR(255): count characters, not bytes, as the
		// column does (TEN-029). A longer one reached the database and answered 500.
		validation.Field(&r.DisplayName,
			validation.RuneLength(0, 255).Error("Display name must not exceed 255 characters"),
			validation.By(notWhitespaceOnly("Display name cannot be only spaces")),
		),
		validation.Field(&r.Description,
			validation.Required.Error("Description is required"),
			validation.By(trimmedRuneLength(8, 200, "Description must be between 8 and 200 characters")),
		),
		validation.Field(&r.Status,
			validation.Required.Error("Status is required"),
			validation.In(shared.StatusActive, shared.StatusInactive, shared.StatusPending, shared.StatusSuspended).Error("Status must be active, inactive, pending, or suspended"),
		),
	)
}

func (r TenantDeleteRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.ConfirmName, validation.Required.Error("confirm_name is required: type the tenant's name to confirm")),
	)
}

func (r TenantSetStatusRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Status,
			validation.Required.Error("Status is required"),
			validation.In(shared.StatusActive, shared.StatusInactive, shared.StatusPending, shared.StatusSuspended).Error("Status must be active, inactive, pending, or suspended"),
		),
	)
}

func (r TenantSetBillingStatusRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Status,
			validation.Required.Error("Status is required"),
			validation.In(shared.StatusActive, shared.StatusSuspended).Error("Status must be active or suspended"),
		),
		validation.Field(&r.Reason,
			validation.Required.Error("Reason is required"),
			validation.RuneLength(1, 256).Error("Reason must be at most 256 characters"),
			// One line in the audit trail: no newlines or other control characters.
			validation.Match(billingReasonPattern).Error("Reason must not contain control characters"),
		),
	)
}

func (r TenantFilterDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.PaginationRequestDTO),
	)
}
