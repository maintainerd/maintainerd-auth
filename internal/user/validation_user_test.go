package user

import (
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
)

func validUserCreate() UserCreateRequestDTO {
	return UserCreateRequestDTO{
		Username: "testuser",
		Password: "SecurePass1!",
		Status:   shared.StatusActive,
	}
}

func TestUserCreateRequestDto_Validate(t *testing.T) {
	t.Run("valid minimal", func(t *testing.T) {
		assert.NoError(t, validUserCreate().Validate())
	})

	t.Run("username too short", func(t *testing.T) {
		d := validUserCreate()
		d.Username = "ab"
		require.Error(t, d.Validate())
	})

	t.Run("invalid email", func(t *testing.T) {
		d := validUserCreate()
		d.Email = strPtr("not-an-email")
		require.Error(t, d.Validate())
	})

	t.Run("valid email", func(t *testing.T) {
		d := validUserCreate()
		d.Email = strPtr("user@example.com")
		assert.NoError(t, d.Validate())
	})

	t.Run("phone too short", func(t *testing.T) {
		d := validUserCreate()
		d.Phone = strPtr("123")
		require.Error(t, d.Validate())
	})

	t.Run("password required", func(t *testing.T) {
		// The DTO only requires a value; min length/complexity are enforced by the
		// tenant password policy at the service layer, not here.
		d := validUserCreate()
		d.Password = ""
		require.Error(t, d.Validate())
	})

	t.Run("invalid status", func(t *testing.T) {
		d := validUserCreate()
		d.Status = "unknown"
		require.Error(t, d.Validate())
	})

	t.Run("pending status valid", func(t *testing.T) {
		d := validUserCreate()
		d.Status = shared.StatusPending
		assert.NoError(t, d.Validate())
	})
}

func TestUserUpdateRequestDto_Validate(t *testing.T) {
	d := UserUpdateRequestDTO{
		Username: "testuser",
		Status:   shared.StatusActive,
	}
	assert.NoError(t, d.Validate())

	d.Username = ""
	require.Error(t, d.Validate())
}

// TestUserRequestDTOs_MetadataMustBeAnObject: users.metadata carries
// chk_users_metadata_object (DAT-016), so null, arrays and scalars are a 400
// here instead of a 500 from the database.
func TestUserRequestDTOs_MetadataMustBeAnObject(t *testing.T) {
	for _, raw := range []string{"", `{}`, `{"a":1}`} {
		c := validUserCreate()
		c.Metadata = datatypes.JSON(raw)
		assert.NoError(t, c.Validate(), raw)
		u := UserUpdateRequestDTO{Username: "testuser", Status: shared.StatusActive, Metadata: datatypes.JSON(raw)}
		assert.NoError(t, u.Validate(), raw)
	}
	for _, raw := range []string{`null`, `[]`, `"x"`, `1`} {
		c := validUserCreate()
		c.Metadata = datatypes.JSON(raw)
		assert.Error(t, c.Validate(), raw)
		u := UserUpdateRequestDTO{Username: "testuser", Status: shared.StatusActive, Metadata: datatypes.JSON(raw)}
		assert.Error(t, u.Validate(), raw)
	}
}

// IAM-046: an edit that leaves the status out is valid and keeps it.
func TestUserUpdateRequestDto_StatusIsOptional(t *testing.T) {
	assert.NoError(t, UserUpdateRequestDTO{Username: "testuser"}.Validate())
}

func TestUserSetStatusRequestDto_Validate(t *testing.T) {
	assert.NoError(t, UserSetStatusRequestDTO{Status: shared.StatusActive}.Validate())
	assert.NoError(t, UserSetStatusRequestDTO{Status: shared.StatusSuspended}.Validate())
	require.Error(t, UserSetStatusRequestDTO{Status: ""}.Validate())
	require.Error(t, UserSetStatusRequestDTO{Status: "unknown"}.Validate())
}

func TestUserAssignRolesRequestDto_Validate(t *testing.T) {
	t.Run("valid single role", func(t *testing.T) {
		d := UserAssignRolesRequestDTO{RoleUUIDs: []uuid.UUID{uuid.New()}}
		assert.NoError(t, d.Validate())
	})

	t.Run("missing roles", func(t *testing.T) {
		d := UserAssignRolesRequestDTO{}
		require.Error(t, d.Validate())
	})
}

func TestUserFilterDto_Validate(t *testing.T) {
	t.Run("valid with pagination", func(t *testing.T) {
		f := UserFilterDTO{PaginationRequestDTO: validPagination()}
		assert.NoError(t, f.Validate())
	})

	t.Run("invalid status", func(t *testing.T) {
		f := UserFilterDTO{PaginationRequestDTO: validPagination(), Status: []string{"unknown"}}
		require.Error(t, f.Validate())
	})

	t.Run("invalid tenant uuid", func(t *testing.T) {
		s := "not-a-uuid"
		f := UserFilterDTO{PaginationRequestDTO: validPagination(), TenantUUID: &s}
		require.Error(t, f.Validate())
	})

	t.Run("invalid role uuid", func(t *testing.T) {
		s := "not-a-uuid"
		f := UserFilterDTO{PaginationRequestDTO: validPagination(), RoleUUID: &s}
		require.Error(t, f.Validate())
	})
}

func TestUserRoleFilterDto_Validate(t *testing.T) {
	f := UserRoleFilterDTO{PaginationRequestDTO: validPagination()}
	assert.NoError(t, f.Validate())
}

func TestUserIdentityFilterDto_Validate(t *testing.T) {
	f := UserIdentityFilterDTO{PaginationRequestDTO: validPagination()}
	assert.NoError(t, f.Validate())
}
