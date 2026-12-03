package authn

import (
	"reflect"
	"testing"
)

// DAT-019 item 5: authn's projections carry a subset of their table's columns,
// so a full-row save through one would zero every column it does not carry.
// The consumer ports expose no CreateOrUpdate, and Create only where authn
// creates rows.
func TestAuthnProjectionPortsCannotSaveWholeRows(t *testing.T) {
	ports := map[string]reflect.Type{
		"ClientRepository":           reflect.TypeOf((*ClientRepository)(nil)).Elem(),
		"IdentityProviderRepository": reflect.TypeOf((*IdentityProviderRepository)(nil)).Elem(),
		"RoleRepository":             reflect.TypeOf((*RoleRepository)(nil)).Elem(),
		"InviteRepository":           reflect.TypeOf((*InviteRepository)(nil)).Elem(),
		"UserRepository":             reflect.TypeOf((*UserRepository)(nil)).Elem(),
		"UserIdentityRepository":     reflect.TypeOf((*UserIdentityRepository)(nil)).Elem(),
		"UserTokenRepository":        reflect.TypeOf((*UserTokenRepository)(nil)).Elem(),
		"UserRoleRepository":         reflect.TypeOf((*UserRoleRepository)(nil)).Elem(),
	}
	readOnly := map[string]bool{"ClientRepository": true, "IdentityProviderRepository": true, "RoleRepository": true, "InviteRepository": true}
	for name, typ := range ports {
		if _, ok := typ.MethodByName("CreateOrUpdate"); ok {
			t.Errorf("%s exposes CreateOrUpdate", name)
		}
		if _, ok := typ.MethodByName("Create"); ok && readOnly[name] {
			t.Errorf("%s exposes Create, but authn never creates that row", name)
		}
	}
}
