//go:build integration

package integration_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	authv1 "github.com/maintainerd/maintainerd-auth/api/gen/maintainerd/auth/v1"
	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// IDP-049: an admin who may update users but may not manage the tenant owner
// cannot change the owner's profiles, over REST or gRPC, and setting a default
// profile over gRPC really moves it.
func TestAdminChanges_ProfilesHoldThePrivilegeRule(t *testing.T) {
	_, root := operator(t)
	n := time.Now().UnixNano() % 1_000_000_000
	slug := fmt.Sprintf("prof%d", n)
	tenantUUID, console, owner, pass := regularTenant(t, root, slug)
	session, err := env.Login(console, owner, pass)
	require.NoError(t, err)
	opA, err := harness.StepUp(session)
	require.NoError(t, err)
	tenantID := scalarInt(t, `SELECT tenant_id FROM tenants WHERE tenant_uuid = ?`, tenantUUID)
	do := func(method, path, op string, body any) (int, string) {
		code, raw, err := harness.Do(method, env.Internal.URL+path, op, body)
		require.NoError(t, err)
		return code, string(raw)
	}

	// A helpdesk admin: may update users, holds nothing else.
	perm := scalar(t, `SELECT permission_uuid::text FROM permissions WHERE tenant_id = ? AND name = 'user:update'`, tenantID)
	role := created(t, opA, "/api/v1/roles/", "role_id", map[string]any{"name": fmt.Sprintf("hd-%d", n), "description": "helpdesk", "status": "active"})
	code, body := do(http.MethodPost, "/api/v1/roles/"+role+"/permissions", opA, map[string]any{"permissions": []string{perm}})
	require.Less(t, code, 300, body)
	helpdesk, _ := createUser(t, opA, fmt.Sprintf("hd-%d", n))
	code, body = do(http.MethodPost, "/api/v1/users/"+helpdesk+"/roles", opA, map[string]any{"role_ids": []string{role}})
	require.Less(t, code, 300, body)
	customer, _ := createUser(t, opA, fmt.Sprintf("cust-%d", n))
	ownerUUID := scalar(t, `SELECT u.user_uuid::text FROM tenant_members m JOIN users u ON u.user_id = m.user_id WHERE m.tenant_id = ? AND m.role = 'owner'`, tenantID)

	principal := newServicePrincipal(t, opA, tenantID, tenantUUID, slug)
	profiles := authv1.NewUserProfileServiceClient(grpcConn(t))
	as := func(user string) context.Context { return withBearer(context.Background(), principal.token(t, user)) }

	add := func(user, name string) string {
		return created(t, opA, "/api/v1/users/"+user+"/profiles", "profile_id", map[string]any{"first_name": name})
	}
	isDefault := func(id string) string {
		return scalar(t, `SELECT is_default::text FROM profiles WHERE profile_uuid = ?`, id)
	}
	first, second := add(customer, "First"), add(customer, "Second")
	if isDefault(first) != "true" { // the account was created with a default profile
		first = scalar(t, `SELECT p.profile_uuid::text FROM profiles p JOIN users u ON u.user_id = p.user_id WHERE u.user_uuid = ? AND p.is_default`, customer)
	}
	require.Equal(t, "false", isDefault(second))

	got, err := profiles.SetDefaultUserProfile(as(helpdesk), &authv1.SetDefaultUserProfileRequest{TenantId: tenantUUID, UserId: customer, ProfileId: second})
	require.NoError(t, err)
	assert.True(t, got.GetProfile().GetIsDefault())
	assert.Equal(t, "true", isDefault(second), "the default moved in the database")
	assert.Equal(t, "false", isDefault(first))
	assert.Equal(t, int64(1), scalarInt(t, `SELECT count(*) FROM management_audit_log WHERE action = 'profile.admin_set_default' AND resource_uuid = ?`, second))

	ownersSecond := add(ownerUUID, "Owner")
	_, err = profiles.SetDefaultUserProfile(as(helpdesk), &authv1.SetDefaultUserProfileRequest{TenantId: tenantUUID, UserId: ownerUUID, ProfileId: ownersSecond})
	assert.Equal(t, codes.PermissionDenied, status.Code(err), "%v", err)
	_, err = profiles.UpdateUserProfile(as(helpdesk), &authv1.UpdateUserProfileRequest{TenantId: tenantUUID, UserId: ownerUUID, ProfileId: ownersSecond, FirstName: "Hacked"})
	assert.Equal(t, codes.PermissionDenied, status.Code(err), "%v", err)
	assert.Equal(t, "Owner", scalar(t, `SELECT first_name FROM profiles WHERE profile_uuid = ?`, ownersSecond))
}
