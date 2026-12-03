package database

import (
	"context"
	"reflect"
	"sync"
	"testing"

	"gorm.io/gorm/schema"
)

func TestNullIfEmptySerializer(t *testing.T) {
	var s NullIfEmptySerializer
	ctx := context.Background()

	for in, want := range map[string]any{"": nil, "a@b.c": "a@b.c"} {
		got, err := s.Value(ctx, nil, reflect.Value{}, in)
		if err != nil || got != want {
			t.Fatalf("Value(%q) = %v, %v; want %v", in, got, err, want)
		}
	}

	type row struct {
		Email string `gorm:"serializer:nullempty"`
	}
	sch, err := schema.Parse(&row{}, &sync.Map{}, schema.NamingStrategy{})
	if err != nil {
		t.Fatal(err)
	}
	field := sch.LookUpField("Email")
	for _, c := range []struct {
		db   any
		want string
	}{{nil, ""}, {"x", "x"}, {[]byte("y"), "y"}} {
		r := row{Email: "stale"}
		if err := s.Scan(ctx, field, reflect.ValueOf(&r), c.db); err != nil {
			t.Fatal(err)
		}
		if db, want := c.db, c.want; r.Email != want {
			t.Fatalf("Scan(%v) = %q; want %q", db, r.Email, want)
		}
	}
	if err := s.Scan(ctx, field, reflect.ValueOf(&row{}), 42); err == nil {
		t.Fatal("a non-string value must be refused")
	}
}
