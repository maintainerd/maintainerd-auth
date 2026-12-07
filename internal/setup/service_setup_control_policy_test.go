package setup

import (
	"regexp"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/iam"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/setup/seeder"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The policy row is written by setup and edited afterwards through the console,
// so its name has to satisfy the same validator PolicyUpdateRequestDTO applies —
// otherwise setup produces a policy that cannot be saved back.
func TestControlPolicySatisfiesTheValidator(t *testing.T) {
	assert.Regexp(t, regexp.MustCompile(`^[a-z0-9_:/\\-]+$`), DefaultControlPolicyName)
	assert.GreaterOrEqual(t, len(DefaultControlPolicyName), 3)
	assert.LessOrEqual(t, len(DefaultControlPolicyName), 150)
}

// The control policy is the most powerful grant this system issues. These are
// the properties that keep it reviewable.
func TestNormalizeControlActions(t *testing.T) {
	t.Run("empty asks for the default policy", func(t *testing.T) {
		assert.Empty(t, normalizeControlActions(nil))
		assert.Empty(t, normalizeControlActions([]string{"", "  "}))
	})

	// A bare "*" cannot be reviewed and silently absorbs every permission family
	// added later — the exact failure the seeded policy had.
	t.Run("a bare wildcard is refused, not honoured", func(t *testing.T) {
		assert.Empty(t, normalizeControlActions([]string{"*"}))
		assert.Empty(t, normalizeControlActions([]string{"**", "*:**", "**:*"}))
		assert.Equal(t, []string{"tenant:*"}, normalizeControlActions([]string{"tenant:*", "*"}))
	})

	t.Run("caller-supplied actions are honoured and de-duplicated", func(t *testing.T) {
		assert.Equal(t, []string{"tenant:*", "client:*"},
			normalizeControlActions([]string{"tenant:*", " client:* ", "tenant:*"}))
	})
}

func TestDefaultControlPolicyIsScoped(t *testing.T) {
	doc, err := controlPolicyDocument("maintainerd", RegisterControlServiceRequestDTO{})
	require.NoError(t, err)
	require.NoError(t, doc.Validate())
	assert.Equal(t, seeder.DefaultControlPolicy("maintainerd"), doc)

	var allowed []string
	for _, st := range doc.Statement {
		if st.Effect == shared.PolicyEffectDeny {
			assert.Equal(t, []string{"*"}, st.Resource)
			continue
		}
		allowed = append(allowed, st.Action...)
		assert.NotContains(t, st.Resource, "*", "an allow must not be unscoped (IAM-028)")
		assert.Contains(t, st.Resource, seeder.ControlRPCSurface)
	}

	// An orchestrator provisions tenants; holding these would let one compromise
	// read and mutate every end user, lower the defences, erase the trail, or
	// destroy what it holds.
	for _, withheld := range []string{
		"user:read", "account:profile:read:self", "security-setting:update",
		"ip-restriction-rule:create", "audit:read", "auth_event:read",
		"tenant:update", "tenant:delete", "client:delete", "client:secret:read",
	} {
		assert.False(t, iam.Evaluate([]iam.PolicyDocument{doc}, iam.AuthzRequest{Action: withheld, Resource: "/maintainerd.auth.v1.X/Y"}).Allowed, withheld)
	}
	// Every granted action is management-plane; a public: or :self entry would
	// mean the control policy was granting something it has no business in.
	for _, action := range allowed {
		assert.True(t, shared.IsElevatedPermission(action), action)
	}
}

func TestControlPolicyDocument(t *testing.T) {
	allow := func(actions, resources []string) PolicyStatement {
		return PolicyStatement{Effect: "allow", Action: actions, Resource: resources}
	}
	scoped := allow([]string{"tenant:read"}, []string{"mrn:auth:*::tenant/*"})

	t.Run("statements are honoured and each allow names the RPC surface", func(t *testing.T) {
		deny := PolicyStatement{Sid: "no-delete", Effect: "Deny", Action: []string{"*:delete"}, Resource: []string{"*"}}
		doc, err := controlPolicyDocument("maintainerd", RegisterControlServiceRequestDTO{Statements: []PolicyStatement{scoped, deny}})
		require.NoError(t, err)
		require.Len(t, doc.Statement, 2)
		assert.Equal(t, []string{"mrn:auth:*::tenant/*", seeder.ControlRPCSurface}, doc.Statement[0].Resource)
		assert.Equal(t, "deny", doc.Statement[1].Effect)
		assert.Equal(t, []string{"*"}, doc.Statement[1].Resource, "a deny is not widened or narrowed")
		assert.Equal(t, []string{"mrn:auth:*::tenant/*"}, scoped.Resource, "the caller's slice is not mutated")

		docs := []iam.PolicyDocument{doc}
		assert.True(t, iam.Evaluate(docs, iam.AuthzRequest{Action: "tenant:read", Resource: "mrn:auth:acme::tenant/x"}).Allowed)
		assert.True(t, iam.Evaluate(docs, iam.AuthzRequest{Action: "tenant:read", Resource: "/maintainerd.auth.v1.TenantService/GetTenant"}).Allowed)
		assert.False(t, iam.Evaluate(docs, iam.AuthzRequest{Action: "tenant:create", Resource: "mrn:auth:acme::tenant/x"}).Allowed, "a lesser grant")
		assert.False(t, iam.Evaluate(docs, iam.AuthzRequest{Action: "tenant:read", Resource: "mrn:auth:acme::client/x"}).Allowed, "outside the MRN scope")
	})

	t.Run("allowed_actions keeps its compatibility grant on *", func(t *testing.T) {
		doc, err := controlPolicyDocument("maintainerd", RegisterControlServiceRequestDTO{AllowedActions: []string{"tenant:read"}})
		require.NoError(t, err)
		require.Len(t, doc.Statement, 1)
		assert.Equal(t, []string{"tenant:read"}, doc.Statement[0].Action)
		assert.Equal(t, []string{"*"}, doc.Statement[0].Resource)
	})

	t.Run("a wildcard-only action list falls back to the default", func(t *testing.T) {
		doc, err := controlPolicyDocument("maintainerd", RegisterControlServiceRequestDTO{AllowedActions: []string{"*"}})
		require.NoError(t, err)
		assert.Equal(t, seeder.DefaultControlPolicy("maintainerd"), doc)
	})

	t.Run("a root name that is not an MRN segment fails closed", func(t *testing.T) {
		_, err := controlPolicyDocument("Not_A_Slug", RegisterControlServiceRequestDTO{})
		require.Error(t, err)
		var internal *apperror.InternalError
		assert.ErrorAs(t, err, &internal)
	})

	for name, req := range map[string]RegisterControlServiceRequestDTO{
		"statements with allowed_actions":   {Statements: []PolicyStatement{scoped}, AllowedActions: []string{"tenant:read"}},
		"an allow on *":                     {Statements: []PolicyStatement{allow([]string{"tenant:read"}, []string{"*"})}},
		"an allow on a flat resource":       {Statements: []PolicyStatement{allow([]string{"tenant:read"}, []string{"/maintainerd.auth.v1.*"})}},
		"an allow on another service":       {Statements: []PolicyStatement{allow([]string{"tenant:read"}, []string{"mrn:storage:*::bucket/*"})}},
		"an allow on a malformed MRN":       {Statements: []PolicyStatement{allow([]string{"tenant:read"}, []string{"mrn:auth:acme"})}},
		"an allow of every action":          {Statements: []PolicyStatement{allow([]string{"*:*"}, []string{"mrn:auth:*::tenant/*"})}},
		"only denies":                       {Statements: []PolicyStatement{{Effect: "deny", Action: []string{"*:delete"}, Resource: []string{"*"}}}},
		"an unknown effect":                 {Statements: []PolicyStatement{{Effect: "audit", Action: []string{"tenant:read"}, Resource: []string{"mrn:auth:*::tenant/*"}}}},
		"a statement without actions":       {Statements: []PolicyStatement{allow(nil, []string{"mrn:auth:*::tenant/*"})}},
		"more statements than a policy may": {Statements: manyStatements(scoped, 101)},
	} {
		t.Run("refuses "+name, func(t *testing.T) {
			_, err := controlPolicyDocument("maintainerd", req)
			require.Error(t, err)
			var validation *apperror.ValidationError
			assert.ErrorAs(t, err, &validation)
		})
	}
}

func manyStatements(st PolicyStatement, n int) []PolicyStatement {
	out := make([]PolicyStatement, n)
	for i := range out {
		out[i] = st
	}
	return out
}
