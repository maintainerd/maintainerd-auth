package secpolicy

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
)

// ipRuleAuditLog keeps the audit rows the rule service writes.
type ipRuleAuditLog struct{ entries []auditlog.LogEntry }

func (l *ipRuleAuditLog) Log(_ context.Context, e auditlog.LogEntry) error {
	l.entries = append(l.entries, e)
	return nil
}

func newAuditedIPRuleSvc(repo *mockIPRestrictionRuleRepo) (IPRestrictionRuleService, *ipRuleAuditLog) {
	log := &ipRuleAuditLog{}
	rec, err := auditlog.NewRecorder(log, nil)
	if err != nil {
		panic(err)
	}
	svc, err := NewIPRestrictionRuleService(repo, rec)
	if err != nil {
		panic(err)
	}
	return svc, log
}

func newIPRuleSvc(repo *mockIPRestrictionRuleRepo) IPRestrictionRuleService {
	svc, _ := newAuditedIPRuleSvc(repo)
	return svc
}

func TestNewIPRestrictionRuleService_RequiresAnAuditRecorder(t *testing.T) {
	_, err := NewIPRestrictionRuleService(&mockIPRestrictionRuleRepo{}, nil)
	require.Error(t, err)
}

// Each rule change records the rule before and after it.
func TestIPRestrictionRuleService_RecordsAudit(t *testing.T) {
	id := uuid.New()
	stored := func() *IPRestrictionRule {
		return &IPRestrictionRule{IPRestrictionRuleUUID: id, TenantID: 7, Type: "deny", IPAddress: "203.0.113.9", Status: "active", Description: "old"}
	}
	svc, log := newAuditedIPRuleSvc(&mockIPRestrictionRuleRepo{
		createFn:       func(r *IPRestrictionRule) (*IPRestrictionRule, error) { r.IPRestrictionRuleUUID = id; return r, nil },
		findByUUIDFn:   func(any, ...string) (*IPRestrictionRule, error) { return stored(), nil },
		updateByUUIDFn: func(_ any, data any) (*IPRestrictionRule, error) { return data.(*IPRestrictionRule), nil },
		deleteByUUIDFn: func(any) error { return nil },
	})
	ctx := context.Background()
	_, err := svc.Create(ctx, 7, "new", "allow", "198.51.100.1", "active", 1)
	require.NoError(t, err)
	_, err = svc.Update(ctx, 7, id, "new", "allow", "198.51.100.1", "active", 1)
	require.NoError(t, err)
	_, err = svc.UpdateStatus(ctx, 7, id, "inactive", 1)
	require.NoError(t, err)
	_, err = svc.Delete(ctx, 7, id)
	require.NoError(t, err)

	const oldRule = `{"type":"deny","ip_address":"203.0.113.9","status":"active","description":"old"}`
	const newRule = `{"type":"allow","ip_address":"198.51.100.1","status":"active","description":"new"}`
	want := []struct{ action, changes string }{
		{"create", `{"after":` + newRule + `}`},
		{"update", `{"before":` + oldRule + `,"after":` + newRule + `}`},
		{"set_status", `{"before":` + oldRule + `,"after":{"type":"deny","ip_address":"203.0.113.9","status":"inactive","description":"old"}}`},
		{"delete", `{"before":` + oldRule + `}`},
	}
	require.Len(t, log.entries, len(want))
	for i, w := range want {
		e := log.entries[i]
		assert.Equal(t, "ip_restriction_rule."+w.action, e.Action)
		assert.Equal(t, int64(7), e.TenantID)
		assert.Equal(t, id.String(), e.ResourceID)
		assert.JSONEq(t, w.changes, e.Changes)
	}
}

