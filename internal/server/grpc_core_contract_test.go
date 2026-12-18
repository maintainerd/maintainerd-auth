package server

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"

	authv1 "github.com/maintainerd/maintainerd-auth/api/gen/maintainerd/auth/v1"
	"github.com/maintainerd/maintainerd-auth/internal/setup/seeder"
)

// The core contract (ADR-0006 §2, docs/integration/core.md §3-§8) as data
// (TST-029). The tests below hold the interceptor's maps to it, so a change to
// a method's permission, step-up or actor rule shows up as a contract diff.
// tests/integration/grpc_core_contract_test.go drives the same rows end to end.

// coreCredential is the credential a contract row is called with.
type coreCredential int

const (
	// coreBootstrap is the x-setup-token, SetupService only.
	coreBootstrap coreCredential = iota
	// coreControl is core's control client token: client_credentials, no acr.
	coreControl
	// coreAnyService is any service token; the method has no permission.
	coreAnyService
	// coreDelegated needs a delegated operator (RFC 8693) with step-up.
	coreDelegated
	// coreGap is in the contract but refused to the control token today; the
	// row names the ticket that opens it.
	coreGap
)

type coreUseCase struct {
	name       string
	credential coreCredential
	// methods maps each RPC ("Service/Method") to the action it needs ("" for none).
	methods map[string]string
}

// coreContractGrant is the minimum control-policy grant for every coreControl
// row: the allow actions of IAM-028's default control policy (core.md §5),
// which RegisterControlService writes when core asks for nothing narrower.
var coreContractGrant = append(append([]string(nil), seeder.DefaultControlTenantActions...), seeder.DefaultControlAppActions...)

