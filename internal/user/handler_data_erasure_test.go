package user

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
)

// mockDataErasureService is a function-field mock of DataErasureService.
type mockDataErasureService struct {
	active    *DataErasureRequestResult
	cancelled []AdminErasureInput
	err       error
	users     UserRepository
	requestFn func(RequestErasureInput) (*DataErasureRequestResult, error)
	processFn func() error
}

func (m *mockDataErasureService) RequestErasure(_ context.Context, in RequestErasureInput) (*DataErasureRequestResult, error) {
	if m.requestFn != nil {
		return m.requestFn(in)
	}
	return &DataErasureRequestResult{UUID: testResourceUUID, Status: "pending", ScheduledAt: time.Now(), CreatedAt: time.Now()}, nil
}

func (m *mockDataErasureService) ActiveErasure(context.Context, int64, uuid.UUID) (*DataErasureRequestResult, error) {
	return m.active, m.err
}

func (m *mockDataErasureService) CancelErasureByAdmin(_ context.Context, in AdminErasureInput) error {
	m.cancelled = append(m.cancelled, in)
	return m.err
}

// RequestErasureByAdmin runs the service's own checks over users.
func (m *mockDataErasureService) RequestErasureByAdmin(ctx context.Context, in AdminErasureInput) (*DataErasureRequestResult, error) {
	request, err := adminErasureRequest(ctx, m.users, in)
	if err != nil {
		return nil, err
	}
	return m.RequestErasure(ctx, request)
}

func (m *mockDataErasureService) ProcessPendingErasureRequests(_ context.Context) error {
	if m.processFn != nil {
		return m.processFn()
	}
	return nil
}

func erasureResult() *DataErasureRequestResult {
	return &DataErasureRequestResult{
		UUID:        testResourceUUID,
		Status:      "pending",
		Reason:      "user request",
		ScheduledAt: time.Now().Add(30 * 24 * time.Hour),
		CreatedAt:   time.Now(),
	}
}

// ──────────────────────────────────────────────────────────────────────────────
// Admin endpoint — POST /users/{user_uuid}/erasure-requests
// ──────────────────────────────────────────────────────────────────────────────

