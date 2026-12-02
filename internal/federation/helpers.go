package federation

import (
	"encoding/json"
	"errors"

	"gorm.io/gorm"
)

// derefString returns the pointed-to string, or "" when nil.
func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// jsonMarshal is a thin wrapper so callers read intent, not encoding/json.
func jsonMarshal(v any) ([]byte, error) {
	return json.Marshal(v)
}

// jsonUnmarshal is a thin wrapper over encoding/json.Unmarshal.
func jsonUnmarshal(data []byte, v any) error {
	return json.Unmarshal(data, v)
}

// isUniqueViolation reports whether err is a unique-constraint violation, so a
// duplicate (tenant, name) insert becomes a 409 with a specific message. The
// pgx-based driver runs with TranslateError, which maps SQLSTATE 23505 to
// gorm.ErrDuplicatedKey.
func isUniqueViolation(err error) bool {
	return errors.Is(err, gorm.ErrDuplicatedKey)
}
