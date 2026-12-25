package client

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func TestClientRoleAssignRequestDTO_Validate(t *testing.T) {
	assert.EqualError(t, ClientRoleAssignRequestDTO{}.Validate(), "role_id is required")
	assert.EqualError(t, ClientRoleAssignRequestDTO{RoleUUID: "admin"}.Validate(), "role_id must be a valid UUID")
	assert.NoError(t, ClientRoleAssignRequestDTO{RoleUUID: uuid.NewString()}.Validate())
}
