package iam

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"

	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/event"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
)

// rolePolicyStub holds one role-policy attachment.
type rolePolicyStub struct {
	RolePolicyRepository
	attached bool
}

func (r *rolePolicyStub) FindByRoleAndPolicy(context.Context, int64, int64) (*RolePolicy, error) {
	if !r.attached {
		return nil, nil
	}
	return &RolePolicy{}, nil
}
func (r *rolePolicyStub) DeleteByRoleAndPolicy(context.Context, int64, int64) error {
	r.attached = false
	return nil
}

// D3: detaching a policy from a role changes the policy set of every holder,
// so the PDP's cached sets are retired.
func TestRoleService_DetachPolicy_InvalidatesPolicySets(t *testing.T) {
	db, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectCommit()
	roleUUID, policyUUID := uuid.New(), uuid.New()
	inv := &recordingAuthzInvalidator{}
	svc := mustNewRoleService(RoleServiceDeps{
		DB: db,
		RoleRepo: &mockRoleRepo{
			findByUUIDFn: func(any, ...string) (*Role, error) {
				return &Role{RoleID: 3, RoleUUID: roleUUID, TenantID: 1, Name: "ops"}, nil
			},
		},
		PermissionRepo:     &mockPermissionRepo{},
		RolePermissionRepo: &mockRolePermissionRepo{},
		Actors:             &mockActorReader{},
		TenantRepo:         &mockTenantRepo{},
		AuthzInvalidator:   inv,
	})
	attachments := &rolePolicyStub{attached: true}
	svc.(*roleService).policyRepo = &mockPolicyRepo{
		findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Policy, error) { return &Policy{PolicyID: 9}, nil },
	}
	svc.(*roleService).rolePolicyRepo = attachments

	require.NoError(t, svc.DetachPolicy(context.Background(), roleUUID, policyUUID, 1, 42))
	assert.False(t, attachments.attached)
	assert.Equal(t, 1, inv.policySets)
}

// mockRolePolicyRepo is a function-field mock of RolePolicyRepository that
// records the calls the role service makes.
type mockRolePolicyRepo struct {
	mockBaseRepo[RolePolicy]
	findFn          func(roleID, policyID int64) (*RolePolicy, error)
	deleteFn        func(roleID, policyID int64) error
	createFn        func(*RolePolicy) (*RolePolicy, error)
	countFn         func(policyID int64) (int64, error)
	policiesByRole  func(roleID, tenantID int64) ([]Policy, error)
	rolesByPolicyFn func(policyID, tenantID int64) ([]Role, error)
	created         []RolePolicy
	deleted         [][2]int64
	counted         []int64
}

func (m *mockRolePolicyRepo) FindByRoleAndPolicy(_ context.Context, roleID, policyID int64) (*RolePolicy, error) {
	if m.findFn != nil {
		return m.findFn(roleID, policyID)
	}
	return nil, nil
}
func (m *mockRolePolicyRepo) DeleteByRoleAndPolicy(_ context.Context, roleID, policyID int64) error {
	m.deleted = append(m.deleted, [2]int64{roleID, policyID})
	if m.deleteFn != nil {
		return m.deleteFn(roleID, policyID)
	}
	return nil
}
func (m *mockRolePolicyRepo) Create(_ context.Context, e *RolePolicy) (*RolePolicy, error) {
	m.created = append(m.created, *e)
	if m.createFn != nil {
		return m.createFn(e)
	}
	return e, nil
}
func (m *mockRolePolicyRepo) CountByPolicyID(_ context.Context, policyID int64) (int64, error) {
	m.counted = append(m.counted, policyID)
	if m.countFn != nil {
		return m.countFn(policyID)
	}
	return 0, nil
}
func (m *mockRolePolicyRepo) FindPoliciesByUserUUID(context.Context, uuid.UUID, int64) ([]Policy, error) {
	return nil, nil
}
func (m *mockRolePolicyRepo) FindRoleGrantsByUserUUID(context.Context, uuid.UUID, int64) ([]RoleGrant, error) {
	return nil, nil
}
func (m *mockRolePolicyRepo) FindPoliciesByRoleID(_ context.Context, roleID, tenantID int64) ([]Policy, error) {
	if m.policiesByRole != nil {
		return m.policiesByRole(roleID, tenantID)
	}
	return nil, nil
}
func (m *mockRolePolicyRepo) FindRolesByPolicyID(_ context.Context, policyID, tenantID int64) ([]Role, error) {
	if m.rolesByPolicyFn != nil {
		return m.rolesByPolicyFn(policyID, tenantID)
	}
	return nil, nil
}

