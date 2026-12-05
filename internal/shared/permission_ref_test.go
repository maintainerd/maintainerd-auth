package shared

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPermissionNames(t *testing.T) {
	t.Run("returns names in order", func(t *testing.T) {
		refs := []PermissionRef{{ID: 1, Name: "role:read"}, {ID: 2, Name: "public:login"}}
		assert.Equal(t, []string{"role:read", "public:login"}, PermissionNames(refs))
	})
	t.Run("nil input yields empty slice", func(t *testing.T) {
		got := PermissionNames(nil)
		assert.NotNil(t, got)
		assert.Empty(t, got)
	})
}

func TestFirstUnheldElevatedPermissionRef(t *testing.T) {
	apiA := PermissionRef{ID: 10, Name: "users:read"}
	apiB := PermissionRef{ID: 20, Name: "users:read"} // same name, other API (IAM-003)
	tests := []struct {
		name     string
		granting []PermissionRef
		held     []PermissionRef
		want     string
	}{
		{"nothing granted", nil, []PermissionRef{apiA}, ""},
		{"elevated row held", []PermissionRef{apiA}, []PermissionRef{apiA}, ""},
		{"non-elevated rows are skipped even when unheld",
			[]PermissionRef{{ID: 1, Name: "public:login"}, {ID: 2, Name: "account:profile:read:self"}}, nil, ""},
		{"elevated row unheld", []PermissionRef{apiA}, nil, "users:read"},
		{"same name on another API does not satisfy", []PermissionRef{apiB}, []PermissionRef{apiA}, "users:read"},
		{"returns the first unheld elevated row",
			[]PermissionRef{{ID: 1, Name: "public:login"}, apiA, {ID: 3, Name: "role:delete"}},
			[]PermissionRef{apiA}, "role:delete"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, FirstUnheldElevatedPermissionRef(tc.granting, tc.held))
		})
	}
}