func TestDataErasureHandler_RequestAdmin_NoTenant(t *testing.T) {
	h := NewDataErasureHandler(&mockDataErasureService{})
	w := httptest.NewRecorder()
	h.RequestAdmin(w, httptest.NewRequest(http.MethodPost, "/users/abc/erasure-requests", nil))
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestDataErasureHandler_RequestAdmin_InvalidUUID(t *testing.T) {
	h := NewDataErasureHandler(&mockDataErasureService{})
	r := withTenantAndActor(httptest.NewRequest(http.MethodPost, "/users/bad/erasure-requests", nil), 5)
	r = withChiParam(r, "user_uuid", "not-a-uuid")
	w := httptest.NewRecorder()
	h.RequestAdmin(w, r)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestDataErasureHandler_RequestAdmin_UserNotFound(t *testing.T) {
	repo := &mockUserRepo{findByUUIDFn: func(any, ...string) (*User, error) { return nil, nil }}
	h := NewDataErasureHandler(&mockDataErasureService{users: repo})
	r := withTenantAndActor(httptest.NewRequest(http.MethodPost, "/users/"+testUserUUID.String()+"/erasure-requests", nil), 5)
	r = withChiParam(r, "user_uuid", testUserUUID.String())
	w := httptest.NewRecorder()
	h.RequestAdmin(w, r)
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestDataErasureHandler_RequestAdmin_CrossTenantRejected(t *testing.T) {
	repo := &mockUserRepo{findByIDFn: erasureActor, findByUUIDFn: func(any, ...string) (*User, error) {
		return &User{UserID: 99, TenantID: 999}, nil // different tenant
	}}
	h := NewDataErasureHandler(&mockDataErasureService{users: repo})
	r := withTenantAndActor(httptest.NewRequest(http.MethodPost, "/users/"+testUserUUID.String()+"/erasure-requests", nil), 5)
	r = withChiParam(r, "user_uuid", testUserUUID.String())
	w := httptest.NewRecorder()
	h.RequestAdmin(w, r)
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestDataErasureHandler_RequestAdmin_BadJSON(t *testing.T) {
	repo := &mockUserRepo{findByIDFn: erasureActor, findByUUIDFn: func(any, ...string) (*User, error) {
		return &User{UserID: 99, TenantID: tenantID}, nil
	}}
	h := NewDataErasureHandler(&mockDataErasureService{users: repo})
	r := withTenantAndActor(badJSONReq(t, http.MethodPost, "/users/"+testUserUUID.String()+"/erasure-requests"), 5)
	r = withChiParam(r, "user_uuid", testUserUUID.String())
	w := httptest.NewRecorder()
	h.RequestAdmin(w, r)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestDataErasureHandler_RequestAdmin_ServiceError(t *testing.T) {
	repo := &mockUserRepo{findByIDFn: erasureActor, findByUUIDFn: func(any, ...string) (*User, error) {
		return &User{UserID: 99, TenantID: tenantID}, nil
	}}
	svc := &mockDataErasureService{requestFn: func(RequestErasureInput) (*DataErasureRequestResult, error) {
		return nil, assert.AnError
	}}
	svc.users = repo
	h := NewDataErasureHandler(svc)
	r := withTenantAndActor(jsonReq(t, http.MethodPost, "/users/"+testUserUUID.String()+"/erasure-requests", map[string]any{"reason": "gdpr"}), 5)
	r = withChiParam(r, "user_uuid", testUserUUID.String())
	w := httptest.NewRecorder()
	h.RequestAdmin(w, r)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestDataErasureHandler_RequestAdmin_Success(t *testing.T) {
	repo := &mockUserRepo{findByIDFn: erasureActor, findByUUIDFn: func(any, ...string) (*User, error) {
		return &User{UserID: 99, TenantID: tenantID}, nil
	}}
	svc := &mockDataErasureService{requestFn: func(in RequestErasureInput) (*DataErasureRequestResult, error) {
		assert.Equal(t, tenantID, in.TenantID)
		assert.Equal(t, int64(99), in.UserID)
		// Admin-initiated: requested_by_admin_id set.
		if assert.NotNil(t, in.RequestedByAdminID) {
			assert.Equal(t, int64(5), *in.RequestedByAdminID)
		}
		assert.Equal(t, "gdpr", in.Reason)
		return erasureResult(), nil
	}}
	svc.users = repo
	h := NewDataErasureHandler(svc)
	r := withTenantAndActor(jsonReq(t, http.MethodPost, "/users/"+testUserUUID.String()+"/erasure-requests", map[string]any{"reason": "gdpr"}), 5)
	r = withChiParam(r, "user_uuid", testUserUUID.String())
	w := httptest.NewRecorder()
	h.RequestAdmin(w, r)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "pending")
}

// IDP-019: an admin soft-deleted account still holds its PII, so erasure can be
// requested for it; the subject's address is handed on for the notice.
func TestDataErasureHandler_RequestAdmin_SoftDeletedUser(t *testing.T) {
	repo := &mockUserRepo{
		findByIDFn:   erasureActor,
		findByUUIDFn: func(any, ...string) (*User, error) { return nil, nil }, // scoped lookup misses it
		findByUUIDIncludingDeletedFn: func(uuid.UUID) (*User, error) {
			return &User{UserID: 99, TenantID: tenantID, Email: "gone@example.com"}, nil
		},
	}
	var got RequestErasureInput
	svc := &mockDataErasureService{requestFn: func(in RequestErasureInput) (*DataErasureRequestResult, error) {
		got = in
		return erasureResult(), nil
	}}
	svc.users = repo
	h := NewDataErasureHandler(svc)
	r := withTenantAndActor(jsonReq(t, http.MethodPost, "/users/"+testUserUUID.String()+"/erasure-requests", map[string]any{}), 5)
	r = withChiParam(r, "user_uuid", testUserUUID.String())
	w := httptest.NewRecorder()
	h.RequestAdmin(w, r)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, int64(99), got.UserID)
	assert.Equal(t, "gone@example.com", got.NotifyEmail)
}

func TestDataErasureHandler_RequestAdmin_EmptyBodyOK(t *testing.T) {
	repo := &mockUserRepo{findByIDFn: erasureActor, findByUUIDFn: func(any, ...string) (*User, error) {
		return &User{UserID: 99, TenantID: tenantID}, nil
	}}
	svc := &mockDataErasureService{requestFn: func(in RequestErasureInput) (*DataErasureRequestResult, error) {
		assert.Equal(t, "", in.Reason)
		return erasureResult(), nil
	}}
	svc.users = repo
	h := NewDataErasureHandler(svc)
	r := withTenantAndActor(httptest.NewRequest(http.MethodPost, "/users/"+testUserUUID.String()+"/erasure-requests", nil), 5)
	r = withChiParam(r, "user_uuid", testUserUUID.String())
	w := httptest.NewRecorder()
	h.RequestAdmin(w, r)
	assert.Equal(t, http.StatusOK, w.Code)
}

// erasureActor is the acting admin (user 5) the RequestAdmin tests sign in as.
func erasureActor(any, ...string) (*User, error) {
	return &User{UserID: 5, TenantID: tenantID}, nil
}

// IDP-005: an admin cannot request erasure of the tenant owner (or of anyone
// holding an elevated permission the admin lacks).
func TestDataErasureHandler_RequestAdmin_RefusesTheOwner(t *testing.T) {
	repo := &mockUserRepo{
		findByIDFn:      erasureActor,
		findByUUIDFn:    func(any, ...string) (*User, error) { return &User{UserID: 99, TenantID: tenantID}, nil },
		isTenantOwnerFn: func(userID, _ int64) (bool, error) { return userID == 99, nil },
	}
	called := false
	svc := &mockDataErasureService{requestFn: func(RequestErasureInput) (*DataErasureRequestResult, error) {
		called = true
		return erasureResult(), nil
	}}
	r := withTenantAndActor(jsonReq(t, http.MethodPost, "/users/"+testUserUUID.String()+"/erasure-requests", map[string]any{}), 5)
	r = withChiParam(r, "user_uuid", testUserUUID.String())
	w := httptest.NewRecorder()
	svc.users = repo
	NewDataErasureHandler(svc).RequestAdmin(w, r)
	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.False(t, called)
}

func TestDataErasureHandler_SeeAndCancel(t *testing.T) {
	call := func(h http.HandlerFunc, id string, actor bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		if actor {
			r = withTenantAndActor(r, 5)
		}
		w := httptest.NewRecorder()
		h(w, withChiParam(r, "user_uuid", id))
		return w
	}
	id := testUserUUID.String()
	svc := &mockDataErasureService{active: erasureResult()}
	h := NewDataErasureHandler(svc)

	assert.Contains(t, call(h.GetActive, id, true).Body.String(), "scheduled_at")
	svc.active = nil
	assert.Equal(t, http.StatusOK, call(h.GetActive, id, true).Code, "none is an answer, not an error")
	assert.Equal(t, http.StatusOK, call(h.CancelAdmin, id, true).Code)
	assert.Equal(t, testUserUUID, svc.cancelled[0].UserUUID)

	svc.err = apperror.NewConflict("busy")
	for _, f := range []http.HandlerFunc{h.GetActive, h.CancelAdmin} {
		assert.Equal(t, http.StatusConflict, call(f, id, true).Code)
		assert.Equal(t, http.StatusBadRequest, call(f, "nope", true).Code)
		assert.GreaterOrEqual(t, call(f, id, false).Code, 400)
	}
}