var elevatedPolicyDoc = datatypes.JSON(`{"version":"v1","statement":[{"effect":"allow","action":["tenant:delete"],"resource":["orders"]}]}`)

func TestRoleService_ChangeRolePolicy(t *testing.T) {
	const actorUserID int64 = 42
	roleUUID, policyUUID := uuid.New(), uuid.New()
	opsRole := func() (*Role, error) {
		return &Role{RoleID: 3, RoleUUID: roleUUID, TenantID: tenantID, Name: "ops"}, nil
	}
	billingPolicy := func() (*Policy, error) {
		return &Policy{PolicyID: 9, PolicyUUID: policyUUID, TenantID: tenantID, Document: elevatedPolicyDoc}, nil
	}

	type fixture struct {
		role       func() (*Role, error)
		policy     func() (*Policy, error)
		rp         *mockRolePolicyRepo
		held       []string
		heldErr    error
		commit     bool // false → the transaction rolls back
		noTx       bool // the call short-circuits before the transaction
		unwired    bool
		nilPolicy  bool // only the policy repo is unwired
		roleLookup *[]uuid.UUID
		policyArgs *[][2]any
		emitErr    error
	}
	type result struct {
		err     error
		inv     *recordingAuthzInvalidator
		events  *recordingAuthEventService
		audit   *captureAuditLogger
		emitted []*event.IntegrationEvent
	}
	run := func(t *testing.T, f fixture, attach bool) result {
		t.Helper()
		db, mock := newMockGormDB(t)
		if !f.noTx {
			mock.ExpectBegin()
			if f.commit {
				mock.ExpectCommit()
			} else {
				mock.ExpectRollback()
			}
		}
		inv := &recordingAuthzInvalidator{}
		events := &recordingAuthEventService{}
		outbox := &recordingEventService{err: f.emitErr}
		rec, audit := testAudit(t)
		svc := mustNewRoleService(RoleServiceDeps{
			DB:           db,
			Audit:        rec,
			EventService: outbox,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(id any, _ ...string) (*Role, error) {
					if f.roleLookup != nil {
						*f.roleLookup = append(*f.roleLookup, id.(uuid.UUID))
					}
					if f.role == nil {
						t.Error("role repository must not be called")
						return nil, nil
					}
					return f.role()
				},
			},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				effectivePermissionNamesFn: func(int64, int64) ([]string, error) { return f.held, f.heldErr },
			},
			TenantRepo:       &mockTenantRepo{},
			AuthEvents:       events,
			AuthzInvalidator: inv,
		})
		if !f.unwired {
			var policies PolicyRepository = &mockPolicyRepo{
				findByUUIDAndTenantIDFn: func(id uuid.UUID, tid int64) (*Policy, error) {
					if f.policyArgs != nil {
						*f.policyArgs = append(*f.policyArgs, [2]any{id, tid})
					}
					if f.policy == nil {
						t.Error("policy repository must not be called")
						return nil, nil
					}
					return f.policy()
				},
			}
			if f.nilPolicy {
				policies = nil
			}
			svc.(*roleService).policyRepo = policies
			svc.(*roleService).rolePolicyRepo = f.rp
		}
		var err error
		if attach {
			err = svc.AttachPolicy(context.Background(), roleUUID, policyUUID, tenantID, actorUserID)
		} else {
			err = svc.DetachPolicy(context.Background(), roleUUID, policyUUID, tenantID, actorUserID)
		}
		assert.NoError(t, mock.ExpectationsWereMet())
		return result{err: err, inv: inv, events: events, audit: audit, emitted: outbox.emitted}
	}
	assertNoSideEffects := func(t *testing.T, r result, rp *mockRolePolicyRepo) {
		t.Helper()
		assert.Zero(t, r.inv.policySets, "nothing changed, so no policy set is retired")
		assert.Empty(t, r.events.events, "nothing changed, so nothing is logged")
		assert.Empty(t, r.audit.entries, "a refused change writes no audit row")
		assert.Empty(t, r.emitted, "nothing changed, so no integration event")
		if rp != nil {
			assert.Empty(t, rp.created)
			assert.Empty(t, rp.deleted)
		}
	}

	t.Run("not wired fails closed without touching the role", func(t *testing.T) {
		r := run(t, fixture{unwired: true, noTx: true}, true)
		require.Error(t, r.err)
		assert.Equal(t, apperror.KindInternal, apperror.Classify(r.err).Kind)
		assertNoSideEffects(t, r, nil)

		rp := &mockRolePolicyRepo{}
		r = run(t, fixture{nilPolicy: true, rp: rp, noTx: true}, false)
		require.Error(t, r.err)
		assertNoSideEffects(t, r, rp)
	})

	t.Run("role lookup error rolls back", func(t *testing.T) {
		rp := &mockRolePolicyRepo{}
		r := run(t, fixture{role: func() (*Role, error) { return nil, errors.New("db down") }, rp: rp}, true)
		require.EqualError(t, r.err, "db down")
		assertNoSideEffects(t, r, rp)
	})

	t.Run("missing role is not found", func(t *testing.T) {
		rp := &mockRolePolicyRepo{}
		r := run(t, fixture{role: func() (*Role, error) { return nil, nil }, rp: rp}, true)
		require.Error(t, r.err)
		assert.Equal(t, apperror.KindNotFound, apperror.Classify(r.err).Kind)
		assertNoSideEffects(t, r, rp)
	})

	t.Run("another tenant's role reads as not found", func(t *testing.T) {
		rp := &mockRolePolicyRepo{}
		var looked []uuid.UUID
		r := run(t, fixture{role: func() (*Role, error) {
			return &Role{RoleID: 3, TenantID: tenantID + 1, Name: "theirs"}, nil
		}, rp: rp, roleLookup: &looked}, true)
		require.Error(t, r.err)
		assert.Equal(t, apperror.KindNotFound, apperror.Classify(r.err).Kind)
		assert.Equal(t, []uuid.UUID{roleUUID}, looked)
		assertNoSideEffects(t, r, rp)
	})

	t.Run("system role is never edited", func(t *testing.T) {
		rp := &mockRolePolicyRepo{}
		r := run(t, fixture{role: func() (*Role, error) {
			return &Role{RoleID: 3, TenantID: tenantID, IsSystem: true}, nil
		}, rp: rp}, true)
		require.Error(t, r.err)
		assert.Equal(t, apperror.KindValidation, apperror.Classify(r.err).Kind)
		assertNoSideEffects(t, r, rp)
	})

	t.Run("policy lookup error rolls back", func(t *testing.T) {
		rp := &mockRolePolicyRepo{}
		r := run(t, fixture{role: opsRole, policy: func() (*Policy, error) { return nil, errors.New("policy db") }, rp: rp}, true)
		require.EqualError(t, r.err, "policy db")
		assertNoSideEffects(t, r, rp)
	})

	t.Run("missing policy (or another tenant's) is not found", func(t *testing.T) {
		rp := &mockRolePolicyRepo{}
		var args [][2]any
		r := run(t, fixture{role: opsRole, policy: func() (*Policy, error) { return nil, nil }, rp: rp, policyArgs: &args}, true)
		require.Error(t, r.err)
		assert.Equal(t, apperror.KindNotFound, apperror.Classify(r.err).Kind)
		assert.Equal(t, [][2]any{{policyUUID, tenantID}}, args, "the policy is looked up in the caller's tenant")
		assertNoSideEffects(t, r, rp)
	})

	t.Run("attachment lookup error rolls back", func(t *testing.T) {
		rp := &mockRolePolicyRepo{findFn: func(int64, int64) (*RolePolicy, error) { return nil, errors.New("find failed") }}
		r := run(t, fixture{role: opsRole, policy: billingPolicy, rp: rp}, true)
		require.EqualError(t, r.err, "find failed")
		assertNoSideEffects(t, r, rp)
	})

	t.Run("detach of an unattached policy is an idempotent no-op", func(t *testing.T) {
		rp := &mockRolePolicyRepo{}
		r := run(t, fixture{role: opsRole, policy: billingPolicy, rp: rp, commit: true}, false)
		require.NoError(t, r.err)
		assert.Empty(t, rp.deleted, "nothing to delete")
		assert.Equal(t, 1, r.inv.policySets)
		assert.Empty(t, r.emitted, "no change, no event")
	})

	t.Run("detach delete error rolls back", func(t *testing.T) {
		rp := &mockRolePolicyRepo{
			findFn:   func(int64, int64) (*RolePolicy, error) { return &RolePolicy{}, nil },
			deleteFn: func(int64, int64) error { return errors.New("delete failed") },
		}
		r := run(t, fixture{role: opsRole, policy: billingPolicy, rp: rp}, false)
		require.EqualError(t, r.err, "delete failed")
		assert.Equal(t, [][2]int64{{3, 9}}, rp.deleted)
		assert.Zero(t, r.inv.policySets)
		assert.Empty(t, r.events.events)
	})

	t.Run("detach success deletes, logs and retires policy sets", func(t *testing.T) {
		rp := &mockRolePolicyRepo{findFn: func(roleID, policyID int64) (*RolePolicy, error) {
			assert.Equal(t, int64(3), roleID)
			assert.Equal(t, int64(9), policyID)
			return &RolePolicy{}, nil
		}}
		r := run(t, fixture{role: opsRole, policy: billingPolicy, rp: rp, commit: true}, false)
		require.NoError(t, r.err)
		assert.Equal(t, [][2]int64{{3, 9}}, rp.deleted)
		assert.Empty(t, rp.created)
		require.Len(t, r.events.events, 1)
		ev := r.events.events[0]
		assert.Equal(t, "Policy detached from role: ops", *ev.Description)
		assertRolePolicyEvent(t, r.emitted, event.EventTypeIAMRolePolicyDetached, roleUUID, actorUserID)
		assert.Equal(t, tenantID, ev.TenantID)
		assert.Equal(t, actorUserID, *ev.ActorUserID)
		assert.Equal(t, 1, r.inv.policySets)
		require.Len(t, r.audit.entries, 1)
		e := r.audit.entries[0]
		assert.Equal(t, "role.detach_policy", e.Action)
		assert.Equal(t, tenantID, e.TenantID)
		assert.Equal(t, "role", e.ResourceType)
		assert.Equal(t, roleUUID.String(), e.ResourceID)
		assert.Equal(t, "success", e.Outcome)
		assert.JSONEq(t, `{"after":{"role_id":"`+roleUUID.String()+`","policy_id":"`+policyUUID.String()+`"}}`, e.Changes)
	})

	t.Run("attach of an attached policy is idempotent and skips the authority check", func(t *testing.T) {
		rp := &mockRolePolicyRepo{findFn: func(int64, int64) (*RolePolicy, error) { return &RolePolicy{}, nil }}
		// held is empty: reaching the containment check would refuse.
		r := run(t, fixture{role: opsRole, policy: billingPolicy, rp: rp, commit: true}, true)
		require.NoError(t, r.err)
		assert.Empty(t, rp.created)
		assert.Empty(t, r.emitted, "no change, no event")
	})

	t.Run("attach beyond the actor's authority is forbidden", func(t *testing.T) {
		rp := &mockRolePolicyRepo{}
		r := run(t, fixture{role: opsRole, policy: billingPolicy, rp: rp, held: []string{"role:update"}}, true)
		require.Error(t, r.err)
		assert.Equal(t, apperror.KindForbidden, apperror.Classify(r.err).Kind)
		assert.Contains(t, r.err.Error(), `"tenant:delete"`)
		assertNoSideEffects(t, r, rp)
	})

	t.Run("attach fails closed when the actor's permissions cannot be read", func(t *testing.T) {
		rp := &mockRolePolicyRepo{}
		r := run(t, fixture{role: opsRole, policy: billingPolicy, rp: rp, heldErr: errors.New("perm db")}, true)
		require.Error(t, r.err)
		assert.Equal(t, apperror.KindInternal, apperror.Classify(r.err).Kind)
		assertNoSideEffects(t, r, rp)
	})

	t.Run("attach create error rolls back", func(t *testing.T) {
		rp := &mockRolePolicyRepo{createFn: func(*RolePolicy) (*RolePolicy, error) { return nil, errors.New("insert failed") }}
		r := run(t, fixture{role: opsRole, policy: billingPolicy, rp: rp, held: []string{"tenant:delete"}}, true)
		require.EqualError(t, r.err, "insert failed")
		assert.Zero(t, r.inv.policySets)
		assert.Empty(t, r.events.events)
	})

	for name, attach := range map[string]bool{"attach": true, "detach": false} {
		t.Run(name+" rolls back when the event cannot be written", func(t *testing.T) {
			rp := &mockRolePolicyRepo{}
			if !attach {
				rp.findFn = func(int64, int64) (*RolePolicy, error) { return &RolePolicy{}, nil }
			}
			r := run(t, fixture{role: opsRole, policy: billingPolicy, rp: rp, held: []string{"tenant:delete"}, emitErr: errors.New("outbox down")}, attach)
			require.EqualError(t, r.err, "outbox down")
			assert.Len(t, r.emitted, 1, "the write was attempted in the transaction")
			assert.Zero(t, r.inv.policySets)
			assert.Empty(t, r.events.events)
			assert.Empty(t, r.audit.entries, "the audit row rolls back with the change")
		})
	}

	t.Run("attach success creates the row, logs and retires policy sets", func(t *testing.T) {
		rp := &mockRolePolicyRepo{}
		r := run(t, fixture{role: opsRole, policy: billingPolicy, rp: rp, held: []string{"tenant:delete"}, commit: true}, true)
		require.NoError(t, r.err)
		require.Len(t, rp.created, 1)
		assert.Equal(t, int64(3), rp.created[0].RoleID)
		assert.Equal(t, int64(9), rp.created[0].PolicyID)
		require.Len(t, r.events.events, 1)
		ev := r.events.events[0]
		assert.Equal(t, "Policy attached to role: ops", *ev.Description)
		assertRolePolicyEvent(t, r.emitted, event.EventTypeIAMRolePolicyAttached, roleUUID, actorUserID)
		assert.Equal(t, authevent.AuthEventTypeAuthzChange, ev.EventType)
		assert.Equal(t, authevent.AuthEventResultSuccess, ev.Result)
		assert.Equal(t, 1, r.inv.policySets)
		require.Len(t, r.audit.entries, 1)
		e := r.audit.entries[0]
		assert.Equal(t, "role.attach_policy", e.Action)
		assert.Equal(t, tenantID, e.TenantID)
		assert.Equal(t, "role", e.ResourceType)
		assert.Equal(t, roleUUID.String(), e.ResourceID)
		assert.Equal(t, "success", e.Outcome)
		assert.JSONEq(t, `{"after":{"role_id":"`+roleUUID.String()+`","policy_id":"`+policyUUID.String()+`"}}`, e.Changes)
	})
}

