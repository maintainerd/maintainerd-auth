//go:build integration

package integration_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/dynamicpb"

	authv1 "github.com/maintainerd/maintainerd-auth/internal/platform/gen/go/maintainerd/auth"
)

// tenantSnapshot is a digest of every row of tenantID in every table that has
// a tenant_id, except the logs a refused call is allowed to append to.
func tenantSnapshot(t *testing.T, tenantID int64) map[string]string {
	t.Helper()
	var tables []string
	require.NoError(t, env.DB.Raw(`SELECT table_name FROM information_schema.columns
		WHERE table_schema = 'public' AND column_name = 'tenant_id'
		  AND table_name NOT IN ('auth_events', 'management_audit_log', 'integration_event_outbox')
		ORDER BY table_name`).Scan(&tables).Error)
	out := map[string]string{}
	for _, tbl := range tables {
		var digest string
		require.NoError(t, env.DB.Raw(`SELECT coalesce(md5(string_agg(t::text, '|' ORDER BY t::text)), '') FROM `+tbl+` t WHERE tenant_id = ?`, tenantID).Scan(&digest).Error)
		out[tbl] = digest
	}
	return out
}

// TestTenantIsolation_GRPCMatrix (TST-013 case 4): a service principal of
// tenant A, allowed every permission of A, calls every tenant-scoped RPC of
// the gRPC surface naming its own tenant and tenant B's resources in every
// other id field (and again with ids that exist nowhere). The methods and
// fields come from the proto descriptors, so a new RPC joins by itself.
// Asserted: never OK with B's ids, the same status code as for missing ids
// (no existence oracle), B's id never echoed, and none of B's rows changed.
// Methods that need a delegating human run with A's owner as the actor.
func TestTenantIsolation_GRPCMatrix(t *testing.T) {
	p := newTenantPair(t, "grpc")
	conn := grpcConn(t)
	principal := newServicePrincipal(t, p.opA, p.idA, p.uuidA, p.slugA)
	ownerA := scalar(t, `SELECT user_uuid::text FROM users WHERE tenant_id = ? AND username LIKE '%-owner' ORDER BY user_id LIMIT 1`, p.idA)
	serviceToken, delegated := principal.token(t, ""), principal.token(t, ownerA)

	// One live resource of tenant B per kind of id.
	created(t, p.opB, "/api/v1/roles/", "role_id", map[string]any{"name": "grpc-victim-role", "description": "TST-013", "status": "active"})
	created(t, p.opB, "/api/v1/policies/", "policy_id", policyBody("grpc-victim-policy"))
	createUser(t, p.opB, "grpc-victim-"+uuid.NewString()[:8])
	victims := map[string]string{}
	victim := func(field string) string {
		stem := strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(field, "s"), "_id"), "_uuid")
		param := stem + "_uuid"
		if v, ok := victims[param]; ok {
			return v
		}
		var id string
		if table := uuidTable(t, param); table != "" {
			_ = env.DB.Raw(`SELECT `+param+`::text FROM `+table+` WHERE tenant_id = ? ORDER BY 1 LIMIT 1`, p.idB).Scan(&id).Error
		}
		victims[param] = id
		return id
	}

	services := []string{
		authv1.TenantService_ServiceDesc.ServiceName, authv1.TenantSettingService_ServiceDesc.ServiceName,
		authv1.ServiceService_ServiceDesc.ServiceName, authv1.APIService_ServiceDesc.ServiceName,
		authv1.PermissionService_ServiceDesc.ServiceName, authv1.PolicyService_ServiceDesc.ServiceName,
		authv1.RoleService_ServiceDesc.ServiceName, authv1.ClientService_ServiceDesc.ServiceName,
		authv1.UserService_ServiceDesc.ServiceName, authv1.UserProfileService_ServiceDesc.ServiceName,
		authv1.WorkloadIdentityFederationService_ServiceDesc.ServiceName,
	}
	before := tenantSnapshot(t, p.idB)
	var checked, reachedLookup int
	codesSeen := map[string]int{}
	for _, svcName := range services {
		d, err := protoregistry.GlobalFiles.FindDescriptorByName(protoreflect.FullName(svcName))
		require.NoError(t, err, svcName)
		methods := d.(protoreflect.ServiceDescriptor).Methods()
		for i := 0; i < methods.Len(); i++ {
			m := methods.Get(i)
			if m.IsStreamingClient() || m.IsStreamingServer() {
				continue
			}
			// build fills the request: tenant_id is A's, every other id is
			// pick(field) ; ok=false when the request names nothing but a tenant.
			build := func(pick func(field string) string) (*dynamicpb.Message, bool) {
				msg := dynamicpb.NewMessage(m.Input())
				names := false
				fields := m.Input().Fields()
				for j := 0; j < fields.Len(); j++ {
					f := fields.Get(j)
					name := string(f.Name())
					if f.Kind() != protoreflect.StringKind {
						continue
					}
					isID := strings.HasSuffix(name, "_id") || strings.HasSuffix(name, "_uuid") || strings.HasSuffix(name, "_ids")
					switch {
					case name == "tenant_id":
						msg.Set(f, protoreflect.ValueOfString(p.uuidA))
					case isID && f.IsList():
						list := msg.NewField(f).List()
						list.Append(protoreflect.ValueOfString(pick(name)))
						msg.Set(f, protoreflect.ValueOfList(list))
						names = true
					case isID:
						msg.Set(f, protoreflect.ValueOfString(pick(name)))
						names = true
					case !f.IsList():
						msg.Set(f, protoreflect.ValueOfString("grpc-matrix"))
					}
				}
				return msg, names
			}
			method := "/" + svcName + "/" + string(m.Name())
			invoke := func(req *dynamicpb.Message) (string, error) {
				resp := dynamicpb.NewMessage(m.Output())
				err := conn.Invoke(withBearer(context.Background(), serviceToken), method, req, resp)
				if needsActor(err) {
					resp = dynamicpb.NewMessage(m.Output())
					err = conn.Invoke(withBearer(context.Background(), delegated), method, req, resp)
				}
				out, _ := protojson.Marshal(resp)
				return string(out), err
			}

			var used []string
			bReq, names := build(func(field string) string {
				v := victim(field)
				if v == "" {
					v = uuid.NewString() // B has no row of this kind
				} else {
					used = append(used, v)
				}
				return v
			})
			if !names {
				continue // names only its own tenant: nothing of B to reach
			}
			checked++
			t.Run(string(m.FullName()), func(t *testing.T) {
				gotBody, gotErr := invoke(bReq)
				missReq, _ := build(func(string) string { return uuid.NewString() })
				missBody, missErr := invoke(missReq)
				got, miss := status.Code(gotErr), status.Code(missErr)
				assert.Equal(t, miss, got, "B's ids must answer like missing ones (B: %v / missing: %v)", gotErr, missErr)
				if got == codes.OK {
					// Only a filter (a List naming B's id) may succeed, and then
					// exactly like an unknown id: the same answer, nothing of B.
					require.True(t, strings.HasPrefix(string(m.Name()), "List"), "tenant A reached tenant B's %v: %s", used, gotBody)
					assert.JSONEq(t, missBody, gotBody, "a filter on B's id must list what an unknown id lists")
				}
				for _, v := range used {
					assert.NotContains(t, status.Convert(gotErr).Message()+gotBody, v, "the answer must not echo B's id")
				}
				codesSeen[got.String()]++
				if got == codes.NotFound {
					reachedLookup++
				} else {
					t.Logf("%s: %v", got, gotErr)
				}
			})
		}
	}
	require.Greater(t, checked, 30, "the descriptors should yield a real matrix")
	t.Logf("checked %d RPCs; codes %v; tenant-B ids used: %v", checked, codesSeen, victims)
	assert.Equal(t, before, tenantSnapshot(t, p.idB), "no row of tenant B may change")
}
