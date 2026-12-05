package iam

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// recordingAuditLogger captures the management audit entries a handler writes.
type recordingAuditLogger struct {
	entries []auditlog.LogEntry
}

func (r *recordingAuditLogger) Log(_ context.Context, e auditlog.LogEntry) error {
	r.entries = append(r.entries, e)
	return nil
}

// IAM-008: POST/DELETE /roles/{role_uuid}/policies/{policy_uuid}.
func TestRoleHandler_AttachDetachPolicy(t *testing.T) {
	const actorUserID int64 = 42
	policyUUID := uuid.MustParse("00000000-0000-0000-0000-000000000077")

	withActor := func(r *http.Request) *http.Request {
		return middleware.WithAuthContext(r, &authctx.AuthContext{
			Tenant: &authctx.AuthTenant{TenantID: tenantID, TenantUUID: testTenantUUID},
			User:   &authctx.AuthUser{UserID: actorUserID, UserUUID: testUserUUID},
		})
	}
	req := func(method, role, policy string) *http.Request {
		r := httptest.NewRequest(method, "/roles/x/policies/y", nil)
		r = withChiParam(r, "role_uuid", role)
		return withChiParam(r, "policy_uuid", policy)
	}

	type call struct {
		role, policy uuid.UUID
		tenant, user int64
	}
	// failIfCalled records that a short-circuiting path still reached the service.
	failIfCalled := func(t *testing.T) func(uuid.UUID, uuid.UUID, int64, int64) error {
		return func(uuid.UUID, uuid.UUID, int64, int64) error {
			t.Error("service must not be called")
			return nil
		}
	}

	for _, tc := range []struct {
		name   string
		attach bool
		action string
		msg    string
	}{
		{"attach", true, "role.attach_policy", "Policy attached to role successfully"},
		{"detach", false, "role.detach_policy", "Policy detached from role successfully"},
	} {
		invoke := func(h *RoleHandler, w http.ResponseWriter, r *http.Request) {
			if tc.attach {
				h.AttachPolicy(w, r)
			} else {
				h.DetachPolicy(w, r)
			}
		}
		method := http.MethodPost
		if !tc.attach {
			method = http.MethodDelete
		}
		guarded := func(t *testing.T) *mockRoleService {
			return &mockRoleService{attachPolicyFn: failIfCalled(t), detachPolicyFn: failIfCalled(t)}
		}

		t.Run(tc.name+": no tenant or user returns 401", func(t *testing.T) {
			for name, r := range map[string]*http.Request{
				"no auth context": req(method, testResourceUUID.String(), policyUUID.String()),
				"tenant only":     withTenant(req(method, testResourceUUID.String(), policyUUID.String())),
			} {
				w := httptest.NewRecorder()
				invoke(NewRoleHandler(guarded(t)), w, r)
				assert.Equal(t, http.StatusUnauthorized, w.Code, name)
				assert.Contains(t, w.Body.String(), "Tenant or user not found in context", name)
			}
		})

		t.Run(tc.name+": invalid role uuid returns 400", func(t *testing.T) {
			w := httptest.NewRecorder()
			invoke(NewRoleHandler(guarded(t)), w, withActor(req(method, "bad", policyUUID.String())))
			assert.Equal(t, http.StatusBadRequest, w.Code)
			assert.Contains(t, w.Body.String(), "Invalid role UUID")
		})

		t.Run(tc.name+": invalid policy uuid returns 400", func(t *testing.T) {
			w := httptest.NewRecorder()
			invoke(NewRoleHandler(guarded(t)), w, withActor(req(method, testResourceUUID.String(), "bad")))
			assert.Equal(t, http.StatusBadRequest, w.Code)
			assert.Contains(t, w.Body.String(), "Invalid policy UUID")
		})

		for _, se := range []struct {
			name   string
			err    error
			status int
			body   string
		}{
			{"role not found returns 404", apperror.NewNotFound("role"), http.StatusNotFound, "role"},
			{"policy beyond the actor's authority returns 403", apperror.NewForbidden(`you cannot grant "tenant:delete"`), http.StatusForbidden, "tenant:delete"},
			{"system role returns 400", apperror.NewValidation("system role is not allowed to be updated"), http.StatusBadRequest, "system role"},
			{"unexpected error returns 500 without leaking it", errors.New("pq: connection refused"), http.StatusInternalServerError, "Failed to change role policy"},
		} {
			t.Run(tc.name+": "+se.name, func(t *testing.T) {
				fail := func(uuid.UUID, uuid.UUID, int64, int64) error { return se.err }
				svc := &mockRoleService{attachPolicyFn: failIfCalled(t), detachPolicyFn: failIfCalled(t)}
				if tc.attach {
					svc.attachPolicyFn = fail
				} else {
					svc.detachPolicyFn = fail
				}
				audit := &recordingAuditLogger{}
				h := NewRoleHandler(svc)
				h.SetAuditLogger(audit)
				w := httptest.NewRecorder()
				invoke(h, w, withActor(req(method, testResourceUUID.String(), policyUUID.String())))
				assert.Equal(t, se.status, w.Code)
				assert.Contains(t, w.Body.String(), se.body)
				assert.NotContains(t, w.Body.String(), "connection refused")
				assert.Empty(t, audit.entries, "a failed change is not audited as a success")
			})
		}

		t.Run(tc.name+": success returns 200 and audits the change", func(t *testing.T) {
			var got []call
			record := func(role, policy uuid.UUID, tenant, user int64) error {
				got = append(got, call{role, policy, tenant, user})
				return nil
			}
			svc := &mockRoleService{attachPolicyFn: failIfCalled(t), detachPolicyFn: failIfCalled(t)}
			if tc.attach {
				svc.attachPolicyFn = record
			} else {
				svc.detachPolicyFn = record
			}
			audit := &recordingAuditLogger{}
			h := NewRoleHandler(svc)
			h.SetAuditLogger(audit)
			w := httptest.NewRecorder()
			invoke(h, w, withActor(req(method, testResourceUUID.String(), policyUUID.String())))

			require.Equal(t, http.StatusOK, w.Code)
			var body map[string]any
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
			assert.Equal(t, true, body["success"])
			assert.Equal(t, tc.msg, body["message"])
			assert.Equal(t, []call{{testResourceUUID, policyUUID, tenantID, actorUserID}}, got)

			require.Len(t, audit.entries, 1)
			e := audit.entries[0]
			assert.Equal(t, tc.action, e.Action)
			assert.Equal(t, tenantID, e.TenantID)
			require.NotNil(t, e.ActorUserID)
			assert.Equal(t, actorUserID, *e.ActorUserID)
			assert.Equal(t, "role", e.ResourceType)
			assert.Equal(t, testResourceUUID.String(), e.ResourceID)
			assert.Equal(t, "success", e.Outcome)
			assert.JSONEq(t, `{"update":{"role_id":"`+testResourceUUID.String()+`","policy_id":"`+policyUUID.String()+`"}}`, e.Changes)
		})
	}
}
