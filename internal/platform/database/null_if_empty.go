package database

import (
	"context"
	"fmt"
	"reflect"

	"gorm.io/gorm/schema"
)

// NullIfEmptySerializer is the GORM serializer "nullempty": a string field
// tagged `serializer:nullempty` is written as NULL when it is "" and read back
// as "" from NULL. It lets a non-pointer field map an optional column (such as
// users.email) without storing the empty string as a second "absent" (DAT-007).
type NullIfEmptySerializer struct{}

func init() { schema.RegisterSerializer("nullempty", NullIfEmptySerializer{}) }

// Scan reads NULL as "".
func (NullIfEmptySerializer) Scan(ctx context.Context, field *schema.Field, dst reflect.Value, dbValue any) error {
	var s string
	switch v := dbValue.(type) {
	case nil:
	case string:
		s = v
	case []byte:
		s = string(v)
	default:
		return fmt.Errorf("nullempty: unsupported value %T for %s", dbValue, field.Name)
	}
	field.ReflectValueOf(ctx, dst).SetString(s)
	return nil
}

// Value writes "" as NULL.
func (NullIfEmptySerializer) Value(_ context.Context, _ *schema.Field, _ reflect.Value, fieldValue any) (any, error) {
	if s, _ := fieldValue.(string); s != "" {
		return s, nil
	}
	return nil, nil
}