// assertRolePolicyEvent checks the one integration event a role-policy change
// writes (IAM-032): its type, the caller's tenant, the role as subject and the
// actor, and nothing about the policy's content.
func assertRolePolicyEvent(t *testing.T, emitted []*event.IntegrationEvent, eventType string, roleUUID uuid.UUID, actor int64) {
	t.Helper()
	require.Len(t, emitted, 1)
	e := emitted[0]
	assert.Equal(t, eventType, e.EventType)
	assert.Equal(t, 1, e.EventVersion)
	assert.Equal(t, tenantID, e.TenantID)
	require.NotNil(t, e.SubjectUUID)
	assert.Equal(t, roleUUID, *e.SubjectUUID)
	assert.Equal(t, "role", e.SubjectType)
	require.NotNil(t, e.ActorUserID)
	assert.Equal(t, actor, *e.ActorUserID)
	assert.Empty(t, e.ChangedFields)
	assert.Empty(t, e.Payload, "thin event: no policy document")
}

func TestRoleService_ListPolicies(t *testing.T) {
	roleUUID := uuid.New()
	newSvc := func(t *testing.T, role func() (*Role, error), rp RolePolicyRepository) RoleService {
		svc := mustNewRoleService(RoleServiceDeps{
			RoleRepo: &mockRoleRepo{findByUUIDFn: func(id any, _ ...string) (*Role, error) {
				assert.Equal(t, roleUUID, id)
				if role == nil {
					t.Error("role repository must not be called")
					return nil, nil
				}
				return role()
			}},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors:             &mockActorReader{},
			TenantRepo:         &mockTenantRepo{},
		})
		if rp != nil {
			svc.(*roleService).policyRepo = &mockPolicyRepo{}
			svc.(*roleService).rolePolicyRepo = rp
		}
		return svc
	}
	ops := func() (*Role, error) { return &Role{RoleID: 3, TenantID: tenantID}, nil }

	t.Run("not wired fails closed", func(t *testing.T) {
		_, err := newSvc(t, nil, nil).ListPolicies(context.Background(), roleUUID, tenantID)
		require.Error(t, err)
		assert.Equal(t, apperror.KindInternal, apperror.Classify(err).Kind)
	})

	t.Run("role lookup error", func(t *testing.T) {
		_, err := newSvc(t, func() (*Role, error) { return nil, errors.New("db") }, &mockRolePolicyRepo{
			policiesByRole: func(int64, int64) ([]Policy, error) { t.Error("must not list"); return nil, nil },
		}).ListPolicies(context.Background(), roleUUID, tenantID)
		require.EqualError(t, err, "db")
	})

	for name, role := range map[string]func() (*Role, error){
		"missing role is not found":                func() (*Role, error) { return nil, nil },
		"another tenant's role reads as not found": func() (*Role, error) { return &Role{RoleID: 3, TenantID: tenantID + 1}, nil },
	} {
		t.Run(name, func(t *testing.T) {
			_, err := newSvc(t, role, &mockRolePolicyRepo{
				policiesByRole: func(int64, int64) ([]Policy, error) { t.Error("must not list"); return nil, nil },
			}).ListPolicies(context.Background(), roleUUID, tenantID)
			require.Error(t, err)
			assert.Equal(t, apperror.KindNotFound, apperror.Classify(err).Kind)
		})
	}

	t.Run("listing error", func(t *testing.T) {
		_, err := newSvc(t, ops, &mockRolePolicyRepo{
			policiesByRole: func(int64, int64) ([]Policy, error) { return nil, errors.New("list failed") },
		}).ListPolicies(context.Background(), roleUUID, tenantID)
		require.EqualError(t, err, "list failed")
	})

	t.Run("success maps every field, scoped to the role and tenant", func(t *testing.T) {
		now := time.Now()
		pUUID := uuid.New()
		desc := "read billing"
		got, err := newSvc(t, ops, &mockRolePolicyRepo{
			policiesByRole: func(roleID, tid int64) ([]Policy, error) {
				assert.Equal(t, int64(3), roleID)
				assert.Equal(t, tenantID, tid)
				return []Policy{{PolicyUUID: pUUID, Name: "billing-read", Description: &desc, Document: elevatedPolicyDoc,
					Version: "v2", Status: "active", IsSystem: true, CreatedAt: now, UpdatedAt: now}}, nil
			},
		}).ListPolicies(context.Background(), roleUUID, tenantID)
		require.NoError(t, err)
		assert.Equal(t, []PolicyServiceDataResult{{PolicyUUID: pUUID, Name: "billing-read", Description: &desc, Document: elevatedPolicyDoc,
			Version: "v2", Status: "active", IsSystem: true, CreatedAt: now, UpdatedAt: now}}, got)
	})

	t.Run("no attachments returns an empty, non-nil slice", func(t *testing.T) {
		got, err := newSvc(t, ops, &mockRolePolicyRepo{}).ListPolicies(context.Background(), roleUUID, tenantID)
		require.NoError(t, err)
		assert.NotNil(t, got)
		assert.Empty(t, got)
	})
}