func TestIPRestrictionRuleService_GetAll(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		svc := newIPRuleSvc(&mockIPRestrictionRuleRepo{
			findPaginatedFn: func(_ IPRestrictionRuleRepositoryGetFilter) (*PaginationResult[IPRestrictionRule], error) {
				return &PaginationResult[IPRestrictionRule]{
					Data:  []IPRestrictionRule{{IPAddress: "192.168.1.1", TenantID: 1}},
					Total: 1, Page: 1, Limit: 10, TotalPages: 1,
				}, nil
			},
		})
		res, err := svc.GetAll(context.Background(), 1, nil, nil, nil, nil, 1, 10, "created_at", "asc")
		require.NoError(t, err)
		assert.Equal(t, int64(1), res.Total)
		assert.Len(t, res.Data, 1)
	})

	t.Run("repo error", func(t *testing.T) {
		svc := newIPRuleSvc(&mockIPRestrictionRuleRepo{
			findPaginatedFn: func(_ IPRestrictionRuleRepositoryGetFilter) (*PaginationResult[IPRestrictionRule], error) {
				return nil, errors.New("db err")
			},
		})
		_, err := svc.GetAll(context.Background(), 1, nil, nil, nil, nil, 1, 10, "created_at", "asc")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "db err")
	})
}

func TestIPRestrictionRuleService_GetByUUID(t *testing.T) {
	id := uuid.New()
	tid := int64(1)

	cases := []struct {
		name    string
		repoFn  func(any, ...string) (*IPRestrictionRule, error)
		wantErr string
	}{
		{
			name:    "not found",
			repoFn:  func(_ any, _ ...string) (*IPRestrictionRule, error) { return nil, nil },
			wantErr: "not found",
		},
		{
			name: "wrong tenant",
			repoFn: func(_ any, _ ...string) (*IPRestrictionRule, error) {
				return &IPRestrictionRule{TenantID: 999, IPAddress: "1.1.1.1"}, nil
			},
			wantErr: "not found",
		},
		{
			name:    "repo error",
			repoFn:  func(_ any, _ ...string) (*IPRestrictionRule, error) { return nil, errors.New("db") },
			wantErr: "db",
		},
		{
			name: "success",
			repoFn: func(_ any, _ ...string) (*IPRestrictionRule, error) {
				return &IPRestrictionRule{
					IPRestrictionRuleUUID: id, TenantID: tid, IPAddress: "192.168.1.1",
				}, nil
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := newIPRuleSvc(&mockIPRestrictionRuleRepo{findByUUIDFn: tc.repoFn})
			res, err := svc.GetByUUID(context.Background(), tid, id)
			if tc.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErr)
			} else {
				require.NoError(t, err)
				assert.Equal(t, id, res.IPRestrictionRuleUUID)
			}
		})
	}
}

func TestIPRestrictionRuleService_Create(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		svc := newIPRuleSvc(&mockIPRestrictionRuleRepo{
			createFn: func(e *IPRestrictionRule) (*IPRestrictionRule, error) { return e, nil },
		})
		res, err := svc.Create(context.Background(), 1, "block malicious", "blacklist", "10.0.0.1", "active", 42)
		require.NoError(t, err)
		assert.Equal(t, "10.0.0.1", res.IPAddress)
	})

	t.Run("repo error", func(t *testing.T) {
		svc := newIPRuleSvc(&mockIPRestrictionRuleRepo{
			createFn: func(_ *IPRestrictionRule) (*IPRestrictionRule, error) { return nil, errors.New("fail") },
		})
		_, err := svc.Create(context.Background(), 1, "d", "blacklist", "10.0.0.1", "active", 42)
		require.Error(t, err)
	})
}

