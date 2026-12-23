package iam

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
)

func policyHistoryEntry() *PolicyHistoryEntryResult {
	return &PolicyHistoryEntryResult{
		UUID:          uuid.New(),
		VersionNumber: 1,
		Name:          "storage-writer",
		Document:      datatypes.JSON([]byte(`{"version":"v1","statement":[]}`)),
		PolicyVersion: "v1",
		SnapshotAt:    time.Now(),
	}
}

// ---------------------------------------------------------------------------
// ListHistory — GET /policies/{policy_uuid}/history
// ---------------------------------------------------------------------------

func TestPolicyHistoryHandler_ListHistory_NoTenant(t *testing.T) {
	h := NewPolicyHistoryHandler(&mockPolicyService{})
	w := httptest.NewRecorder()
	h.ListHistory(w, httptest.NewRequest(http.MethodGet, "/policies/x/history", nil))
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestPolicyHistoryHandler_ListHistory_InvalidUUID(t *testing.T) {
	h := NewPolicyHistoryHandler(&mockPolicyService{})
	r := withTenant(httptest.NewRequest(http.MethodGet, "/policies/bad/history", nil))
	r = withChiParam(r, "policy_uuid", "not-a-uuid")
	w := httptest.NewRecorder()
	h.ListHistory(w, r)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestPolicyHistoryHandler_ListHistory_ServiceError(t *testing.T) {
	svc := &mockPolicyService{getHistoryFn: func(uuid.UUID, int64, int, int) (*PolicyHistoryListResult, error) {
		return nil, apperror.NewNotFoundWithReason("policy not found")
	}}
	h := NewPolicyHistoryHandler(svc)
	id := uuid.New()
	r := withTenant(httptest.NewRequest(http.MethodGet, "/policies/"+id.String()+"/history", nil))
	r = withChiParam(r, "policy_uuid", id.String())
	w := httptest.NewRecorder()
	h.ListHistory(w, r)
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestPolicyHistoryHandler_ListHistory_Success(t *testing.T) {
	svc := &mockPolicyService{getHistoryFn: func(_ uuid.UUID, _ int64, page, limit int) (*PolicyHistoryListResult, error) {
		assert.Equal(t, 2, page)
		assert.Equal(t, 5, limit)
		return &PolicyHistoryListResult{
			Data:       []PolicyHistoryEntryResult{*policyHistoryEntry()},
			Total:      1,
			Page:       2,
			Limit:      5,
			TotalPages: 1,
		}, nil
	}}
	h := NewPolicyHistoryHandler(svc)
	id := uuid.New()
	r := withTenant(httptest.NewRequest(http.MethodGet, "/policies/"+id.String()+"/history?page=2&limit=5", nil))
	r = withChiParam(r, "policy_uuid", id.String())
	w := httptest.NewRecorder()
	h.ListHistory(w, r)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "storage-writer")
}

// ---------------------------------------------------------------------------
// GetHistoryVersion — GET /policies/{policy_uuid}/history/{version_number}
// ---------------------------------------------------------------------------

func TestPolicyHistoryHandler_GetVersion_NoTenant(t *testing.T) {
	h := NewPolicyHistoryHandler(&mockPolicyService{})
	w := httptest.NewRecorder()
	h.GetHistoryVersion(w, httptest.NewRequest(http.MethodGet, "/policies/x/history/1", nil))
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestPolicyHistoryHandler_GetVersion_InvalidUUID(t *testing.T) {
	h := NewPolicyHistoryHandler(&mockPolicyService{})
	r := withTenant(httptest.NewRequest(http.MethodGet, "/policies/bad/history/1", nil))
	r = withChiParam(r, "policy_uuid", "not-a-uuid")
	r = withChiParam(r, "version_number", "1")
	w := httptest.NewRecorder()
	h.GetHistoryVersion(w, r)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestPolicyHistoryHandler_GetVersion_InvalidVersion(t *testing.T) {
	h := NewPolicyHistoryHandler(&mockPolicyService{})
	id := uuid.New()
	r := withTenant(httptest.NewRequest(http.MethodGet, "/policies/"+id.String()+"/history/abc", nil))
	r = withChiParam(r, "policy_uuid", id.String())
	r = withChiParam(r, "version_number", "abc")
	w := httptest.NewRecorder()
	h.GetHistoryVersion(w, r)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestPolicyHistoryHandler_GetVersion_NotFound(t *testing.T) {
	svc := &mockPolicyService{getHistoryVersionFn: func(uuid.UUID, int64, int) (*PolicyHistoryEntryResult, error) {
		return nil, apperror.NewNotFoundWithReason("policy version not found")
	}}
	h := NewPolicyHistoryHandler(svc)
	id := uuid.New()
	r := withTenant(httptest.NewRequest(http.MethodGet, "/policies/"+id.String()+"/history/9", nil))
	r = withChiParam(r, "policy_uuid", id.String())
	r = withChiParam(r, "version_number", "9")
	w := httptest.NewRecorder()
	h.GetHistoryVersion(w, r)
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestPolicyHistoryHandler_GetVersion_Success(t *testing.T) {
	svc := &mockPolicyService{getHistoryVersionFn: func(_ uuid.UUID, _ int64, version int) (*PolicyHistoryEntryResult, error) {
		assert.Equal(t, 3, version)
		return policyHistoryEntry(), nil
	}}
	h := NewPolicyHistoryHandler(svc)
	id := uuid.New()
	r := withTenant(httptest.NewRequest(http.MethodGet, "/policies/"+id.String()+"/history/3", nil))
	r = withChiParam(r, "policy_uuid", id.String())
	r = withChiParam(r, "version_number", "3")
	w := httptest.NewRecorder()
	h.GetHistoryVersion(w, r)
	assert.Equal(t, http.StatusOK, w.Code)
	// The detail response includes the full document for diff/rollback.
	assert.Contains(t, w.Body.String(), "statement")
}

func TestPolicyHistoryHandler_ListHistory_QueryDefaults(t *testing.T) {
	for _, tc := range []struct {
		name, query string
		page, limit int
	}{
		{"absent params use page 1 limit 20", "", 1, 20},
		{"non-numeric params fall back to defaults", "?page=abc&limit=xyz", 1, 20},
		{"zero and negative fall back to defaults", "?page=0&limit=-5", 1, 20},
		{"limit above 100 falls back to the default", "?page=3&limit=101", 3, 20},
		{"limit of exactly 100 is honoured", "?limit=100", 1, 100},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id := uuid.New()
			called := false
			svc := &mockPolicyService{getHistoryFn: func(got uuid.UUID, tid int64, page, limit int) (*PolicyHistoryListResult, error) {
				called = true
				assert.Equal(t, id, got)
				assert.Equal(t, tenantID, tid)
				assert.Equal(t, tc.page, page)
				assert.Equal(t, tc.limit, limit)
				return &PolicyHistoryListResult{Page: page, Limit: limit}, nil
			}}
			r := withTenant(httptest.NewRequest(http.MethodGet, "/policies/"+id.String()+"/history"+tc.query, nil))
			r = withChiParam(r, "policy_uuid", id.String())
			w := httptest.NewRecorder()
			NewPolicyHistoryHandler(svc).ListHistory(w, r)
			assert.Equal(t, http.StatusOK, w.Code)
			assert.True(t, called)
			assert.Contains(t, w.Body.String(), `"rows":[]`)
		})
	}
}

func TestPolicyHistoryHandler_GetVersion_RendersOptionalFields(t *testing.T) {
	get := func(t *testing.T, entry *PolicyHistoryEntryResult) map[string]any {
		t.Helper()
		svc := &mockPolicyService{getHistoryVersionFn: func(uuid.UUID, int64, int) (*PolicyHistoryEntryResult, error) { return entry, nil }}
		id := uuid.New()
		r := withTenant(httptest.NewRequest(http.MethodGet, "/policies/"+id.String()+"/history/1", nil))
		r = withChiParam(r, "policy_uuid", id.String())
		r = withChiParam(r, "version_number", "1")
		w := httptest.NewRecorder()
		NewPolicyHistoryHandler(svc).GetHistoryVersion(w, r)
		require.Equal(t, http.StatusOK, w.Code)
		var body struct {
			Data map[string]any `json:"data"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		return body.Data
	}

	t.Run("description and change reason are rendered when set", func(t *testing.T) {
		e := policyHistoryEntry()
		desc, reason := "writes objects", "tightened resource scope"
		e.Description, e.ChangeReason = &desc, &reason
		data := get(t, e)
		assert.Equal(t, desc, data["description"])
		assert.Equal(t, reason, data["change_reason"])
		assert.Equal(t, e.UUID.String(), data["uuid"])
	})

	t.Run("unset optional fields are omitted and an empty document renders as {}", func(t *testing.T) {
		e := policyHistoryEntry()
		e.Document = nil
		data := get(t, e)
		assert.NotContains(t, data, "description")
		assert.NotContains(t, data, "change_reason")
		assert.Equal(t, map[string]any{}, data["document"])
	})
}

// UIX-240: the list rows carry the change reason the edit form collected (the
// DTO used to drop it, so the History tab could never show it).
func TestPolicyHistoryHandler_ListHistory_CarriesTheChangeReason(t *testing.T) {
	withReason, without := policyHistoryEntry(), policyHistoryEntry()
	withReason.ChangeReason = strPtr("moved to role reads")
	svc := &mockPolicyService{getHistoryFn: func(uuid.UUID, int64, int, int) (*PolicyHistoryListResult, error) {
		return &PolicyHistoryListResult{Data: []PolicyHistoryEntryResult{*withReason, *without}, Total: 2, Page: 1, Limit: 20, TotalPages: 1}, nil
	}}
	id := uuid.New()
	r := withChiParam(withTenant(httptest.NewRequest(http.MethodGet, "/policies/"+id.String()+"/history", nil)), "policy_uuid", id.String())
	w := httptest.NewRecorder()
	NewPolicyHistoryHandler(svc).ListHistory(w, r)
	require.Equal(t, http.StatusOK, w.Code)

	var body struct {
		Data struct {
			Rows []map[string]any `json:"rows"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.Len(t, body.Data.Rows, 2)
	assert.Equal(t, "moved to role reads", body.Data.Rows[0]["change_reason"])
	assert.NotContains(t, body.Data.Rows[1], "change_reason", "a row with no reason omits the key")
}
