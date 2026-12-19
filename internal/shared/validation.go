package shared

import (
	"strings"

	validation "github.com/go-ozzo/ozzo-validation/v4"
)

// NotBlank refuses a string that is empty or only whitespace, with msg.
// ozzo's Required counts "   " as present, so a field that must carry a visible
// value (a display name, a version) needs this on top of it. Other value types
// pass, so it also works inside validation.Each.
func NotBlank(msg string) validation.Rule {
	return validation.By(func(value any) error {
		switch s := value.(type) {
		case string:
			if strings.TrimSpace(s) == "" {
				return validation.NewError("validation_blank", msg)
			}
		case *string:
			if s != nil && strings.TrimSpace(*s) == "" {
				return validation.NewError("validation_blank", msg)
			}
		}
		return nil
	})
}