// coreContract is the use-case table of ADR-0006 §2, in core's call order.
var coreContract = []coreUseCase{
	{"bootstrap the system IAM (core.md §3)", coreBootstrap, map[string]string{
		"SetupService/GetSetupStatus": "", "SetupService/CreateTenant": "", "SetupService/RegisterControlService": "",
		"SetupService/EnsureResourceAPI": "", "SetupService/EnsureControlClient": "", "SetupService/EnsureRole": "",
		"SetupService/EnsureConsoleClient": "", "SetupService/CreateAdmin": "", "SetupService/CompleteSetup": "",
	}},
	{"create a customer tenant", coreControl, map[string]string{"TenantService/CreateTenant": "tenant:create"}},
	{"read tenants", coreControl, map[string]string{"TenantService/GetTenant": "tenant:read", "TenantService/ListTenants": "tenant:read"}},
	{"hand a tenant to its owner (ECO-038)", coreControl, map[string]string{"TenantService/InviteTenantOwner": "tenant:owner:invite"}},
	{"tenant operational settings", coreControl, map[string]string{
		"TenantSettingService/GetRateLimitConfig": "tenant-setting:read", "TenantSettingService/UpdateRateLimitConfig": "tenant-setting:update",
		"TenantSettingService/GetMaintenanceConfig": "tenant-setting:read", "TenantSettingService/UpdateMaintenanceConfig": "tenant-setting:update",
	}},
	{"register a first-party app", coreControl, map[string]string{
		"ServiceService/CreateService": "service:create", "APIService/CreateAPI": "api:create", "PermissionService/CreatePermission": "permission:create",
	}},
	{"the app backend's machine policy", coreControl, map[string]string{
		"PolicyService/CreatePolicy": "policy:create", "ServiceService/AssignServicePolicy": "service:policy:assign",
	}},
	{"provision a service client", coreControl, map[string]string{
		"ClientService/CreateClient": "client:create", "ClientService/AddClientAPIs": "client:api:create",
		"ClientService/AddClientAPIPermissions": "client:api:permission:create",
	}},
	{"keyless workload identity", coreControl, map[string]string{
		"WorkloadIdentityFederationService/CreateWorkloadIdentityFederation": "workload-identity-federation:create",
	}},
	{"wire an app's roles", coreControl, map[string]string{
		"RoleService/CreateRole": "role:create", "RoleService/UpdateRole": "role:update", "RoleService/AddRolePermissions": "role:permission:create",
	}},
	{"read back what core provisioned (core.md §8)", coreControl, map[string]string{
		"ServiceService/ListServices": "service:read", "ServiceService/GetService": "service:read",
		"APIService/ListAPIs": "api:read", "APIService/GetAPI": "api:read",
		"PermissionService/ListPermissions": "permission:read", "PermissionService/GetPermission": "permission:read",
		"PolicyService/ListPolicies": "policy:read", "PolicyService/GetPolicy": "policy:read", "PolicyService/ListPolicyServices": "policy:read",
		"RoleService/ListRoles": "role:read", "RoleService/GetRole": "role:read", "RoleService/ListRolePermissions": "role:read",
		"ClientService/ListClients": "client:read", "ClientService/GetClient": "client:read",
		"ClientService/ListClientAPIs": "client:api:read", "ClientService/ListClientAPIPermissions": "client:api:permission:read",
		"WorkloadIdentityFederationService/ListWorkloadIdentityFederations": "workload-identity-federation:read",
		"WorkloadIdentityFederationService/GetWorkloadIdentityFederation":   "workload-identity-federation:read",
	}},
	{"check a permission, fetch the bundle, introspect", coreAnyService, map[string]string{
		"AuthorizationService/Authorize": "", "AuthorizationService/GetMyPolicyBundle": "", "OAuthIntrospectionService/Introspect": "",
		// Deprecated twin, served only with the control plane, kept one release (IAM-031).
		"ServiceService/GetMyPolicyBundle": "",
		"TenantService/GetDefaultTenant":   "",
	}},
	{"suspend or reactivate a tenant for billing (IAM-033)", coreControl, map[string]string{
		"TenantService/SetTenantBillingStatus": "tenant:status:billing",
	}},
	{"any other tenant status, delete a tenant; members; the audit config", coreDelegated, map[string]string{
		"TenantService/SetTenantStatus": "tenant:update", "TenantService/DeleteTenant": "tenant:delete",
		"TenantService/AddTenantMember": "tenant:update", "TenantService/UpdateTenantMemberRole": "tenant:update",
		"TenantService/RemoveTenantMember": "tenant:update", "TenantSettingService/UpdateAuditConfig": "tenant-setting:update",
	}},
	{"change or disable what core provisioned (ECO-036)", coreControl, map[string]string{
		"APIService/UpdateAPI": "api:update", "APIService/SetAPIStatus": "api:update",
		"PolicyService/UpdatePolicy": "policy:update", "PolicyService/SetPolicyStatus": "policy:update",
		"PermissionService/UpdatePermission": "permission:update", "PermissionService/SetPermissionStatus": "permission:update",
		"ServiceService/UpdateService": "service:update", "ServiceService/SetServiceStatus": "service:update",
		"ClientService/UpdateClient": "client:update", "ClientService/SetClientStatus": "client:update",
		"WorkloadIdentityFederationService/UpdateWorkloadIdentityFederation": "workload-identity-federation:update",
	}},
	// Destruction stays refused to the control token: the default policy's
	// no-destruction statement denies *:delete, and service:policy:remove is
	// never granted (ECO-036 keeps both).
	{"delete what core provisioned, detach a service policy", coreGap, map[string]string{
		"APIService/DeleteAPI": "api:delete", "PolicyService/DeletePolicy": "policy:delete",
		"PermissionService/DeletePermission": "permission:delete", "ServiceService/DeleteService": "service:delete",
		"ServiceService/RemoveServicePolicy": "service:policy:remove",
	}},
}

