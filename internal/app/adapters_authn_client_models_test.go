package app

import (
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/client"
)

// TestToAuthnClientCopiesPolicyFields guards the client adapter: a field it
// drops reads as the zero value in authn. AllowMagicLink was dropped, so
// magic-link sign-in was refused for every client; Tenant was dropped, so the
// token realm fell back to "tenant:<id>" on read paths without a preloaded IdP
// tenant.
func TestToAuthnClientCopiesPolicyFields(t *testing.T) {
	yes, no := true, false

	got := toAuthnClient(&client.Client{TenantID: 7, AllowMagicLink: &yes, Tenant: &client.Tenant{TenantID: 7, Name: "acme"}})
	if !got.AllowMagicLink {
		t.Error("AllowMagicLink = true was dropped")
	}
	if got.Tenant == nil || got.Tenant.Name != "acme" {
		t.Errorf("Tenant was dropped: %+v", got.Tenant)
	}

	if toAuthnClient(&client.Client{AllowMagicLink: &no}).AllowMagicLink {
		t.Error("AllowMagicLink = false must stay false")
	}
	if c := toAuthnClient(&client.Client{}); c.AllowMagicLink || c.Tenant != nil {
		t.Errorf("unset fields must stay off: %+v", c)
	}
}