func TestIPRestrictionRuleService_Update(t *testing.T) {
	id := uuid.New()
	tid := int64(1)

	t.Run("not found", func(t *testing.T) {
		svc := newIPRuleSvc(&mockIPRestrictionRuleRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IPRestrictionRule, error) { return nil, nil },
		})
		_, err := svc.Update(context.Background(), tid, id, "d", "blacklist", "10.0.0.1", "active", 1)
		require.Error(t, err)
	})

	t.Run("repo error", func(t *testing.T) {
		svc := newIPRuleSvc(&mockIPRestrictionRuleRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IPRestrictionRule, error) {
				return nil, errors.New("db err")
			},
		})
		_, err := svc.Update(context.Background(), tid, id, "d", "blacklist", "10.0.0.1", "active", 1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "db err")
	})

	t.Run("wrong tenant", func(t *testing.T) {
		svc := newIPRuleSvc(&mockIPRestrictionRuleRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IPRestrictionRule, error) {
				return &IPRestrictionRule{TenantID: 999}, nil
			},
		})
		_, err := svc.Update(context.Background(), tid, id, "d", "blacklist", "10.0.0.1", "active", 1)
		require.Error(t, err)
	})

	t.Run("update error", func(t *testing.T) {
		svc := newIPRuleSvc(&mockIPRestrictionRuleRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IPRestrictionRule, error) {
				return &IPRestrictionRule{IPRestrictionRuleUUID: id, TenantID: tid}, nil
			},
			updateByUUIDFn: func(_, _ any) (*IPRestrictionRule, error) {
				return nil, errors.New("update err")
			},
		})
		_, err := svc.Update(context.Background(), tid, id, "d", "blacklist", "10.0.0.1", "active", 1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "update err")
	})

	t.Run("success", func(t *testing.T) {
		svc := newIPRuleSvc(&mockIPRestrictionRuleRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IPRestrictionRule, error) {
				return &IPRestrictionRule{IPRestrictionRuleUUID: id, TenantID: tid}, nil
			},
			updateByUUIDFn: func(_, _ any) (*IPRestrictionRule, error) {
				return &IPRestrictionRule{IPAddress: "10.0.0.1", TenantID: tid}, nil
			},
		})
		res, err := svc.Update(context.Background(), tid, id, "d", "blacklist", "10.0.0.1", "active", 1)
		require.NoError(t, err)
		assert.Equal(t, "10.0.0.1", res.IPAddress)
	})
}

func TestIPRestrictionRuleService_UpdateStatus(t *testing.T) {
	id := uuid.New()
	tid := int64(1)

	t.Run("repo error", func(t *testing.T) {
		svc := newIPRuleSvc(&mockIPRestrictionRuleRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IPRestrictionRule, error) {
				return nil, errors.New("db err")
			},
		})
		_, err := svc.UpdateStatus(context.Background(), tid, id, "inactive", 1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "db err")
	})

	t.Run("not found", func(t *testing.T) {
		svc := newIPRuleSvc(&mockIPRestrictionRuleRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IPRestrictionRule, error) { return nil, nil },
		})
		_, err := svc.UpdateStatus(context.Background(), tid, id, "inactive", 1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("wrong tenant", func(t *testing.T) {
		svc := newIPRuleSvc(&mockIPRestrictionRuleRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IPRestrictionRule, error) {
				return &IPRestrictionRule{TenantID: 999}, nil
			},
		})
		_, err := svc.UpdateStatus(context.Background(), tid, id, "inactive", 1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("update error", func(t *testing.T) {
		svc := newIPRuleSvc(&mockIPRestrictionRuleRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IPRestrictionRule, error) {
				return &IPRestrictionRule{IPRestrictionRuleUUID: id, TenantID: tid}, nil
			},
			updateByUUIDFn: func(_, _ any) (*IPRestrictionRule, error) {
				return nil, errors.New("update err")
			},
		})
		_, err := svc.UpdateStatus(context.Background(), tid, id, "inactive", 1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "update err")
	})

	t.Run("success", func(t *testing.T) {
		svc := newIPRuleSvc(&mockIPRestrictionRuleRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IPRestrictionRule, error) {
				return &IPRestrictionRule{IPRestrictionRuleUUID: id, TenantID: tid}, nil
			},
			updateByUUIDFn: func(_, _ any) (*IPRestrictionRule, error) {
				return &IPRestrictionRule{IPRestrictionRuleUUID: id, TenantID: tid, Status: "inactive"}, nil
			},
		})
		res, err := svc.UpdateStatus(context.Background(), tid, id, "inactive", 1)
		require.NoError(t, err)
		assert.Equal(t, "inactive", res.Status)
	})
}