// coreReachableBeyondContract are methods the minimum grant reaches that no
// ADR-0006 row names. It may only shrink: an entry that stops being reachable
// fails the test, and so does a new reachable method that is not listed.
var coreReachableBeyondContract = map[string]string{
	// tenant:read also lists members (user ids and roles). IAM-028 owns
	// whether core's tenant:read should reach them.
	"TenantService/ListTenantMembers": "tenant:read",
	// tenant-setting:read also reads the audit config; changing it needs a
	// delegated operator (coreDelegated above).
	"TenantSettingService/GetAuditConfig": "tenant-setting:read",
}

func coreFullMethod(short string) string { return "/" + authProtoPackage + "." + short }

// reachableWithControlToken reports whether a bare control token holding only
// grant passes the interceptor's gates for method: the same maps
// authenticateAndAuthorizeGRPC reads, on the system instance.
func reachableWithControlToken(method string, grant map[string]struct{}) bool {
	if _, bootstrap := grpcBootstrapMethods[method]; bootstrap {
		return false // needs x-setup-token, not a bearer token
	}
	permission, mapped := grpcServicePermissions[method]
	if !mapped || grpcRequiresStepUp(method, false) {
		return false
	}
	if _, actor := grpcActorRequiredMethods[method]; actor {
		return false
	}
	if permission == "" {
		return true
	}
	_, granted := grant[permission]
	return granted
}

func coreServedMethods(t *testing.T) []string {
	t.Helper()
	var methods []string
	protoregistry.GlobalFiles.RangeFilesByPackage(authProtoPackage, func(fd protoreflect.FileDescriptor) bool {
		for i := 0; i < fd.Services().Len(); i++ {
			svc := fd.Services().Get(i)
			for j := 0; j < svc.Methods().Len(); j++ {
				methods = append(methods, "/"+string(svc.FullName())+"/"+string(svc.Methods().Get(j).Name()))
			}
		}
		return true
	})
	sort.Strings(methods)
	require.NotEmpty(t, methods)
	return methods
}

// Each row's methods need exactly the action the contract names, and the
// credential the row names is the one the interceptor accepts.
func TestCoreContract_EachUseCaseNeedsItsListedGrant(t *testing.T) {
	grant := make(map[string]struct{}, len(coreContractGrant))
	for _, a := range coreContractGrant {
		grant[a] = struct{}{}
	}
	for _, uc := range coreContract {
		for short, action := range uc.methods {
			method := coreFullMethod(short)
			t.Run(uc.name+"/"+short, func(t *testing.T) {
				permission, mapped := grpcServicePermissions[method]
				if uc.credential != coreBootstrap {
					require.True(t, mapped, "a contract method must be served and PDP-classified")
					assert.Equal(t, action, permission, "the action core's policy must grant")
				}
				switch uc.credential {
				case coreBootstrap:
					assert.Contains(t, grpcBootstrapMethods, method)
					assert.False(t, mapped, "a bootstrap method takes the setup token, not a bearer token")
				case coreControl:
					assert.Contains(t, grant, action, "the minimum grant must hold the row's action")
					assert.True(t, reachableWithControlToken(method, grant), "the control token must reach it")
					// Without that one action the call is denied.
					without := make(map[string]struct{}, len(grant))
					for a := range grant {
						if a != action {
							without[a] = struct{}{}
						}
					}
					assert.False(t, reachableWithControlToken(method, without), "a grant without %q must not reach it", action)
				case coreAnyService:
					assert.Empty(t, permission)
					assert.True(t, reachableWithControlToken(method, nil))
				case coreDelegated:
					assert.False(t, reachableWithControlToken(method, grant), "a bare control token must not reach a human-owned action")
					_, actor := grpcActorRequiredMethods[method]
					assert.True(t, grpcRequiresStepUp(method, true) || actor, "a delegated call must need step-up or a named user")
				case coreGap:
					assert.False(t, reachableWithControlToken(method, grant), "opened by its ticket: move the row to coreControl and update core.md")
				}
			})
		}
	}
}

