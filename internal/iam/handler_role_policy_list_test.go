package iam

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

// UIX-007: a role's attached policies, and a policy's roles, can be read.
func TestRoleHandler_ListPolicies(t *testing.T) {
	req := func(param string) *http.Request {
		return withChiParam(httptest.NewRequest(http.MethodGet, "/roles/x/policies", nil), "role_uuid", param)
	}
	t.Run("no tenant returns 401", func(t *testing.T) {
		w := httptest.NewRecorder()
		NewRoleHandler(&mockRoleService{}).ListPolicies(w, req(testResourceUUID.String()))
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})
	t.Run("invalid uuid returns 400", func(t *testing.T) {
		w := httptest.NewRecorder()
		NewRoleHandler(&mockRoleService{}).ListPolicies(w, withTenant(req("bad")))
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})
	t.Run("role of another tenant reads as not found", func(t *testing.T) {
		svc := &mockRoleService{listPoliciesFn: func(uuid.UUID, int64) ([]PolicyServiceDataResult, error) { return nil, errNotFound }}
		w := httptest.NewRecorder()
		NewRoleHandler(svc).ListPolicies(w, withTenant(req(testResourceUUID.String())))
		assert.Equal(t, http.StatusNotFound, w.Code)
	})
	t.Run("success lists the policies, [] when none", func(t *testing.T) {
		var gotRole uuid.UUID
		svc := &mockRoleService{listPoliciesFn: func(role uuid.UUID, _ int64) ([]PolicyServiceDataResult, error) {
			gotRole = role
			return []PolicyServiceDataResult{{Name: "billing-read"}}, nil
		}}
		w := httptest.NewRecorder()
		NewRoleHandler(svc).ListPolicies(w, withTenant(req(testResourceUUID.String())))
		assert.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, testResourceUUID, gotRole)
		assert.Contains(t, w.Body.String(), "billing-read")

		w = httptest.NewRecorder()
		NewRoleHandler(&mockRoleService{}).ListPolicies(w, withTenant(req(testResourceUUID.String())))
		assert.Contains(t, w.Body.String(), `"data":[]`)
	})
}

func TestRoleHandler_ListRolesByPolicy(t *testing.T) {
	req := func(param string) *http.Request {
		return withChiParam(httptest.NewRequest(http.MethodGet, "/policies/x/roles", nil), "policy_uuid", param)
	}
	t.Run("no tenant returns 401", func(t *testing.T) {
		w := httptest.NewRecorder()
		NewRoleHandler(&mockRoleService{}).ListRolesByPolicy(w, req(testResourceUUID.String()))
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})
	t.Run("invalid uuid returns 400", func(t *testing.T) {
		w := httptest.NewRecorder()
		NewRoleHandler(&mockRoleService{}).ListRolesByPolicy(w, withTenant(req("bad")))
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})
	t.Run("not found", func(t *testing.T) {
		svc := &mockRoleService{listRolesByPolicyFn: func(uuid.UUID, int64) ([]RoleServiceDataResult, error) { return nil, errNotFound }}
		w := httptest.NewRecorder()
		NewRoleHandler(svc).ListRolesByPolicy(w, withTenant(req(testResourceUUID.String())))
		assert.Equal(t, http.StatusNotFound, w.Code)
	})
	t.Run("success", func(t *testing.T) {
		svc := &mockRoleService{listRolesByPolicyFn: func(uuid.UUID, int64) ([]RoleServiceDataResult, error) {
			return []RoleServiceDataResult{{Name: "billing-clerk"}}, nil
		}}
		w := httptest.NewRecorder()
		NewRoleHandler(svc).ListRolesByPolicy(w, withTenant(req(testResourceUUID.String())))
		assert.Equal(t, http.StatusOK, w.Code)
		assert.Contains(t, w.Body.String(), "billing-clerk")
	})
}
