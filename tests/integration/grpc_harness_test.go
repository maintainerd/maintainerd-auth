//go:build integration

package integration_test

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/test/bufconn"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/server"
	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// grpcConn serves the production gRPC surface and interceptor chain of the
// harness app over bufconn, as the system IAM instance with the control plane
// on (both restored on cleanup).
func grpcConn(t *testing.T) *grpc.ClientConn {
	t.Helper()
	return grpcConnTo(t, env.App.ServerApplication())
}

// grpcConnTo is grpcConn for another app (a second instance on its own DB).
func grpcConnTo(t *testing.T, application *server.Application) *grpc.ClientConn {
	t.Helper()
	asSystemControlPlane(t)
	lis := bufconn.Listen(1 << 20)
	s := server.NewTestGRPCServer(application)
	go func() { _ = s.Serve(lis) }()
	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials())) // nosemgrep: bufconn, in-process
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = conn.Close()
		s.Stop()
	})
	return conn
}

// asSystemControlPlane runs the test as the ecosystem's system IAM instance
// with the control plane on, restoring both afterwards.
func asSystemControlPlane(t *testing.T) {
	t.Helper()
	prevCP, prevRole := config.ControlPlaneEnabled, config.InstanceRole
	config.ControlPlaneEnabled, config.InstanceRole = true, config.InstanceRoleSystem
	t.Cleanup(func() { config.ControlPlaneEnabled, config.InstanceRole = prevCP, prevRole })
}

// servicePrincipal is a service of a tenant that may call every gRPC
// permission of that tenant: its first service gets an allow policy listing
// every permission the tenant has, attached through the REST API by op (the
// tenant's stepped-up owner).
type servicePrincipal struct {
	name, clientID, tenantUUID string
}

func newServicePrincipal(t *testing.T, op string, tenantID int64, tenantUUID, tenantName string) servicePrincipal {
	t.Helper()
	var actions []string
	require.NoError(t, env.DB.Raw(`SELECT name FROM permissions WHERE tenant_id = ? AND deleted_at IS NULL ORDER BY name`, tenantID).Scan(&actions).Error)
	require.NotEmpty(t, actions)
	svcUUID := scalar(t, `SELECT service_uuid::text FROM services WHERE tenant_id = ? ORDER BY service_id LIMIT 1`, tenantID)
	name := scalar(t, `SELECT name FROM services WHERE service_uuid = ?`, svcUUID)
	var statements []map[string]any
	for len(actions) > 0 { // at most 100 actions per statement
		n := min(100, len(actions))
		statements = append(statements, map[string]any{"effect": "allow", "action": actions[:n],
			// The coarse check names the RPC; role wiring re-asks on the permission MRN.
			"resource": []string{"/maintainerd.auth.v1.*", "mrn:auth:" + tenantName + "::permission/*"}})
		actions = actions[n:]
	}
	policy := created(t, op, "/api/v1/policies/", "policy_id", map[string]any{
		"name": fmt.Sprintf("grpc-all-%d", time.Now().UnixNano()), "version": "v1", "status": "active",
		"document": map[string]any{"version": "v1", "statement": statements},
	})
	status, body, err := harness.Do(http.MethodPost, env.Internal.URL+"/api/v1/services/"+svcUUID+"/policies/"+policy, op, map[string]any{})
	require.NoError(t, err)
	require.Less(t, status, 300, string(body))
	return servicePrincipal{name: name, clientID: "grpc-" + uuid.NewString()[:8], tenantUUID: tenantUUID}
}

// token mints what a client_credentials grant gives the principal (svc,
// sub_type service, aud == client_id), stepped up. With a non-empty
// delegatingUser it is an RFC 8693 delegated token (act names the client).
func (p servicePrincipal) token(t *testing.T, delegatingUser string) string {
	t.Helper()
	sub, extra := p.clientID, map[string]any(nil)
	if delegatingUser != "" {
		sub, extra = delegatingUser, map[string]any{"act": map[string]any{"sub": p.clientID}}
	}
	tok, err := jwt.GenerateAccessTokenWithOptions(sub, "", config.AppPublicHostname, p.clientID, p.clientID, "grpc", &jwt.AccessTokenOptions{
		Service: p.name, SubjectType: "service", TenantUUID: p.tenantUUID,
		ACR: jwt.ACRLevel2, AMR: []string{"pwd", "otp"}, AuthTime: time.Now(), ExtraClaims: extra,
	})
	require.NoError(t, err)
	return tok
}

func withBearer(ctx context.Context, token string) context.Context {
	return metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+token)
}

// needsActor reports whether the call was refused for want of a delegating
// user: by the interceptor (grpcActorRequiredMethods) or by a handler that
// acts only for a human.
func needsActor(err error) bool {
	return err != nil && (strings.Contains(err.Error(), "(delegation) claim") || strings.Contains(err.Error(), "requires a user principal"))
}