func TestIPRestrictionRuleService_Delete(t *testing.T) {
	id := uuid.New()
	tid := int64(1)

	t.Run("repo error", func(t *testing.T) {
		svc := newIPRuleSvc(&mockIPRestrictionRuleRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IPRestrictionRule, error) {
				return nil, errors.New("db err")
			},
		})
		_, err := svc.Delete(context.Background(), tid, id)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "db err")
	})

	t.Run("not found", func(t *testing.T) {
		svc := newIPRuleSvc(&mockIPRestrictionRuleRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IPRestrictionRule, error) { return nil, nil },
		})
		_, err := svc.Delete(context.Background(), tid, id)
		require.Error(t, err)
	})

	t.Run("wrong tenant", func(t *testing.T) {
		svc := newIPRuleSvc(&mockIPRestrictionRuleRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IPRestrictionRule, error) {
				return &IPRestrictionRule{TenantID: 999}, nil
			},
		})
		_, err := svc.Delete(context.Background(), tid, id)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("delete error", func(t *testing.T) {
		svc := newIPRuleSvc(&mockIPRestrictionRuleRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IPRestrictionRule, error) {
				return &IPRestrictionRule{IPRestrictionRuleUUID: id, TenantID: tid, IPAddress: "1.2.3.4"}, nil
			},
			deleteByUUIDFn: func(_ any) error { return errors.New("delete err") },
		})
		_, err := svc.Delete(context.Background(), tid, id)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "delete err")
	})

	t.Run("success", func(t *testing.T) {
		svc := newIPRuleSvc(&mockIPRestrictionRuleRepo{
			findByUUIDFn: func(_ any, _ ...string) (*IPRestrictionRule, error) {
				return &IPRestrictionRule{IPRestrictionRuleUUID: id, TenantID: tid, IPAddress: "1.2.3.4"}, nil
			},
			deleteByUUIDFn: func(_ any) error { return nil },
		})
		res, err := svc.Delete(context.Background(), tid, id)
		require.NoError(t, err)
		assert.Equal(t, "1.2.3.4", res.IPAddress)
	})
}

// ipRuleTable is a repository over a slice, so that the rules read back are the
// rules written.
func ipRuleTable(rules *[]IPRestrictionRule) *mockIPRestrictionRuleRepo {
	find := func(id any) int {
		return slices.IndexFunc(*rules, func(r IPRestrictionRule) bool { return r.IPRestrictionRuleUUID == id })
	}
	return &mockIPRestrictionRuleRepo{
		findByUUIDFn: func(id any, _ ...string) (*IPRestrictionRule, error) { r := (*rules)[find(id)]; return &r, nil },
		findByTenantIDAndStatusFn: func(_ int64, status string) ([]IPRestrictionRule, error) {
			var out []IPRestrictionRule
			for _, r := range *rules {
				if r.Status == status {
					out = append(out, r)
				}
			}
			return out, nil
		},
		createFn: func(r *IPRestrictionRule) (*IPRestrictionRule, error) {
			r.IPRestrictionRuleUUID = uuid.New()
			*rules = append(*rules, *r)
			return r, nil
		},
		updateByUUIDFn: func(id, data any) (*IPRestrictionRule, error) {
			r := data.(*IPRestrictionRule)
			(*rules)[find(id)] = *r
			return r, nil
		},
		deleteByUUIDFn: func(id any) error { i := find(id); *rules = slices.Delete(*rules, i, i+1); return nil },
	}
}

