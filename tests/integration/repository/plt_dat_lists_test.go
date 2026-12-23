//go:build integration

package repository_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/pagination"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
)

// TestManagementAuditLogList_TotalIsExactWhenSmallAndCappedWhenLarge (DAT-027):
// the management audit log counts at most database.CountCap rows.
func TestManagementAuditLogList_TotalIsExactWhenSmallAndCappedWhenLarge(t *testing.T) {
	repo := auditlog.NewManagementAuditLogRepository(env.DB)
	ctx := context.Background()
	seed := func(tenant int64, n int) {
		require.NoError(t, env.DB.Exec(`INSERT INTO management_audit_log (tenant_id, action, resource_type, resource_id)
			SELECT ?, 'role.update', 'role', 'r' || g FROM generate_series(1, ?) g`, tenant, n).Error)
	}

	small := seedTenant(t).tenant
	seed(small, 25)
	logs, total, estimate, err := repo.FindPaginated(ctx, small, auditlog.ManagementAuditLogFilter{Page: 1, Limit: 10})
	require.NoError(t, err)
	assert.EqualValues(t, 25, total)
	assert.False(t, estimate)
	assert.Len(t, logs, 10)

	large := seedTenant(t).tenant
	seed(large, database.CountCap+500)
	logs, total, estimate, err = repo.FindPaginated(ctx, large, auditlog.ManagementAuditLogFilter{Page: 1, Limit: 10})
	require.NoError(t, err)
	assert.EqualValues(t, database.CountCap, total)
	assert.True(t, estimate)
	assert.Len(t, logs, 10)

	_, total, estimate, err = repo.FindPaginated(pagination.WithoutTotal(ctx), large, auditlog.ManagementAuditLogFilter{Page: 1, Limit: 10})
	require.NoError(t, err)
	assert.EqualValues(t, pagination.TotalOmitted, total)
	assert.False(t, estimate)
}

// TestIPRestrictionRules_FilterByAddressOnTheINETColumn (PLT-050): ip_address is
// INET, and LOWER() on it is a Postgres error, so the filter answered 500.
func TestIPRestrictionRules_FilterByAddressOnTheINETColumn(t *testing.T) {
	tenant := seedTenant(t).tenant
	for _, r := range []struct{ ip, desc string }{
		{"203.0.113.201", "office"},
		{"203.0.113.77", "vpn"},
		{"10.20.0.0/16", "lab net"},
		{"2001:db8::1", "ipv6 host"},
	} {
		require.NoError(t, env.DB.Exec(`INSERT INTO ip_restriction_rules (ip_restriction_rule_uuid, tenant_id, description, type, ip_address)
			VALUES (gen_random_uuid(), ?, ?, 'deny', ?::inet)`, tenant, r.desc, r.ip).Error)
	}
	repo := secpolicy.NewIPRestrictionRuleRepository(env.DB)
	ctx := context.Background()
	str := func(s string) *string { return &s }
	find := func(ip, desc *string) []string {
		t.Helper()
		res, err := repo.FindPaginated(ctx, secpolicy.IPRestrictionRuleRepositoryGetFilter{TenantID: &tenant, IPAddress: ip, Description: desc, Page: 1, Limit: 50})
		require.NoError(t, err)
		var out []string
		for _, r := range res.Data {
			out = append(out, r.Description)
		}
		return out
	}

	assert.ElementsMatch(t, []string{"office"}, find(str("203.0.113.201"), nil))
	assert.ElementsMatch(t, []string{"office", "vpn"}, find(str("203.0.113."), nil), "a substring of the address matches")
	assert.ElementsMatch(t, []string{"lab net"}, find(str("10.20.0.0/16"), nil), "a CIDR rule is found by its text form")
	assert.ElementsMatch(t, []string{"ipv6 host"}, find(str("2001:DB8"), nil), "the match ignores case")
	// The search box sends one term as both filters: an address or a description.
	assert.ElementsMatch(t, []string{"vpn"}, find(str("vpn"), str("vpn")))
	assert.ElementsMatch(t, []string{"office"}, find(str("203.0.113.201"), str("203.0.113.201")))
	assert.Empty(t, find(str("198.51.100."), nil))
}
