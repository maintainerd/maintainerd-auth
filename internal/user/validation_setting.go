package user

import (
	"errors"
	"strings"

	validation "github.com/go-ozzo/ozzo-validation/v4"
)

// notBlank refuses a non-nil string that is empty or only whitespace. A nil
// pointer ("leave unchanged") passes. validation.NilOrNotEmpty alone accepts
// "   " (IDP-045).
var notBlank = validation.By(func(v any) error {
	s, ok := v.(*string)
	if !ok || s == nil {
		return nil
	}
	if strings.TrimSpace(*s) == "" {
		return errors.New("cannot be blank")
	}
	return nil
})

func (r UserSettingRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Timezone, validation.NilOrNotEmpty, notBlank, validation.RuneLength(0, 50).Error("Timezone must be at most 50 characters")),
		validation.Field(&r.PreferredLanguage, validation.NilOrNotEmpty, notBlank, validation.RuneLength(2, 10).Error("Preferred language must be 2-10 characters")),
		validation.Field(&r.Locale, validation.NilOrNotEmpty, notBlank, validation.RuneLength(2, 10).Error("Locale must be 2-10 characters")),
	)
}