// With the minimum grant, the control token reaches exactly the contract:
// every other served method is refused before its handler runs.
func TestCoreContract_EverythingElseIsDenied(t *testing.T) {
	grant := make(map[string]struct{}, len(coreContractGrant))
	for _, a := range coreContractGrant {
		grant[a] = struct{}{}
	}
	want := map[string]struct{}{}
	for _, uc := range coreContract {
		if uc.credential != coreControl && uc.credential != coreAnyService {
			continue
		}
		for short := range uc.methods {
			want[coreFullMethod(short)] = struct{}{}
		}
	}
	for short, action := range coreReachableBeyondContract {
		assert.Equal(t, action, grpcServicePermissions[coreFullMethod(short)], short)
		want[coreFullMethod(short)] = struct{}{}
	}
	var got []string
	for _, method := range coreServedMethods(t) {
		if reachableWithControlToken(method, grant) {
			got = append(got, method)
		}
	}
	wantList := make([]string, 0, len(want))
	for m := range want {
		wantList = append(wantList, m)
	}
	sort.Strings(wantList)
	assert.Equal(t, wantList, got, "a method left this list (fix the contract row) or joined it (add a contract row, or deny it)")
}

// Every grant action is used by some contract row: the grant is the minimum.
func TestCoreContract_GrantIsTheMinimum(t *testing.T) {
	used := map[string]struct{}{}
	for _, uc := range coreContract {
		if uc.credential != coreControl {
			continue
		}
		for _, action := range uc.methods {
			used[action] = struct{}{}
		}
	}
	for _, action := range coreContractGrant {
		assert.Contains(t, used, action, "%q is granted but no contract row needs it", action)
	}
	assert.Len(t, used, len(coreContractGrant))
}

// docRPCPattern finds "Service/Method" and "Service.Method" references.
var docRPCPattern = regexp.MustCompile(`\b([A-Z][A-Za-z]*Service)[/.]([A-Z][A-Za-z]*)\b`)

// coreContractDocs are the documents a core developer reads (HYG-007).
func coreContractDocs(t *testing.T) []string {
	t.Helper()
	features, err := filepath.Glob("../../docs/features/*.md")
	require.NoError(t, err)
	require.NotEmpty(t, features)
	return append([]string{"../../docs/integration/core.md", "../../docs/adr/0006-standalone-and-ecosystem-modes.md"}, features...)
}

// Every RPC a document names exists in the proto (TST-029, HYG-007).
func TestCoreContract_DocsNameOnlyRealRPCs(t *testing.T) {
	served := map[string]struct{}{}
	services := map[string]struct{}{}
	for _, m := range coreServedMethods(t) {
		short := strings.TrimPrefix(m, "/"+authProtoPackage+".")
		served[short] = struct{}{}
		services[short[:strings.Index(short, "/")]] = struct{}{}
	}
	var unknown []string
	for _, doc := range coreContractDocs(t) {
		raw, err := os.ReadFile(doc)
		require.NoError(t, err)
		text := string(raw)
		for _, m := range docRPCPattern.FindAllStringSubmatchIndex(text, -1) {
			service, method := text[m[2]:m[3]], text[m[4]:m[5]]
			if _, known := services[service]; !known || (m[1] < len(text) && text[m[1]] == '/') {
				continue // a Go type such as SetupService, or shorthand like Get/UpdateX
			}
			if _, ok := served[service+"/"+method]; !ok {
				unknown = append(unknown, filepath.Base(doc)+": "+service+"/"+method)
			}
		}
	}
	assert.Empty(t, unknown, "documents name RPCs the proto does not declare")
}

