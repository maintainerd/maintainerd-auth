package tenant

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validTenantCreate() TenantCreateRequestDTO {
	return TenantCreateRequestDTO{
		Name:        "my-tenant",
		Description: "A test tenant description",
		Status:      shared.StatusActive,
	}
}

func TestTenantCreateRequestDto_Validate(t *testing.T) {
	t.Run("valid", func(t *testing.T) {
		assert.NoError(t, validTenantCreate().Validate())
	})

	t.Run("whitespace-only display name or description is refused", func(t *testing.T) {
		d := validTenantCreate()
		d.DisplayName = "     "
		require.Error(t, d.Validate())

		d = validTenantCreate()
		d.Description = "        "
		require.Error(t, d.Validate())

		d = validTenantCreate()
		d.Description = "  short  "
		require.Error(t, d.Validate(), "spaces do not count towards the minimum")

		u := TenantUpdateRequestDTO{Name: "my-tenant", DisplayName: "   ", Description: "A test tenant description", Status: shared.StatusActive}
		require.Error(t, u.Validate())
		u.DisplayName = "Acme"
		u.Description = "        "
		require.Error(t, u.Validate())
		u.Description = "  A test tenant description  "
		assert.NoError(t, u.Validate())
	})

	t.Run("missing name", func(t *testing.T) {
		d := validTenantCreate()
		d.Name = ""
		require.Error(t, d.Validate())
	})

	t.Run("name too short", func(t *testing.T) {
		d := validTenantCreate()
		d.Name = "ab"
		require.Error(t, d.Validate())
	})

	t.Run("name with uppercase invalid", func(t *testing.T) {
		d := validTenantCreate()
		d.Name = "MyTenant"
		require.Error(t, d.Validate())
	})

	t.Run("name with underscore invalid", func(t *testing.T) {
		d := validTenantCreate()
		d.Name = "my_tenant"
		require.Error(t, d.Validate())
	})

	t.Run("valid name with hyphens and numbers", func(t *testing.T) {
		d := validTenantCreate()
		d.Name = "my-tenant-2"
		assert.NoError(t, d.Validate())
	})

	t.Run("description too short", func(t *testing.T) {
		d := validTenantCreate()
		d.Description = "short"
		require.Error(t, d.Validate())
	})

	t.Run("invalid status", func(t *testing.T) {
		d := validTenantCreate()
		d.Status = "unknown"
		require.Error(t, d.Validate())
	})

	t.Run("suspended status valid", func(t *testing.T) {
		d := validTenantCreate()
		d.Status = shared.StatusSuspended
		assert.NoError(t, d.Validate())
	})
}

func TestTenantUpdateRequestDto_Validate(t *testing.T) {
	t.Run("valid", func(t *testing.T) {
		d := TenantUpdateRequestDTO{
			Name:        "updated-tenant",
			Description: "An updated tenant description",
			Status:      shared.StatusInactive,
		}
		assert.NoError(t, d.Validate())
	})

	t.Run("missing name", func(t *testing.T) {
		d := TenantUpdateRequestDTO{
			Name:        "",
			Description: "An updated tenant description",
			Status:      shared.StatusActive,
		}
		require.Error(t, d.Validate())
	})

	t.Run("name too short", func(t *testing.T) {
		d := TenantUpdateRequestDTO{
			Name:        "ab",
			Description: "An updated tenant description",
			Status:      shared.StatusActive,
		}
		require.Error(t, d.Validate())
	})

	t.Run("name with uppercase invalid", func(t *testing.T) {
		d := TenantUpdateRequestDTO{
			Name:        "UpdatedTenant",
			Description: "An updated tenant description",
			Status:      shared.StatusActive,
		}
		require.Error(t, d.Validate())
	})

	t.Run("description too short", func(t *testing.T) {
		d := TenantUpdateRequestDTO{
			Name:        "updated-tenant",
			Description: "short",
			Status:      shared.StatusActive,
		}
		require.Error(t, d.Validate())
	})

	t.Run("invalid status", func(t *testing.T) {
		d := TenantUpdateRequestDTO{
			Name:        "updated-tenant",
			Description: "An updated tenant description",
			Status:      "unknown",
		}
		require.Error(t, d.Validate())
	})
}

func TestTenantFilterDto_Validate(t *testing.T) {
	t.Run("valid with pagination", func(t *testing.T) {
		f := TenantFilterDTO{PaginationRequestDTO: validPagination()}
		assert.NoError(t, f.Validate())
	})

	t.Run("invalid pagination", func(t *testing.T) {
		f := TenantFilterDTO{PaginationRequestDTO: PaginationRequestDTO{Page: 0, Limit: 0}}
		require.Error(t, f.Validate())
	})
}

