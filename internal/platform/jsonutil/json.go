package jsonutil

import (
	"encoding/json"

	"gorm.io/datatypes"
)

// JSONToMap decodes a JSON/JSONB value into a map. Empty or invalid input
// returns an empty map so callers can safely read keys without nil checks.
func JSONToMap(data datatypes.JSON) map[string]any {
	result := make(map[string]any)
	if len(data) == 0 {
		return result
	}

	if err := json.Unmarshal(data, &result); err != nil {
		return make(map[string]any)
	}
	if result == nil {
		return make(map[string]any)
	}
	return result
}

// Int, Bool, String and Strings read a value of a decoded JSON object. A
// missing or mistyped value reads as the zero value; the settings validators
// refuse a mistyped one before it is stored.
func Int(v any) int {
	switch t := v.(type) {
	case int:
		return t
	case int64:
		return int(t)
	case float64:
		return int(t)
	case json.Number:
		n, _ := t.Int64()
		return int(n)
	default:
		return 0
	}
}

func Bool(v any) bool {
	b, _ := v.(bool)
	return b
}

func String(v any) string {
	s, _ := v.(string)
	return s
}

func Strings(v any) []string {
	switch values := v.(type) {
	case []string:
		return append([]string(nil), values...)
	case []any:
		out := make([]string, 0, len(values))
		for _, value := range values {
			if s, ok := value.(string); ok {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}