// core.md §12 lists, per credential, exactly the methods of the contract
// rows, and the exact minimum grant, so the document core codes against
// cannot drift from the code.
func TestCoreContract_CoreDocListsExactlyTheContract(t *testing.T) {
	raw, err := os.ReadFile("../../docs/integration/core.md")
	require.NoError(t, err)
	doc := string(raw)
	start := strings.Index(doc, "## 12. The contract, method by method")
	require.GreaterOrEqual(t, start, 0, "core.md has §12")
	section := doc[start:]
	section = section[:strings.Index(section, "\n## ")+1]
	ticked := regexp.MustCompile("`([A-Za-z]+Service/[A-Za-z]+|[a-z-]+(?::[a-z-]+)+)`")
	rowOf := map[string]coreCredential{
		"| Bootstrap token":                 coreBootstrap,
		"| Control token":                   coreControl,
		"| Any service token":               coreAnyService,
		"| Delegated operator with step-up": coreDelegated,
		"| Refused to the control token":    coreGap,
	}
	documented := map[coreCredential][]string{}
	var beyond, grant []string
	for _, line := range strings.Split(section, "\n") {
		var names []string
		for _, m := range ticked.FindAllStringSubmatch(line, -1) {
			if strings.Contains(m[1], "/") {
				names = append(names, m[1])
			}
		}
		switch {
		case strings.HasPrefix(line, "The minimum grant"):
			for _, m := range ticked.FindAllStringSubmatch(line, -1) {
				grant = append(grant, m[1])
			}
		case strings.HasPrefix(line, "| Reached by the grant"):
			beyond = names
		default:
			for prefix, cred := range rowOf {
				if strings.HasPrefix(line, prefix) {
					documented[cred] = append(documented[cred], names...)
				}
			}
		}
	}
	want := map[coreCredential][]string{}
	for _, uc := range coreContract {
		for short := range uc.methods {
			want[uc.credential] = append(want[uc.credential], short)
		}
	}
	for cred := range rowOf {
		sort.Strings(documented[rowOf[cred]])
		sort.Strings(want[rowOf[cred]])
		assert.Equal(t, want[rowOf[cred]], documented[rowOf[cred]], "core.md §12 row %q", cred)
	}
	var wantBeyond []string
	for short := range coreReachableBeyondContract {
		wantBeyond = append(wantBeyond, short)
	}
	sort.Strings(wantBeyond)
	sort.Strings(beyond)
	assert.Equal(t, wantBeyond, beyond, "core.md §12 beyond-contract row")
	assert.Equal(t, coreContractGrant, grant, "core.md §12 minimum grant")
}

// The bootstrap sequence core.md §3 documents is the whole bootstrap surface,
// ends with CreateAdmin then CompleteSetup (CreateAdmin activates the system
// tenant and locks setup), and is the order the integration contract runs.
func TestCoreContract_BootstrapOrderIsDocumented(t *testing.T) {
	raw, err := os.ReadFile("../../docs/integration/core.md")
	require.NoError(t, err)
	row := regexp.MustCompile("(?m)^\\| (\\d+) \\| `([A-Za-z]+)")
	var documented []string
	for _, m := range row.FindAllStringSubmatch(string(raw), -1) {
		documented = append(documented, m[2])
	}
	require.NotEmpty(t, documented, "core.md §3 has the bootstrap table")
	assert.Equal(t, coreBootstrapOrder, documented)

	var bootstrap []string
	for method := range grpcBootstrapMethods {
		bootstrap = append(bootstrap, method[strings.LastIndex(method, "/")+1:])
	}
	sorted := slices.Clone(coreBootstrapOrder)
	sort.Strings(sorted)
	sort.Strings(bootstrap)
	assert.Equal(t, bootstrap, sorted, "the documented sequence is the whole bootstrap surface")
	assert.Equal(t, authv1.SetupService_ServiceDesc.ServiceName, authProtoPackage+".SetupService")
}

// coreBootstrapOrder is core.md §3's sequence; CreateAdmin locks setup, so it
// comes after every Ensure* call.
var coreBootstrapOrder = []string{
	"GetSetupStatus", "CreateTenant", "RegisterControlService", "EnsureResourceAPI",
	"EnsureControlClient", "EnsureRole", "EnsureConsoleClient", "CreateAdmin", "CompleteSetup",
}
