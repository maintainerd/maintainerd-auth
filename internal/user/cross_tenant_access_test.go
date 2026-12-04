package user

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
)

// MTN-004: a root-IT call granted on tenant 7 by the cross-tenant rule passes
// the same-tenant check there; any other context stays strict.
func TestValidateActorTenant(t *testing.T) {
	rootOp := &User{UserIdentities: []UserIdentity{{TenantID: 1}}}
	target := &Tenant{TenantID: 7}
	granted := tenancy.With(context.Background(), &tenancy.Scope{TenantID: 7, ActorTenant: 1, CrossTenant: true})
	assert.NoError(t, validateActorTenant(granted, rootOp, target))
	assert.Error(t, validateActorTenant(context.Background(), rootOp, target), "no grant")
	assert.Error(t, validateActorTenant(granted, rootOp, &Tenant{TenantID: 8}), "granted another tenant")
}
