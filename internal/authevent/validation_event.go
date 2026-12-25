package authevent

import (
	"errors"
	"time"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
)

// rfc3339Rule requires an RFC 3339 timestamp. A bound the caller sends is applied
// or refused, never dropped (PLT-044).
var rfc3339Rule = validation.By(func(value any) error {
	raw, ok := value.(*string)
	if !ok || raw == nil {
		return nil
	}
	if _, err := time.Parse(time.RFC3339, *raw); err != nil {
		return errors.New("must be an RFC 3339 timestamp, for example 2026-01-02T15:04:05Z")
	}
	return nil
})

// dateRangeRule refuses a range that ends before it starts. It only compares
// bounds that parse; an unparsable one is reported by rfc3339Rule.
func dateRangeRule(from, to *string) validation.Rule {
	return validation.By(func(any) error {
		if from == nil || to == nil {
			return nil
		}
		f, errF := time.Parse(time.RFC3339, *from)
		t, errT := time.Parse(time.RFC3339, *to)
		if errF == nil && errT == nil && f.After(t) {
			return errors.New("date_from must not be after date_to")
		}
		return nil
	})
}

// Validate validates the filter parameters.
func (f AuthEventFilterDTO) Validate() error {
	return validation.ValidateStruct(&f,
		validation.Field(&f.Category,
			validation.NilOrNotEmpty,
			validation.In(
				AuthEventCategoryAuthn,
				AuthEventCategoryAuthz,
				AuthEventCategorySession,
				AuthEventCategoryUser,
				AuthEventCategorySystem,
			).Error("Category must be one of: AUTHN, AUTHZ, SESSION, USER, SYSTEM"),
		),
		validation.Field(&f.Severity,
			validation.NilOrNotEmpty,
			validation.In(
				AuthEventSeverityInfo,
				AuthEventSeverityWarn,
				AuthEventSeverityCritical,
			).Error("Severity must be one of: INFO, WARN, CRITICAL"),
		),
		validation.Field(&f.Result,
			validation.NilOrNotEmpty,
			validation.In(
				AuthEventResultSuccess,
				AuthEventResultFailure,
			).Error("Result must be one of: success, failure"),
		),
		validation.Field(&f.EventType,
			validation.NilOrNotEmpty,
			validation.RuneLength(1, 60).Error("EventType cannot exceed 60 characters"),
		),
		validation.Field(&f.Search,
			validation.When(f.Search != nil,
				validation.RuneLength(0, database.MaxSearchLength).Error("Search must be at most 100 characters"),
			),
		),
		validation.Field(&f.DateFrom, rfc3339Rule, dateRangeRule(f.DateFrom, f.DateTo)),
		validation.Field(&f.DateTo, rfc3339Rule),
		validation.Field(&f.Page,
			validation.Required.Error("Page is required"),
			validation.Min(1).Error("Page must be greater than 0"),
		),
		validation.Field(&f.Limit,
			validation.Required.Error("Limit is required"),
			validation.Min(1).Error("Limit must be greater than 0"),
			validation.Max(100).Error("Limit cannot exceed 100"),
		),
		validation.Field(&f.SortBy,
			validation.RuneLength(0, 50).Error("SortBy cannot exceed 50 characters"),
		),
		validation.Field(&f.SortOrder,
			validation.In(SortOrderAsc, SortOrderDesc).Error("Order must be either 'asc' or 'desc'"),
		),
	)
}
