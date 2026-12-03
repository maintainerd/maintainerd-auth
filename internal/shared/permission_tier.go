package shared

import (
	"encoding/json"
	"strings"
)

// Permission namespace prefixes. These mirror the three tiers documented in
// internal/setup/seeder/004_permission.go:
//
//	public:*            auto-assigned to every user (register, login, config…)
//	account:*:self      personal — the holder's own data only
//	everything else     "STRICT PERMISSIONS … elevated access" (tenant:*, user:*,
//	                    role:*, registration-flow:* …)
const (
	PermissionPrefixPublic  = "public:"
	PermissionPrefixAccount = "account:"
	PermissionSuffixSelf    = ":self"
)

// IsElevatedPermission reports whether a permission grants anything beyond
// public and own-account access — i.e. whether it belongs to the management
// plane.
//
// The classification is derived from the permission's namespace rather than a
// hand-maintained list, so newly seeded permissions are treated as elevated by
// default. That is the safe direction: a permission nobody has classified must
// not silently become self-service grantable.
func IsElevatedPermission(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	if n == "" {
		return false
	}
	if strings.HasPrefix(n, PermissionPrefixPublic) {
		return false
	}
	// account:… is personal only when it is explicitly scoped to :self.
	// account:user:read (no :self) reads ANY user and is management-plane.
	if strings.HasPrefix(n, PermissionPrefixAccount) && strings.HasSuffix(n, PermissionSuffixSelf) {
		return false
	}
	return true
}

// FirstElevatedPermission returns the first management-plane permission in the
// list, or "" when every permission is public/own-account. Callers use the
// returned name to tell an operator exactly which permission blocked them.
func FirstElevatedPermission(names []string) string {
	for _, name := range names {
		if IsElevatedPermission(name) {
			return name
		}
	}
	return ""
}

// FirstUnheldElevatedPermission returns the first management-plane permission in
// granting that does not appear in held, or "" when the actor holds all of them.
//
// This is the containment rule behind every "you cannot grant what you do not
// hold" guard in the codebase — role→permission, client→permission and
// user→role each apply it. It lived as three separate copies of the same loop,
// which is a bad shape for a privilege check: three places to keep the
// elevated-only filter, the set construction and the comparison in agreement,
// and a single divergence in any of them is a privilege-escalation hole that
// still passes its own domain's tests.
//
// Only elevated permissions are compared, because public:… and account:…:self
// confer nothing beyond the holder's own account and gating them would block
// ordinary self-service. A super-admin is seeded with every administrative
// permission, so the rule does not restrict them and needs no special case.
//
// The callers keep their own message and their own way of reading held, because
// those legitimately differ; what must not differ is this comparison.
//
// Note the direction of failure: the caller must fail CLOSED when it cannot read
// held. Passing an empty held slice means "the actor holds nothing", which
// refuses every elevated grant — the safe answer — so an error path that
// mistakenly reaches here still denies rather than allows.
func FirstUnheldElevatedPermission(granting []string, held []string) string {
	var elevated []string
	for _, name := range granting {
		if IsElevatedPermission(name) {
			elevated = append(elevated, name)
		}
	}
	if len(elevated) == 0 {
		return ""
	}

	heldSet := make(map[string]struct{}, len(held))
	for _, name := range held {
		heldSet[name] = struct{}{}
	}
	for _, name := range elevated {
		if _, ok := heldSet[name]; !ok {
			return name
		}
	}
	return ""
}

// PermissionRef is one permission row. Names are unique only per API/service
// (IAM-003), so containment between rows compares the row, not the bare name.
type PermissionRef struct {
	ID   int64
	Name string
}

// PermissionNames returns the names of refs, for comparisons against policy
// actions, which are names by nature.
func PermissionNames(refs []PermissionRef) []string {
	names := make([]string, len(refs))
	for i, r := range refs {
		names[i] = r.Name
	}
	return names
}

// FirstUnheldElevatedPermissionRef is FirstUnheldElevatedPermission over rows:
// holding one API's "users:read" does not satisfy granting another API's. It
// returns the name of the first elevated row in granting that held lacks.
func FirstUnheldElevatedPermissionRef(granting, held []PermissionRef) string {
	heldSet := make(map[PermissionRef]struct{}, len(held))
	for _, r := range held {
		heldSet[r] = struct{}{}
	}
	for _, r := range granting {
		if !IsElevatedPermission(r.Name) {
			continue
		}
		if _, ok := heldSet[r]; !ok {
			return r.Name
		}
	}
	return ""
}

// PolicyAllowActions returns every action named by an allow statement in the
// given policy documents.
//
// Attaching a policy to a service, or binding a client to a service, hands the
// principal every one of these actions, so both edges feed the result to
// FirstUnheldElevatedPermission. Because that comparison is literal, a wildcard
// action ("user:*", "*") counts as held only when the actor holds that exact
// pattern: the actor cannot be shown to hold every action it would ever match.
// Deny statements only narrow a grant and are ignored.
func PolicyAllowActions(documents ...[]byte) ([]string, error) {
	var actions []string
	for _, raw := range documents {
		if len(raw) == 0 {
			continue
		}
		var doc struct {
			Statement []struct {
				Effect string   `json:"effect"`
				Action []string `json:"action"`
			} `json:"statement"`
		}
		if err := json.Unmarshal(raw, &doc); err != nil {
			return nil, err
		}
		for _, stmt := range doc.Statement {
			if strings.EqualFold(stmt.Effect, "allow") {
				actions = append(actions, stmt.Action...)
			}
		}
	}
	return actions, nil
}

// StatusGrants reports whether a role or permission in this state still confers
// access. The one rule for both the request auth context and OAuth token
// issuance, so the console guard and a token never disagree about what a user
// holds. An empty status grants: several projections select a subset of
// columns and legitimately leave it blank, and failing closed there would lock
// every user out rather than deny one permission.
func StatusGrants(status string) bool {
	return status == "" || status == StatusActive
}
