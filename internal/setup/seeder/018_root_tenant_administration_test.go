package seeder

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	model "github.com/maintainerd/maintainerd-auth/internal/iam"
)

// MTN-004: the root super-admin's seeded policy lets the cross-tenant rule
// pass tenant administration on any tenant's MRN, and nothing else.
func TestRootTenantAdministrationDocument(t *testing.T) {
	var doc model.PolicyDocument
	require.NoError(t, json.Unmarshal([]byte(rootTenantAdministrationDocument), &doc))
	ask := func(action string) bool {
		return model.Evaluate([]model.PolicyDocument{doc}, model.AuthzRequest{Action: action, Resource: "mrn:auth:acme::tenant/0b7c"}).Allowed
	}
	assert.True(t, ask("tenant:update"))
	assert.True(t, ask("tenant:delete"))
	assert.True(t, ask("tenant-setting:update"))
	assert.False(t, ask("user:update"), "root IT reaches other tenants' users only with a grant of its own")
}