func TestRoleService_ListRolesByPolicy(t *testing.T) {
	policyUUID := uuid.New()
	newSvc := func(t *testing.T, policy func() (*Policy, error), rp RolePolicyRepository, wired bool) RoleService {
		svc := mustNewRoleService(RoleServiceDeps{RoleRepo: &mockRoleRepo{}, PermissionRepo: &mockPermissionRepo{}, RolePermissionRepo: &mockRolePermissionRepo{}, Actors: &mockActorReader{}, TenantRepo: &mockTenantRepo{}})
		if wired {
			svc.(*roleService).policyRepo = &mockPolicyRepo{findByUUIDAndTenantIDFn: func(id uuid.UUID, tid int64) (*Policy, error) {
				assert.Equal(t, policyUUID, id)
				assert.Equal(t, tenantID, tid)
				return policy()
			}}
			svc.(*roleService).rolePolicyRepo = rp
		}
		return svc
	}
	billing := func() (*Policy, error) { return &Policy{PolicyID: 9}, nil }
	noList := func(t *testing.T) *mockRolePolicyRepo {
		return &mockRolePolicyRepo{rolesByPolicyFn: func(int64, int64) ([]Role, error) { t.Error("must not list"); return nil, nil }}
	}

	t.Run("not wired fails closed", func(t *testing.T) {
		_, err := newSvc(t, nil, nil, false).ListRolesByPolicy(context.Background(), policyUUID, tenantID)
		require.Error(t, err)
		assert.Equal(t, apperror.KindInternal, apperror.Classify(err).Kind)
	})

	t.Run("policy lookup error", func(t *testing.T) {
		_, err := newSvc(t, func() (*Policy, error) { return nil, errors.New("db") }, noList(t), true).
			ListRolesByPolicy(context.Background(), policyUUID, tenantID)
		require.EqualError(t, err, "db")
	})

	t.Run("missing policy is not found", func(t *testing.T) {
		_, err := newSvc(t, func() (*Policy, error) { return nil, nil }, noList(t), true).
			ListRolesByPolicy(context.Background(), policyUUID, tenantID)
		require.Error(t, err)
		assert.Equal(t, apperror.KindNotFound, apperror.Classify(err).Kind)
	})

	t.Run("listing error", func(t *testing.T) {
		_, err := newSvc(t, billing, &mockRolePolicyRepo{
			rolesByPolicyFn: func(int64, int64) ([]Role, error) { return nil, errors.New("list failed") },
		}, true).ListRolesByPolicy(context.Background(), policyUUID, tenantID)
		require.EqualError(t, err, "list failed")
	})

	t.Run("success maps every field, scoped to the policy and tenant", func(t *testing.T) {
		now := time.Now()
		rUUID := uuid.New()
		got, err := newSvc(t, billing, &mockRolePolicyRepo{
			rolesByPolicyFn: func(policyID, tid int64) ([]Role, error) {
				assert.Equal(t, int64(9), policyID)
				assert.Equal(t, tenantID, tid)
				return []Role{{RoleUUID: rUUID, Name: "billing-clerk", Description: "clerks", IsDefault: true,
					IsSystem: false, Status: "active", CreatedAt: now, UpdatedAt: now}}, nil
			},
		}, true).ListRolesByPolicy(context.Background(), policyUUID, tenantID)
		require.NoError(t, err)
		assert.Equal(t, []RoleServiceDataResult{{RoleUUID: rUUID, Name: "billing-clerk", Description: "clerks", IsDefault: true,
			Status: "active", CreatedAt: now, UpdatedAt: now}}, got)
	})
}