// IDP-052: no rule change may shut out the address it is made from.
func TestIPRestrictionRuleService_RefusesToBlockYourself(t *testing.T) {
	const mine, other = "192.0.2.10", "203.0.113.7"
	me := context.WithValue(context.Background(), middleware.ClientIPKey, mine)
	rule := func(kind, ip, status string) IPRestrictionRule {
		return IPRestrictionRule{IPRestrictionRuleUUID: uuid.New(), TenantID: 7, Type: kind, IPAddress: ip, Status: status}
	}
	create := func(kind, ip, status string) func(IPRestrictionRuleService, context.Context, []IPRestrictionRule) error {
		return func(s IPRestrictionRuleService, ctx context.Context, _ []IPRestrictionRule) error {
			_, err := s.Create(ctx, 7, "", kind, ip, status, 1)
			return err
		}
	}
	for name, c := range map[string]struct {
		rules   []IPRestrictionRule
		ctx     context.Context
		do      func(IPRestrictionRuleService, context.Context, []IPRestrictionRule) error
		refused bool
	}{
		"deny my address":              {do: create("deny", mine, "active"), refused: true},
		"deny my network":              {do: create("deny", "192.0.2.0/24", "active"), refused: true},
		"allow only somebody else":     {do: create("allow", other, "active"), refused: true},
		"deny somebody else":           {do: create("deny", other, "active")},
		"allow me":                     {do: create("allow", mine, "active")},
		"an inactive rule":             {do: create("deny", mine, "inactive")},
		"allow somebody else after me": {rules: []IPRestrictionRule{rule("allow", mine, "active")}, do: create("allow", other, "active")},
		"switch such a rule on": {rules: []IPRestrictionRule{rule("deny", mine, "inactive")}, refused: true,
			do: func(s IPRestrictionRuleService, ctx context.Context, r []IPRestrictionRule) error {
				_, err := s.UpdateStatus(ctx, 7, r[0].IPRestrictionRuleUUID, "active", 1)
				return err
			}},
		"change a rule to my address": {rules: []IPRestrictionRule{rule("deny", other, "active")}, refused: true,
			do: func(s IPRestrictionRuleService, ctx context.Context, r []IPRestrictionRule) error {
				_, err := s.Update(ctx, 7, r[0].IPRestrictionRuleUUID, "", "deny", mine, "active", 1)
				return err
			}},
		"delete the rule that lets me in": {rules: []IPRestrictionRule{rule("allow", mine, "active"), rule("allow", other, "active")}, refused: true,
			do: func(s IPRestrictionRuleService, ctx context.Context, r []IPRestrictionRule) error {
				_, err := s.Delete(ctx, 7, r[0].IPRestrictionRuleUUID)
				return err
			}},
		"repair while shut out":       {rules: []IPRestrictionRule{rule("deny", mine, "active")}, do: create("deny", other, "active")},
		"a caller without an address": {ctx: context.Background(), do: create("deny", mine, "active")},
		"root IT in another tenant":   {ctx: tenancy.With(me, &tenancy.Scope{TenantID: 7, ActorTenant: 1, CrossTenant: true}), do: create("deny", mine, "active")},
	} {
		t.Run(name, func(t *testing.T) {
			rules, ctx := c.rules, c.ctx
			if ctx == nil {
				ctx = me
			}
			err := c.do(newIPRuleSvc(ipRuleTable(&rules)), ctx, rules)
			if !c.refused {
				require.NoError(t, err)
				return
			}
			var invalid *apperror.ValidationError
			require.ErrorAs(t, err, &invalid)
			assert.Contains(t, err.Error(), mine)
		})
	}

	t.Run("rules that cannot be read refuse the change", func(t *testing.T) {
		svc := newIPRuleSvc(&mockIPRestrictionRuleRepo{findByTenantIDAndStatusFn: func(int64, string) ([]IPRestrictionRule, error) { return nil, errors.New("db down") }})
		_, err := svc.Create(me, 7, "", "allow", mine, "active", 1)
		require.Error(t, err)
	})
}