func TestTenantSetStatusRequestDto_Validate(t *testing.T) {
	assert.NoError(t, TenantSetStatusRequestDTO{Status: shared.StatusActive}.Validate())
	assert.NoError(t, TenantSetStatusRequestDTO{Status: shared.StatusSuspended}.Validate())
	require.Error(t, TenantSetStatusRequestDTO{Status: ""}.Validate())
	require.Error(t, TenantSetStatusRequestDTO{Status: "deleted"}.Validate())
}

// ------ TenantMember tests ------

func TestTenantMemberAddMemberRequestDto_Validate(t *testing.T) {
	t.Run("valid owner", func(t *testing.T) {
		d := TenantMemberAddMemberRequestDTO{UserUUID: uuid.New(), Role: "owner"}
		assert.NoError(t, d.Validate())
	})

	t.Run("valid member", func(t *testing.T) {
		d := TenantMemberAddMemberRequestDTO{UserUUID: uuid.New(), Role: "member"}
		assert.NoError(t, d.Validate())
	})

	t.Run("valid admin", func(t *testing.T) {
		d := TenantMemberAddMemberRequestDTO{UserUUID: uuid.New(), Role: "admin"}
		assert.NoError(t, d.Validate())
	})

	t.Run("invalid role", func(t *testing.T) {
		d := TenantMemberAddMemberRequestDTO{UserUUID: uuid.New(), Role: "superuser"}
		require.Error(t, d.Validate())
	})

	t.Run("missing UserUUID", func(t *testing.T) {
		d := TenantMemberAddMemberRequestDTO{UserUUID: uuid.Nil, Role: "member"}
		require.Error(t, d.Validate())
	})
}

func TestTenantMemberUpdateRoleRequestDto_Validate(t *testing.T) {
	assert.NoError(t, TenantMemberUpdateRoleRequestDTO{Role: "owner"}.Validate())
	assert.NoError(t, TenantMemberUpdateRoleRequestDTO{Role: "member"}.Validate())
	assert.NoError(t, TenantMemberUpdateRoleRequestDTO{Role: "admin"}.Validate())
	require.Error(t, TenantMemberUpdateRoleRequestDTO{Role: "superuser"}.Validate())
	require.Error(t, TenantMemberUpdateRoleRequestDTO{Role: ""}.Validate())
}

func TestTenantMemberFilterDto_Validate(t *testing.T) {
	t.Run("valid", func(t *testing.T) {
		f := TenantMemberFilterDTO{PaginationRequestDTO: validPagination()}
		assert.NoError(t, f.Validate())
	})

	t.Run("valid admin role filter", func(t *testing.T) {
		role := "admin"
		f := TenantMemberFilterDTO{PaginationRequestDTO: validPagination(), Role: &role}
		assert.NoError(t, f.Validate())
	})

	t.Run("invalid role filter", func(t *testing.T) {
		bad := "superuser"
		f := TenantMemberFilterDTO{PaginationRequestDTO: validPagination(), Role: &bad}
		require.Error(t, f.Validate())
	})
}

// TEN-029: tenants.display_name is VARCHAR(255); longer answered 500. The rule
// counts characters, so 255 multi-byte characters pass and 256 do not.
func TestTenantDisplayName_Length(t *testing.T) {
	for name, display := range map[string]string{
		"empty":          "",
		"255 characters": strings.Repeat("a", 255),
		"255 wide runes": strings.Repeat("é", 255),
		"255 three-byte": strings.Repeat("日", 255),
	} {
		t.Run("create accepts "+name, func(t *testing.T) {
			d := validTenantCreate()
			d.DisplayName = display
			assert.NoError(t, d.Validate())
		})
	}
	for name, display := range map[string]string{
		"256 characters": strings.Repeat("a", 256),
		"256 wide runes": strings.Repeat("日", 256),
	} {
		t.Run("create refuses "+name, func(t *testing.T) {
			d := validTenantCreate()
			d.DisplayName = display
			err := d.Validate()
			require.Error(t, err)
			assert.Contains(t, err.Error(), "display_name")
		})
		t.Run("update refuses "+name, func(t *testing.T) {
			d := TenantUpdateRequestDTO{Name: "updated-tenant", DisplayName: display, Description: "An updated tenant description", Status: shared.StatusActive}
			require.Error(t, d.Validate())
		})
	}
}
