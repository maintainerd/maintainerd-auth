package client

import (
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
)

func validClientCreate() ClientCreateRequestDTO {
	return ClientCreateRequestDTO{
		Name:                 "my-client",
		DisplayName:          "My Auth Client",
		ClientType:           shared.ClientTypeSPA,
		Domain:               "example.com",
		Config:               datatypes.JSON(`{}`),
		Status:               shared.StatusActive,
		IdentityProviderUUID: uuid.New().String(),
	}
}

func TestClientCreateRequestDto_Validate(t *testing.T) {
	t.Run("valid", func(t *testing.T) {
		assert.NoError(t, validClientCreate().Validate())
	})

	t.Run("missing name", func(t *testing.T) {
		d := validClientCreate()
		d.Name = ""
		require.Error(t, d.Validate())
	})

	t.Run("name too short", func(t *testing.T) {
		d := validClientCreate()
		d.Name = "ab"
		require.Error(t, d.Validate())
	})

	t.Run("display_name too short", func(t *testing.T) {
		d := validClientCreate()
		d.DisplayName = "short"
		require.Error(t, d.Validate())
	})

	t.Run("invalid client_type", func(t *testing.T) {
		d := validClientCreate()
		d.ClientType = "desktop"
		require.Error(t, d.Validate())
	})

	t.Run("domain is optional (TEN-014)", func(t *testing.T) {
		d := validClientCreate()
		d.Domain = ""
		require.NoError(t, d.Validate())
	})

	t.Run("a set domain must be a host or https URL", func(t *testing.T) {
		d := validClientCreate()
		d.Domain = "not a host"
		require.Error(t, d.Validate())
	})

	t.Run("missing config", func(t *testing.T) {
		d := validClientCreate()
		d.Config = nil
		require.Error(t, d.Validate())
	})

	t.Run("invalid status", func(t *testing.T) {
		d := validClientCreate()
		d.Status = "unknown"
		require.Error(t, d.Validate())
	})

	t.Run("invalid idp uuid", func(t *testing.T) {
		d := validClientCreate()
		d.IdentityProviderUUID = "not-a-uuid"
		require.Error(t, d.Validate())
	})
}

func TestClientUpdateRequestDto_Validate(t *testing.T) {
	d := ClientUpdateRequestDTO{
		Name:        "my-client",
		DisplayName: "My Auth Client",
		ClientType:  shared.ClientTypeMobile,
		Domain:      "example.com",
		Config:      datatypes.JSON(`{}`),
		Status:      shared.StatusInactive,
	}
	assert.NoError(t, d.Validate())

	d.Name = ""
	require.Error(t, d.Validate())
}

func TestClientURICreateOrUpdateRequestDto_Validate(t *testing.T) {
	d := ClientURICreateOrUpdateRequestDTO{URI: "https://app.example.com/callback", Type: shared.ClientURITypeRedirect}
	assert.NoError(t, d.Validate())

	d.URI = ""
	require.Error(t, d.Validate())

	d.URI = "https://app.example.com/callback"
	d.Type = "bad-type"
	require.Error(t, d.Validate())
}

func TestClientFilterDto_Validate(t *testing.T) {
	t.Run("valid", func(t *testing.T) {
		f := ClientFilterDTO{PaginationRequestDTO: validPagination()}
		assert.NoError(t, f.Validate())
	})

	t.Run("invalid client_type", func(t *testing.T) {
		f := ClientFilterDTO{PaginationRequestDTO: validPagination(), ClientType: []string{"desktop"}}
		require.Error(t, f.Validate())
	})

	t.Run("invalid identity_provider_uuid", func(t *testing.T) {
		s := "not-a-uuid"
		f := ClientFilterDTO{PaginationRequestDTO: validPagination(), IdentityProviderUUID: &s}
		require.Error(t, f.Validate())
	})
}

func TestAddClientAPIsRequestDto_Validate(t *testing.T) {
	assert.NoError(t, AddClientAPIsRequestDTO{APIUUIDs: []uuid.UUID{uuid.New()}}.Validate())
	require.Error(t, AddClientAPIsRequestDTO{}.Validate())
}

func TestAddClientAPIPermissionsRequestDto_Validate(t *testing.T) {
	assert.NoError(t, AddClientAPIPermissionsRequestDTO{PermissionUUIDs: []uuid.UUID{uuid.New()}}.Validate())
	require.Error(t, AddClientAPIPermissionsRequestDTO{}.Validate())
}

func TestAddClientIdentityProviderRequestDto_Validate(t *testing.T) {
	t.Run("valid", func(t *testing.T) {
		d := AddClientIdentityProviderRequestDTO{IdentityProviderUUID: uuid.New().String()}
		assert.NoError(t, d.Validate())
	})
	t.Run("missing identity provider id", func(t *testing.T) {
		require.Error(t, AddClientIdentityProviderRequestDTO{}.Validate())
	})
	t.Run("negative display order", func(t *testing.T) {
		d := AddClientIdentityProviderRequestDTO{IdentityProviderUUID: uuid.New().String(), DisplayOrder: -1}
		require.Error(t, d.Validate())
	})
}

func TestUpdateClientIdentityProviderRequestDto_Validate(t *testing.T) {
	order := func(v int) *int { return &v }

	t.Run("valid", func(t *testing.T) {
		assert.NoError(t, UpdateClientIdentityProviderRequestDTO{DisplayOrder: order(2)}.Validate())
	})
	t.Run("negative display order", func(t *testing.T) {
		require.Error(t, UpdateClientIdentityProviderRequestDTO{DisplayOrder: order(-1)}.Validate())
	})
	// Every field omitted is valid: it means "change nothing", which is what stops
	// a partial console toggle from silently demoting the default provider.
	t.Run("all fields omitted is valid", func(t *testing.T) {
		assert.NoError(t, UpdateClientIdentityProviderRequestDTO{}.Validate())
	})
}

// TEN-027: the server enforces the console's client-name slug.
func TestClientRequestDto_NameSlug(t *testing.T) {
	for _, name := range []string{"Has Space!-1a2b", "UPPER-CASE-1a2b", "dots.and/slashes-1a2b"} {
		c := validClientCreate()
		c.Name = name
		err := c.Validate()
		require.Error(t, err, name)
		assert.Contains(t, err.Error(), "lowercase letters, numbers, hyphens, and underscores", name)

		u := ClientUpdateRequestDTO{Name: name, DisplayName: c.DisplayName, ClientType: c.ClientType, Domain: c.Domain, Config: c.Config, Status: c.Status}
		require.Error(t, u.Validate(), name)
	}
	c := validClientCreate()
	c.Name = "qa_client-9"
	assert.NoError(t, c.Validate())
}

// TEN-028: a display name of only spaces is refused; a padded one is not.
func TestClientRequestDto_BlankDisplayName(t *testing.T) {
	c := validClientCreate()
	c.DisplayName = "        "
	err := c.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "Display Name is required")

	u := ClientUpdateRequestDTO{Name: c.Name, DisplayName: "        ", ClientType: c.ClientType, Domain: c.Domain, Config: c.Config, Status: c.Status}
	require.Error(t, u.Validate())

	c.DisplayName = "  Padded Name  "
	assert.NoError(t, c.Validate())
}
