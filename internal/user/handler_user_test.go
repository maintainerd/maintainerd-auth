package user

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
)

func TestUserHandler_GetUsers_NoTenant(t *testing.T) {
	h := NewUserHandler(&mockUserService{})
	r := httptest.NewRequest(http.MethodGet, "/users", nil)
	w := httptest.NewRecorder()
	h.GetUsers(w, r)
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestUserHandler_GetUsers_ServiceError(t *testing.T) {
	svc := &mockUserService{
		getFn: func(UserServiceGetFilter) (*UserServiceGetResult, error) {
			return nil, assert.AnError
		},
	}
	h := NewUserHandler(svc)
	r := withTenant(httptest.NewRequest(http.MethodGet, "/users?page=1&limit=10", nil))
	w := httptest.NewRecorder()
	h.GetUsers(w, r)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestUserHandler_GetUsers_Success(t *testing.T) {
	svc := &mockUserService{
		getFn: func(UserServiceGetFilter) (*UserServiceGetResult, error) {
			return &UserServiceGetResult{}, nil
		},
	}
	h := NewUserHandler(svc)
	r := withTenant(httptest.NewRequest(http.MethodGet, "/users?page=1&limit=10", nil))
	w := httptest.NewRecorder()
	h.GetUsers(w, r)
	assert.Equal(t, http.StatusOK, w.Code)
}

// UIX-021: deleted=true asks for soft-deleted users, and each row says when
// it was deleted.
func TestUserHandler_GetUsers_Deleted(t *testing.T) {
	deletedAt := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	var got UserServiceGetFilter
	svc := &mockUserService{
		getFn: func(f UserServiceGetFilter) (*UserServiceGetResult, error) {
			got = f
			return &UserServiceGetResult{Data: []UserServiceDataResult{{Username: "gone", DeletedAt: &deletedAt}}}, nil
		},
	}
	w := httptest.NewRecorder()
	NewUserHandler(svc).GetUsers(w, withTenant(httptest.NewRequest(http.MethodGet, "/users?page=1&limit=10&deleted=true", nil)))
	assert.Equal(t, http.StatusOK, w.Code)
	assert.True(t, got.Deleted)
	assert.Contains(t, w.Body.String(), `"deleted_at":"2026-11-01T00:00:00Z"`)
}

func TestUserHandler_GetUserByUUID_NoTenant(t *testing.T) {
	h := NewUserHandler(&mockUserService{})
	r := withChiParam(httptest.NewRequest(http.MethodGet, "/users/"+testResourceUUID.String(), nil), "user_uuid", testResourceUUID.String())
	w := httptest.NewRecorder()
	h.GetUser(w, r)
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestUserHandler_GetUserByUUID_InvalidUUID(t *testing.T) {
	h := NewUserHandler(&mockUserService{})
	r := withTenant(withChiParam(httptest.NewRequest(http.MethodGet, "/users/bad", nil), "user_uuid", "bad"))
	w := httptest.NewRecorder()
	h.GetUser(w, r)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestUserHandler_GetUserByUUID_NotFound(t *testing.T) {
	svc := &mockUserService{
		getByUUIDFn: func(id uuid.UUID, tid int64) (*UserServiceDataResult, error) {
			return nil, errNotFound
		},
	}
	h := NewUserHandler(svc)
	r := withTenant(withChiParam(httptest.NewRequest(http.MethodGet, "/users/"+testResourceUUID.String(), nil), "user_uuid", testResourceUUID.String()))
	w := httptest.NewRecorder()
	h.GetUser(w, r)
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestUserHandler_CreateUser_NoTenant(t *testing.T) {
	h := NewUserHandler(&mockUserService{})
	r := jsonReq(t, http.MethodPost, "/users", map[string]string{"username": "u"})
	w := httptest.NewRecorder()
	h.CreateUser(w, r)
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestUserHandler_CreateUser_ServiceError(t *testing.T) {
	svc := &mockUserService{
		createFn: func(u string, e, ph *string, pw, s string, meta datatypes.JSON, tUUID string, creator uuid.UUID) (*UserServiceDataResult, error) {
			return nil, assert.AnError
		},
	}
	h := NewUserHandler(svc)
	r := withTenantAndUser(jsonReq(t, http.MethodPost, "/users", map[string]any{
		"username": "user1", "password": "P@ssw0rd1!", "status": "active", "tenant_id": testTenantUUID.String(),
	}))
	w := httptest.NewRecorder()
	h.CreateUser(w, r)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestUserHandler_DeleteUser_NoTenant(t *testing.T) {
	h := NewUserHandler(&mockUserService{})
	r := withChiParam(httptest.NewRequest(http.MethodDelete, "/", nil), "user_uuid", testResourceUUID.String())
	w := httptest.NewRecorder()
	h.DeleteUser(w, r)
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestUserHandler_DeleteUser_InvalidUUID(t *testing.T) {
	h := NewUserHandler(&mockUserService{})
	r := withTenantAndUser(withChiParam(httptest.NewRequest(http.MethodDelete, "/users/bad", nil), "user_uuid", "bad"))
	w := httptest.NewRecorder()
	h.DeleteUser(w, r)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestUserHandler_DeleteUser_ServiceError(t *testing.T) {
	svc := &mockUserService{
		deleteByUUIDFn: func(id uuid.UUID, tid int64, deleter uuid.UUID) (*UserServiceDataResult, error) {
			return nil, assert.AnError
		},
	}
	h := NewUserHandler(svc)
	r := withTenantAndUser(withChiParam(httptest.NewRequest(http.MethodDelete, "/users/"+testResourceUUID.String(), nil), "user_uuid", testResourceUUID.String()))
	w := httptest.NewRecorder()
	h.DeleteUser(w, r)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestUserHandler_DeleteUser_Success(t *testing.T) {
	svc := &mockUserService{
		deleteByUUIDFn: func(id uuid.UUID, tid int64, deleter uuid.UUID) (*UserServiceDataResult, error) {
			return &UserServiceDataResult{}, nil
		},
	}
	h := NewUserHandler(svc)
	r := withTenantAndUser(withChiParam(httptest.NewRequest(http.MethodDelete, "/users/"+testResourceUUID.String(), nil), "user_uuid", testResourceUUID.String()))
	w := httptest.NewRecorder()
	h.DeleteUser(w, r)
	assert.Equal(t, http.StatusOK, w.Code)
}

// ---------------------------------------------------------------------------
// GetUsers – missing branches
// ---------------------------------------------------------------------------

func TestUserHandler_GetUsers_ValidationError(t *testing.T) {
	r := withTenant(httptest.NewRequest(http.MethodGet, "/users?page=1&limit=10&sort_order=bad", nil))
	w := httptest.NewRecorder()
	NewUserHandler(&mockUserService{}).GetUsers(w, r)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestUserHandler_GetUsers_WithFiltersAndRows(t *testing.T) {
	roleID := uuid.New()
	svc := &mockUserService{
		getFn: func(UserServiceGetFilter) (*UserServiceGetResult, error) {
			ten := &TenantServiceDataResult{Name: "t1"}
			return &UserServiceGetResult{
				Data:  []UserServiceDataResult{{Username: "u1", Tenant: ten}},
				Total: 1, Page: 1, Limit: 10, TotalPages: 1,
			}, nil
		},
	}
	url := "/users?page=1&limit=10&status=active&role_id=" + roleID.String()
	r := withTenant(httptest.NewRequest(http.MethodGet, url, nil))
	w := httptest.NewRecorder()
	NewUserHandler(svc).GetUsers(w, r)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestUserHandler_GetUsers_WithClientFilter(t *testing.T) {
	svc := &mockUserService{
		getFn: func(UserServiceGetFilter) (*UserServiceGetResult, error) {
			return &UserServiceGetResult{Total: 0, Page: 1, Limit: 10}, nil
		},
	}
	clientID := uuid.New()
	url := "/users?page=1&limit=10&client_id=" + clientID.String()
	r := withTenant(httptest.NewRequest(http.MethodGet, url, nil))
	w := httptest.NewRecorder()
	NewUserHandler(svc).GetUsers(w, r)
	assert.Equal(t, http.StatusOK, w.Code)
}

// ---------------------------------------------------------------------------
// GetUser – success with Tenant covers toUserResponseDTO Tenant branch
// ---------------------------------------------------------------------------

func TestUserHandler_GetUser_Success(t *testing.T) {
	ten := &TenantServiceDataResult{Name: "t1"}
	svc := &mockUserService{
		getByUUIDFn: func(uuid.UUID, int64) (*UserServiceDataResult, error) {
			return &UserServiceDataResult{Username: "u1", Tenant: ten}, nil
		},
	}
	r := withTenant(withChiParam(httptest.NewRequest(http.MethodGet, "/", nil), "user_uuid", testResourceUUID.String()))
	w := httptest.NewRecorder()
	NewUserHandler(svc).GetUser(w, r)
	assert.Equal(t, http.StatusOK, w.Code)
}

// ---------------------------------------------------------------------------
// CreateUser – missing branches
// ---------------------------------------------------------------------------

func TestUserHandler_CreateUser_BadJSON(t *testing.T) {
	r := withTenantAndUser(badJSONReq(t, http.MethodPost, "/users"))
	w := httptest.NewRecorder()
	NewUserHandler(&mockUserService{}).CreateUser(w, r)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestUserHandler_CreateUser_ValidationError(t *testing.T) {
	r := withTenantAndUser(jsonReq(t, http.MethodPost, "/users", map[string]any{"username": ""}))
	w := httptest.NewRecorder()
	NewUserHandler(&mockUserService{}).CreateUser(w, r)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestUserHandler_CreateUser_Success(t *testing.T) {
	svc := &mockUserService{
		createFn: func(u string, e, ph *string, pw, s string, meta datatypes.JSON, tUUID string, creator uuid.UUID) (*UserServiceDataResult, error) {
			return &UserServiceDataResult{Username: u}, nil
		},
	}
	body := map[string]any{"username": "user1", "password": "P@ssw0rd1!", "status": "active", "tenant_id": testTenantUUID.String()}
	r := withTenantAndUser(jsonReq(t, http.MethodPost, "/users", body))
	w := httptest.NewRecorder()
	NewUserHandler(svc).CreateUser(w, r)
	assert.Equal(t, http.StatusCreated, w.Code)
}

// ---------------------------------------------------------------------------
// UpdateUser
// ---------------------------------------------------------------------------

func TestUserHandler_UpdateUser(t *testing.T) {
	validBody := map[string]any{"username": "user1", "status": "active"}

	t.Run("no tenant returns 401", func(t *testing.T) {
		r := jsonReq(t, http.MethodPut, "/", validBody)
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}).UpdateUser(w, r)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("invalid UUID returns 400", func(t *testing.T) {
		r := withTenantAndUser(withChiParam(jsonReq(t, http.MethodPut, "/", validBody), "user_uuid", "bad"))
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}).UpdateUser(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("bad JSON returns 400", func(t *testing.T) {
		r := withTenantAndUser(withChiParam(badJSONReq(t, http.MethodPut, "/"), "user_uuid", testResourceUUID.String()))
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}).UpdateUser(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("validation error returns 400", func(t *testing.T) {
		r := withTenantAndUser(withChiParam(jsonReq(t, http.MethodPut, "/", map[string]any{"username": ""}), "user_uuid", testResourceUUID.String()))
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}).UpdateUser(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("service error returns 500", func(t *testing.T) {
		svc := &mockUserService{updateFn: func(uuid.UUID, int64, string, *string, *string, string, datatypes.JSON, uuid.UUID) (*UserServiceDataResult, error) {
			return nil, errors.New("update error")
		}}
		r := withTenantAndUser(withChiParam(jsonReq(t, http.MethodPut, "/", validBody), "user_uuid", testResourceUUID.String()))
		w := httptest.NewRecorder()
		NewUserHandler(svc).UpdateUser(w, r)
		assert.Equal(t, http.StatusInternalServerError, w.Code)
	})

	t.Run("success returns 200", func(t *testing.T) {
		svc := &mockUserService{updateFn: func(id uuid.UUID, tid int64, u string, e, ph *string, s string, meta datatypes.JSON, updater uuid.UUID) (*UserServiceDataResult, error) {
			return &UserServiceDataResult{Username: u}, nil
		}}
		r := withTenantAndUser(withChiParam(jsonReq(t, http.MethodPut, "/", validBody), "user_uuid", testResourceUUID.String()))
		w := httptest.NewRecorder()
		NewUserHandler(svc).UpdateUser(w, r)
		assert.Equal(t, http.StatusOK, w.Code)
	})
}

// ---------------------------------------------------------------------------
// SetUserStatus
// ---------------------------------------------------------------------------

func TestUserHandler_SetUserStatus(t *testing.T) {
	t.Run("no tenant returns 401", func(t *testing.T) {
		r := jsonReq(t, http.MethodPatch, "/", map[string]any{"status": "active"})
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}).SetUserStatus(w, r)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("invalid UUID returns 400", func(t *testing.T) {
		r := withTenantAndUser(withChiParam(jsonReq(t, http.MethodPatch, "/", map[string]any{"status": "active"}), "user_uuid", "bad"))
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}).SetUserStatus(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("bad JSON returns 400", func(t *testing.T) {
		r := withTenantAndUser(withChiParam(badJSONReq(t, http.MethodPatch, "/"), "user_uuid", testResourceUUID.String()))
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}).SetUserStatus(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("validation error returns 400", func(t *testing.T) {
		r := withTenantAndUser(withChiParam(jsonReq(t, http.MethodPatch, "/", map[string]any{"status": "invalid"}), "user_uuid", testResourceUUID.String()))
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}).SetUserStatus(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("service error returns 500", func(t *testing.T) {
		svc := &mockUserService{setStatusFn: func(uuid.UUID, int64, string, uuid.UUID) (*UserServiceDataResult, error) {
			return nil, errors.New("status error")
		}}
		r := withTenantAndUser(withChiParam(jsonReq(t, http.MethodPatch, "/", map[string]any{"status": "active"}), "user_uuid", testResourceUUID.String()))
		w := httptest.NewRecorder()
		NewUserHandler(svc).SetUserStatus(w, r)
		assert.Equal(t, http.StatusInternalServerError, w.Code)
	})

	t.Run("success returns 200", func(t *testing.T) {
		svc := &mockUserService{setStatusFn: func(id uuid.UUID, tid int64, s string, updater uuid.UUID) (*UserServiceDataResult, error) {
			return &UserServiceDataResult{Status: s}, nil
		}}
		r := withTenantAndUser(withChiParam(jsonReq(t, http.MethodPatch, "/", map[string]any{"status": "active"}), "user_uuid", testResourceUUID.String()))
		w := httptest.NewRecorder()
		NewUserHandler(svc).SetUserStatus(w, r)
		assert.Equal(t, http.StatusOK, w.Code)
	})
}

// ---------------------------------------------------------------------------
// VerifyEmail / VerifyPhone / CompleteAccount
// ---------------------------------------------------------------------------

func TestUserHandler_VerifyEmail(t *testing.T) {
	t.Run("no tenant returns 401", func(t *testing.T) {
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}).VerifyEmail(w, httptest.NewRequest(http.MethodPost, "/", nil))
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})
	t.Run("invalid UUID returns 400", func(t *testing.T) {
		r := withTenant(withChiParam(httptest.NewRequest(http.MethodPost, "/", nil), "user_uuid", "bad"))
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}).VerifyEmail(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})
	t.Run("no actor returns 401", func(t *testing.T) {
		svc := &mockUserService{verifyEmailFn: func(uuid.UUID, int64) (*UserServiceDataResult, error) {
			t.Fatal("service must not be called without an actor")
			return nil, nil
		}}
		r := withTenant(withChiParam(httptest.NewRequest(http.MethodPost, "/", nil), "user_uuid", testResourceUUID.String()))
		w := httptest.NewRecorder()
		NewUserHandler(svc).VerifyEmail(w, r)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})
	t.Run("service error returns 500", func(t *testing.T) {
		svc := &mockUserService{verifyEmailFn: func(uuid.UUID, int64) (*UserServiceDataResult, error) {
			return nil, errors.New("verify error")
		}}
		r := withTenantAndUser(withChiParam(httptest.NewRequest(http.MethodPost, "/", nil), "user_uuid", testResourceUUID.String()))
		w := httptest.NewRecorder()
		NewUserHandler(svc).VerifyEmail(w, r)
		assert.Equal(t, http.StatusInternalServerError, w.Code)
	})
	t.Run("success returns 200", func(t *testing.T) {
		svc := &mockUserService{verifyEmailFn: func(uuid.UUID, int64) (*UserServiceDataResult, error) {
			return &UserServiceDataResult{}, nil
		}}
		r := withTenantAndUser(withChiParam(httptest.NewRequest(http.MethodPost, "/", nil), "user_uuid", testResourceUUID.String()))
		w := httptest.NewRecorder()
		NewUserHandler(svc).VerifyEmail(w, r)
		assert.Equal(t, http.StatusOK, w.Code)
	})
}

func TestUserHandler_VerifyPhone(t *testing.T) {
	t.Run("no tenant returns 401", func(t *testing.T) {
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}).VerifyPhone(w, httptest.NewRequest(http.MethodPost, "/", nil))
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})
	t.Run("invalid UUID returns 400", func(t *testing.T) {
		r := withTenant(withChiParam(httptest.NewRequest(http.MethodPost, "/", nil), "user_uuid", "bad"))
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}).VerifyPhone(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})
	t.Run("no actor returns 401", func(t *testing.T) {
		svc := &mockUserService{verifyPhoneFn: func(uuid.UUID, int64) (*UserServiceDataResult, error) {
			t.Fatal("service must not be called without an actor")
			return nil, nil
		}}
		r := withTenant(withChiParam(httptest.NewRequest(http.MethodPost, "/", nil), "user_uuid", testResourceUUID.String()))
		w := httptest.NewRecorder()
		NewUserHandler(svc).VerifyPhone(w, r)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})
	t.Run("service error returns 500", func(t *testing.T) {
		svc := &mockUserService{verifyPhoneFn: func(uuid.UUID, int64) (*UserServiceDataResult, error) {
			return nil, errors.New("verify error")
		}}
		r := withTenantAndUser(withChiParam(httptest.NewRequest(http.MethodPost, "/", nil), "user_uuid", testResourceUUID.String()))
		w := httptest.NewRecorder()
		NewUserHandler(svc).VerifyPhone(w, r)
		assert.Equal(t, http.StatusInternalServerError, w.Code)
	})
	t.Run("success returns 200", func(t *testing.T) {
		svc := &mockUserService{verifyPhoneFn: func(uuid.UUID, int64) (*UserServiceDataResult, error) {
			return &UserServiceDataResult{}, nil
		}}
		r := withTenantAndUser(withChiParam(httptest.NewRequest(http.MethodPost, "/", nil), "user_uuid", testResourceUUID.String()))
		w := httptest.NewRecorder()
		NewUserHandler(svc).VerifyPhone(w, r)
		assert.Equal(t, http.StatusOK, w.Code)
	})
}

// TestUserRoute_NoCompleteAccountEndpoint is the INVERSION of the former
// TestUserHandler_CompleteAccount, which asserted that the REST handler behind
// PATCH /users/{uuid}/complete-account existed and returned 200.
//
// Nothing ever called it: neither SPA references complete-account, and
// PATCH /users/{uuid}/verify-email already marks the account completed as part
// of verifying. An authenticated write endpoint that no client uses is surface
// with no upside, so the route and its handler are gone. The capability itself
// is not lost — the gRPC control plane still exposes CompleteAccount, which is
// why userService.CompleteAccount remains.
func TestUserRoute_NoCompleteAccountEndpoint(t *testing.T) {
	r := chi.NewRouter()
	UserRoute(r, NewUserHandler(&mockUserService{}), nil, nil, nil, nil, nil)

	// Walked rather than requested: the subrouter's auth middleware answers 401
	// before routing, so a request cannot distinguish "gone" from "gated".
	assert.NotContains(t, routePatterns(t, r), "PATCH /users/{user_uuid}/complete-account")
}

// ---------------------------------------------------------------------------
// AssignRoles / RemoveRole
// ---------------------------------------------------------------------------

func TestUserHandler_AssignRoles(t *testing.T) {
	roleID := uuid.New()
	validBody := map[string]any{"role_ids": []string{roleID.String()}}

	t.Run("no tenant returns 401", func(t *testing.T) {
		r := jsonReq(t, http.MethodPost, "/", validBody)
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}).AssignRoles(w, r)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})
	t.Run("invalid UUID returns 400", func(t *testing.T) {
		r := withTenant(withChiParam(jsonReq(t, http.MethodPost, "/", validBody), "user_uuid", "bad"))
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}).AssignRoles(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})
	t.Run("bad JSON returns 400", func(t *testing.T) {
		r := withTenant(withChiParam(badJSONReq(t, http.MethodPost, "/"), "user_uuid", testResourceUUID.String()))
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}).AssignRoles(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})
	t.Run("validation error returns 400", func(t *testing.T) {
		r := withTenant(withChiParam(jsonReq(t, http.MethodPost, "/", map[string]any{"role_ids": []string{}}), "user_uuid", testResourceUUID.String()))
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}).AssignRoles(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})
	t.Run("service error returns 500", func(t *testing.T) {
		svc := &mockUserService{assignUserRolesFn: func(uuid.UUID, []uuid.UUID, int64) (*UserServiceDataResult, error) {
			return nil, errors.New("assign error")
		}}
		r := withTenantAndUser(withChiParam(jsonReq(t, http.MethodPost, "/", validBody), "user_uuid", testResourceUUID.String()))
		w := httptest.NewRecorder()
		NewUserHandler(svc).AssignRoles(w, r)
		assert.Equal(t, http.StatusInternalServerError, w.Code)
	})
	// The actor is who the grant is attributed to and whose permissions bound
	// what may be granted, so an unidentifiable caller must be refused outright.
	t.Run("no authenticated actor returns 401", func(t *testing.T) {
		r := withTenant(withChiParam(jsonReq(t, http.MethodPost, "/", validBody), "user_uuid", testResourceUUID.String()))
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}).AssignRoles(w, r)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})
	t.Run("success returns 200", func(t *testing.T) {
		svc := &mockUserService{assignUserRolesFn: func(uuid.UUID, []uuid.UUID, int64) (*UserServiceDataResult, error) {
			return &UserServiceDataResult{}, nil
		}}
		r := withTenantAndUser(withChiParam(jsonReq(t, http.MethodPost, "/", validBody), "user_uuid", testResourceUUID.String()))
		w := httptest.NewRecorder()
		NewUserHandler(svc).AssignRoles(w, r)
		assert.Equal(t, http.StatusOK, w.Code)
	})
}

func TestUserHandler_RemoveRole(t *testing.T) {
	roleID := uuid.New()

	t.Run("no tenant returns 401", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodDelete, "/", nil)
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}).RemoveRole(w, r)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})
	t.Run("invalid user UUID returns 400", func(t *testing.T) {
		r := withTenant(withChiParam(httptest.NewRequest(http.MethodDelete, "/", nil), "user_uuid", "bad"))
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}).RemoveRole(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})
	t.Run("invalid role UUID returns 400", func(t *testing.T) {
		r := withTenant(withChiParam(withChiParam(httptest.NewRequest(http.MethodDelete, "/", nil), "user_uuid", testResourceUUID.String()), "role_uuid", "bad"))
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}).RemoveRole(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})
	t.Run("service error returns 500", func(t *testing.T) {
		svc := &mockUserService{removeUserRoleFn: func(uuid.UUID, uuid.UUID, int64) (*UserServiceDataResult, error) {
			return nil, errors.New("remove error")
		}}
		r := withTenantAndUser(withChiParam(withChiParam(httptest.NewRequest(http.MethodDelete, "/", nil), "user_uuid", testResourceUUID.String()), "role_uuid", roleID.String()))
		w := httptest.NewRecorder()
		NewUserHandler(svc).RemoveRole(w, r)
		assert.Equal(t, http.StatusInternalServerError, w.Code)
	})
	t.Run("success returns 200", func(t *testing.T) {
		svc := &mockUserService{removeUserRoleFn: func(uuid.UUID, uuid.UUID, int64) (*UserServiceDataResult, error) {
			return &UserServiceDataResult{}, nil
		}}
		r := withTenantAndUser(withChiParam(withChiParam(httptest.NewRequest(http.MethodDelete, "/", nil), "user_uuid", testResourceUUID.String()), "role_uuid", roleID.String()))
		w := httptest.NewRecorder()
		NewUserHandler(svc).RemoveRole(w, r)
		assert.Equal(t, http.StatusOK, w.Code)
	})
}

// ---------------------------------------------------------------------------
// GetUserRoles – covers containsIgnoreCase, sortRoles, pagination branches
// ---------------------------------------------------------------------------

// twoRoles returns two roles for sort comparator coverage (need ≥ 2 elements).
func twoRoles() []RoleServiceDataResult {
	return []RoleServiceDataResult{
		{Name: "admin-role", Description: "Admin description", Status: "active"},
		{Name: "member-role", Description: "Member description", Status: "inactive"},
	}
}

func userRolesReq(t *testing.T, extraQuery string, userUUID uuid.UUID) *http.Request {
	t.Helper()
	url := "/?page=1&limit=10" + extraQuery
	r := withTenant(withChiParam(httptest.NewRequest(http.MethodGet, url, nil), "user_uuid", userUUID.String()))
	return r
}

func userRolesSvc(roles []RoleServiceDataResult) *mockUserService {
	return &mockUserService{
		getUserRolesFn: func(uuid.UUID, int64, GetUserRolesFilter) ([]RoleServiceDataResult, int64, error) {
			return roles, int64(len(roles)), nil
		},
	}
}

func TestUserHandler_GetUserRoles(t *testing.T) {
	t.Run("invalid UUID returns 400", func(t *testing.T) {
		r := withTenant(withChiParam(httptest.NewRequest(http.MethodGet, "/?page=1&limit=10", nil), "user_uuid", "bad"))
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}).GetUserRoles(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("validation error returns 400", func(t *testing.T) {
		r := withTenant(withChiParam(httptest.NewRequest(http.MethodGet, "/?page=1&limit=10&sort_order=bad", nil), "user_uuid", testResourceUUID.String()))
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}).GetUserRoles(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("no tenant returns 401", func(t *testing.T) {
		r := withChiParam(httptest.NewRequest(http.MethodGet, "/?page=1&limit=10", nil), "user_uuid", testResourceUUID.String())
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}).GetUserRoles(w, r)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("user not found returns 404", func(t *testing.T) {
		svc := &mockUserService{
			getUserRolesFn: func(uuid.UUID, int64, GetUserRolesFilter) ([]RoleServiceDataResult, int64, error) {
				return nil, 0, errNotFound
			},
		}
		w := httptest.NewRecorder()
		NewUserHandler(svc).GetUserRoles(w, userRolesReq(t, "", testResourceUUID))
		assert.Equal(t, http.StatusNotFound, w.Code)
	})

	t.Run("GetUserRoles error returns 500", func(t *testing.T) {
		svc := &mockUserService{
			getUserRolesFn: func(uuid.UUID, int64, GetUserRolesFilter) ([]RoleServiceDataResult, int64, error) {
				return nil, 0, errors.New("db error")
			},
		}
		w := httptest.NewRecorder()
		NewUserHandler(svc).GetUserRoles(w, userRolesReq(t, "", testResourceUUID))
		assert.Equal(t, http.StatusInternalServerError, w.Code)
	})

	t.Run("success with filters covers containsIgnoreCase and pagination end>len branch", func(t *testing.T) {
		// name+description+status filters; one role matches, one doesn't
		w := httptest.NewRecorder()
		NewUserHandler(userRolesSvc(twoRoles())).GetUserRoles(w,
			userRolesReq(t, "&name=admin&description=admin&status=active&sort_by=name&sort_order=asc", testResourceUUID))
		assert.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("sort_by=description covers description case", func(t *testing.T) {
		w := httptest.NewRecorder()
		NewUserHandler(userRolesSvc(twoRoles())).GetUserRoles(w, userRolesReq(t, "&sort_by=description", testResourceUUID))
		assert.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("sort_by=status covers status case", func(t *testing.T) {
		w := httptest.NewRecorder()
		NewUserHandler(userRolesSvc(twoRoles())).GetUserRoles(w, userRolesReq(t, "&sort_by=status", testResourceUUID))
		assert.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("sort_by=created_at covers created_at case", func(t *testing.T) {
		w := httptest.NewRecorder()
		NewUserHandler(userRolesSvc(twoRoles())).GetUserRoles(w, userRolesReq(t, "&sort_by=created_at", testResourceUUID))
		assert.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("sort_by=updated_at covers updated_at case", func(t *testing.T) {
		w := httptest.NewRecorder()
		NewUserHandler(userRolesSvc(twoRoles())).GetUserRoles(w, userRolesReq(t, "&sort_by=updated_at", testResourceUUID))
		assert.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("description-only filter hits description continue branch", func(t *testing.T) {
		// "member-role" has Description "Member description" which does NOT contain "Admin",
		// so it hits the continue at line 644; "admin-role" passes and is included.
		w := httptest.NewRecorder()
		NewUserHandler(userRolesSvc(twoRoles())).GetUserRoles(w,
			userRolesReq(t, "&description=Admin", testResourceUUID))
		assert.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("status-only filter hits status continue branch", func(t *testing.T) {
		// "member-role" has Status "inactive" which != "active", so it hits the continue
		// at line 648; "admin-role" passes and is included.
		w := httptest.NewRecorder()
		NewUserHandler(userRolesSvc(twoRoles())).GetUserRoles(w,
			userRolesReq(t, "&status=active", testResourceUUID))
		assert.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("sort_by=name with two roles covers name sort comparator", func(t *testing.T) {
		// No filter so both roles remain; sort.Slice calls comparator on 2 elements → covers line 833.
		w := httptest.NewRecorder()
		NewUserHandler(userRolesSvc(twoRoles())).GetUserRoles(w,
			userRolesReq(t, "&sort_by=name&sort_order=asc", testResourceUUID))
		assert.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("sort_by=other+desc covers default case and desc branch", func(t *testing.T) {
		w := httptest.NewRecorder()
		NewUserHandler(userRolesSvc(twoRoles())).GetUserRoles(w, userRolesReq(t, "&sort_by=other&sort_order=desc", testResourceUUID))
		assert.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("large page covers offset>len branch", func(t *testing.T) {
		w := httptest.NewRecorder()
		r := withTenant(withChiParam(httptest.NewRequest(http.MethodGet, "/?page=1000&limit=10", nil), "user_uuid", testResourceUUID.String()))
		NewUserHandler(userRolesSvc(twoRoles())).GetUserRoles(w, r)
		assert.Equal(t, http.StatusOK, w.Code)
	})
}

// ---------------------------------------------------------------------------
// GetUserIdentities – covers sortIdentities, IdentityProvider != nil branch, pagination
// ---------------------------------------------------------------------------

func twoIdentities(withProvider bool) []UserIdentityServiceDataResult {
	first := UserIdentityServiceDataResult{Provider: "google", Sub: "sub-1"}
	if withProvider {
		idpUUID := uuid.New()
		first.IdentityProviderUUID = &idpUUID
		first.IdentityProviderName = "Google Workspace"
	}
	return []UserIdentityServiceDataResult{
		first,
		{Provider: "github", Sub: "sub-2"},
	}
}

func userIdentitiesReq(t *testing.T, extraQuery string, userUUID uuid.UUID) *http.Request {
	t.Helper()
	url := "/?page=1&limit=10" + extraQuery
	r := withTenant(withChiParam(httptest.NewRequest(http.MethodGet, url, nil), "user_uuid", userUUID.String()))
	return r
}

func userIdentitiesSvc(identities []UserIdentityServiceDataResult) *mockUserService {
	return &mockUserService{
		getUserIdentitiesFn: func(uuid.UUID, int64, GetUserIdentitiesFilter) ([]UserIdentityServiceDataResult, int64, error) {
			return identities, int64(len(identities)), nil
		},
	}
}

func TestUserHandler_GetUserIdentities(t *testing.T) {
	t.Run("invalid UUID returns 400", func(t *testing.T) {
		r := withTenant(withChiParam(httptest.NewRequest(http.MethodGet, "/?page=1&limit=10", nil), "user_uuid", "bad"))
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}).GetUserIdentities(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("validation error returns 400", func(t *testing.T) {
		r := withTenant(withChiParam(httptest.NewRequest(http.MethodGet, "/?page=1&limit=10&sort_order=bad", nil), "user_uuid", testResourceUUID.String()))
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}).GetUserIdentities(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("no tenant returns 401", func(t *testing.T) {
		r := withChiParam(httptest.NewRequest(http.MethodGet, "/?page=1&limit=10", nil), "user_uuid", testResourceUUID.String())
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}).GetUserIdentities(w, r)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("user not found returns 404", func(t *testing.T) {
		svc := &mockUserService{
			getUserIdentitiesFn: func(uuid.UUID, int64, GetUserIdentitiesFilter) ([]UserIdentityServiceDataResult, int64, error) {
				return nil, 0, errNotFound
			},
		}
		w := httptest.NewRecorder()
		NewUserHandler(svc).GetUserIdentities(w, userIdentitiesReq(t, "", testResourceUUID))
		assert.Equal(t, http.StatusNotFound, w.Code)
	})

	t.Run("GetUserIdentities error returns 500", func(t *testing.T) {
		svc := &mockUserService{
			getUserIdentitiesFn: func(uuid.UUID, int64, GetUserIdentitiesFilter) ([]UserIdentityServiceDataResult, int64, error) {
				return nil, 0, errors.New("db error")
			},
		}
		w := httptest.NewRecorder()
		NewUserHandler(svc).GetUserIdentities(w, userIdentitiesReq(t, "", testResourceUUID))
		assert.Equal(t, http.StatusInternalServerError, w.Code)
	})

	t.Run("success with Client!=nil covers Client branch", func(t *testing.T) {
		w := httptest.NewRecorder()
		NewUserHandler(userIdentitiesSvc(twoIdentities(true))).GetUserIdentities(w,
			userIdentitiesReq(t, "&provider=google", testResourceUUID))
		assert.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("sort_by=provider with two identities covers provider sort comparator", func(t *testing.T) {
		// No provider filter so both identities remain; sort.Slice calls comparator → covers line 858.
		w := httptest.NewRecorder()
		NewUserHandler(userIdentitiesSvc(twoIdentities(false))).GetUserIdentities(w,
			userIdentitiesReq(t, "&sort_by=provider&sort_order=asc", testResourceUUID))
		assert.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("sort_by=sub covers sub case", func(t *testing.T) {
		w := httptest.NewRecorder()
		NewUserHandler(userIdentitiesSvc(twoIdentities(false))).GetUserIdentities(w,
			userIdentitiesReq(t, "&sort_by=sub", testResourceUUID))
		assert.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("sort_by=created_at covers created_at case", func(t *testing.T) {
		w := httptest.NewRecorder()
		NewUserHandler(userIdentitiesSvc(twoIdentities(false))).GetUserIdentities(w,
			userIdentitiesReq(t, "&sort_by=created_at", testResourceUUID))
		assert.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("sort_by=updated_at covers updated_at case", func(t *testing.T) {
		w := httptest.NewRecorder()
		NewUserHandler(userIdentitiesSvc(twoIdentities(false))).GetUserIdentities(w,
			userIdentitiesReq(t, "&sort_by=updated_at", testResourceUUID))
		assert.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("sort_by=other+desc covers default case and desc branch", func(t *testing.T) {
		w := httptest.NewRecorder()
		NewUserHandler(userIdentitiesSvc(twoIdentities(false))).GetUserIdentities(w,
			userIdentitiesReq(t, "&sort_by=other&sort_order=desc", testResourceUUID))
		assert.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("large page covers offset>len branch", func(t *testing.T) {
		w := httptest.NewRecorder()
		r := withTenant(withChiParam(httptest.NewRequest(http.MethodGet, "/?page=1000&limit=10", nil), "user_uuid", testResourceUUID.String()))
		NewUserHandler(userIdentitiesSvc(twoIdentities(false))).GetUserIdentities(w, r)
		assert.Equal(t, http.StatusOK, w.Code)
	})
}

// ---------------------------------------------------------------------------
// UnlinkUserIdentity (DELETE /users/{user_uuid}/identities/{identity_uuid})
// ---------------------------------------------------------------------------

func unlinkIdentityReq(userUUID, identityUUID string) *http.Request {
	r := httptest.NewRequest(http.MethodDelete, "/", nil)
	r = withChiParam(r, "user_uuid", userUUID)
	r = withChiParam(r, "identity_uuid", identityUUID)
	return r
}

func TestUserHandler_UnlinkUserIdentity(t *testing.T) {
	identityUUID := uuid.New()

	// 1. Authentication — no user in context.
	t.Run("no user returns 401", func(t *testing.T) {
		r := withTenant(unlinkIdentityReq(testResourceUUID.String(), identityUUID.String()))
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}, &mockIdentityUnlinker{}).UnlinkUserIdentity(w, r)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	// 1b. Tenant scope — internal surface requires a tenant.
	t.Run("no tenant returns 401", func(t *testing.T) {
		r := withUserNoTenant(unlinkIdentityReq(testResourceUUID.String(), identityUUID.String()))
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}, &mockIdentityUnlinker{}).UnlinkUserIdentity(w, r)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	// 3. URL parameter validation.
	t.Run("invalid user UUID returns 400", func(t *testing.T) {
		r := withTenantAndActor(unlinkIdentityReq("bad", identityUUID.String()), 42)
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}, &mockIdentityUnlinker{}).UnlinkUserIdentity(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("invalid identity UUID returns 400", func(t *testing.T) {
		r := withTenantAndActor(unlinkIdentityReq(testResourceUUID.String(), "bad"), 42)
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}, &mockIdentityUnlinker{}).UnlinkUserIdentity(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	// 6. Dependency availability — unlinker not wired.
	t.Run("nil unlinker returns 500", func(t *testing.T) {
		r := withTenantAndActor(unlinkIdentityReq(testResourceUUID.String(), identityUUID.String()), 42)
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}).UnlinkUserIdentity(w, r)
		assert.Equal(t, http.StatusInternalServerError, w.Code)
	})

	// 7. Business rule (IDP-005): no unlinking an identity of a user the actor
	// may not manage; nothing is unlinked.
	t.Run("more privileged target returns 403", func(t *testing.T) {
		unlinked := false
		unlinker := &mockIdentityUnlinker{
			adminUnlinkIdentityFn: func(context.Context, int64, int64, uuid.UUID, string) error { unlinked = true; return nil },
		}
		svc := &mockUserService{assertCanManageFn: func(uuid.UUID, int64, uuid.UUID) error {
			return errForbidden
		}}
		r := withTenantAndActor(unlinkIdentityReq(testResourceUUID.String(), identityUUID.String()), 42)
		w := httptest.NewRecorder()
		NewUserHandler(svc, unlinker).UnlinkUserIdentity(w, r)
		assert.Equal(t, http.StatusForbidden, w.Code)
		assert.False(t, unlinked)

		// The same guard fronts admin session revocation.
		w = httptest.NewRecorder()
		NewUserHandler(svc).RevokeAllUserSessions(w, withChiParam(withTenantAndActor(httptest.NewRequest(http.MethodDelete, "/", nil), 42), "user_uuid", testResourceUUID.String()))
		assert.Equal(t, http.StatusForbidden, w.Code)
	})

	// 8. Service error mapping.
	t.Run("service not-found returns 404", func(t *testing.T) {
		unlinker := &mockIdentityUnlinker{
			adminUnlinkIdentityFn: func(context.Context, int64, int64, uuid.UUID, string) error { return errNotFound },
		}
		r := withTenantAndActor(unlinkIdentityReq(testResourceUUID.String(), identityUUID.String()), 42)
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}, unlinker).UnlinkUserIdentity(w, r)
		assert.Equal(t, http.StatusNotFound, w.Code)
	})

	t.Run("built-in rejection returns 400", func(t *testing.T) {
		unlinker := &mockIdentityUnlinker{
			adminUnlinkIdentityFn: func(context.Context, int64, int64, uuid.UUID, string) error { return errValidation },
		}
		r := withTenantAndActor(unlinkIdentityReq(testResourceUUID.String(), identityUUID.String()), 42)
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}, unlinker).UnlinkUserIdentity(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("service error returns 500", func(t *testing.T) {
		unlinker := &mockIdentityUnlinker{
			adminUnlinkIdentityFn: func(context.Context, int64, int64, uuid.UUID, string) error {
				return errors.New("db error")
			},
		}
		r := withTenantAndActor(unlinkIdentityReq(testResourceUUID.String(), identityUUID.String()), 42)
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}, unlinker).UnlinkUserIdentity(w, r)
		assert.Equal(t, http.StatusInternalServerError, w.Code)
	})

	// 9. Success — status + arguments passed through.
	t.Run("success returns 200 with admin actor and tenant scope", func(t *testing.T) {
		var gotTenantID, gotActorID int64
		var gotUserUUID uuid.UUID
		var gotIdentityUUID string
		unlinker := &mockIdentityUnlinker{
			adminUnlinkIdentityFn: func(_ context.Context, tenantID, actorUserID int64, userUUID uuid.UUID, identUUID string) error {
				gotTenantID = tenantID
				gotActorID = actorUserID
				gotUserUUID = userUUID
				gotIdentityUUID = identUUID
				return nil
			},
		}
		r := withTenantAndActor(unlinkIdentityReq(testResourceUUID.String(), identityUUID.String()), 42)
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}, unlinker).UnlinkUserIdentity(w, r)

		assert.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, tenantID, gotTenantID)
		assert.Equal(t, int64(42), gotActorID)
		assert.Equal(t, testResourceUUID, gotUserUUID)
		assert.Equal(t, identityUUID.String(), gotIdentityUUID)
	})
}

func TestUserHandler_ForcePasswordChange(t *testing.T) {
	t.Run("no tenant returns 401", func(t *testing.T) {
		r := withChiParam(httptest.NewRequest(http.MethodPut, "/", nil), "user_uuid", testResourceUUID.String())
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}).ForcePasswordChange(w, r)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("invalid UUID returns 400", func(t *testing.T) {
		r := withTenant(withChiParam(httptest.NewRequest(http.MethodPut, "/", nil), "user_uuid", "bad"))
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}).ForcePasswordChange(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("service error returns 500", func(t *testing.T) {
		svc := &mockUserService{
			forcePasswordChangeFn: func(uuid.UUID, bool) error { return errors.New("db error") },
		}
		r := withTenantAndUser(withChiParam(httptest.NewRequest(http.MethodPut, "/", nil), "user_uuid", testResourceUUID.String()))
		w := httptest.NewRecorder()
		NewUserHandler(svc).ForcePasswordChange(w, r)
		assert.Equal(t, http.StatusInternalServerError, w.Code)
	})

	t.Run("no acting user returns 401", func(t *testing.T) {
		r := withTenant(withChiParam(httptest.NewRequest(http.MethodPut, "/", nil), "user_uuid", testResourceUUID.String()))
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}).ForcePasswordChange(w, r)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("success returns 200", func(t *testing.T) {
		r := withTenantAndUser(withChiParam(httptest.NewRequest(http.MethodPut, "/", nil), "user_uuid", testResourceUUID.String()))
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}).ForcePasswordChange(w, r)
		assert.Equal(t, http.StatusOK, w.Code)
	})
}

func TestUserHandler_GetUserMFA(t *testing.T) {
	t.Run("invalid UUID returns 400", func(t *testing.T) {
		r := withTenant(withChiParam(httptest.NewRequest(http.MethodGet, "/", nil), "user_uuid", "bad"))
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}).GetUserMFA(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("no tenant returns 401", func(t *testing.T) {
		r := withChiParam(httptest.NewRequest(http.MethodGet, "/", nil), "user_uuid", testResourceUUID.String())
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}).GetUserMFA(w, r)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("not found returns 404", func(t *testing.T) {
		svc := &mockUserService{
			getUserMFAFn: func(uuid.UUID, int64) (*UserMFAResponseDTO, error) {
				return nil, errNotFound
			},
		}
		r := withTenant(withChiParam(httptest.NewRequest(http.MethodGet, "/", nil), "user_uuid", testResourceUUID.String()))
		w := httptest.NewRecorder()
		NewUserHandler(svc).GetUserMFA(w, r)
		assert.Equal(t, http.StatusNotFound, w.Code)
	})

	t.Run("service error returns 500", func(t *testing.T) {
		svc := &mockUserService{
			getUserMFAFn: func(uuid.UUID, int64) (*UserMFAResponseDTO, error) {
				return nil, errors.New("db error")
			},
		}
		r := withTenant(withChiParam(httptest.NewRequest(http.MethodGet, "/", nil), "user_uuid", testResourceUUID.String()))
		w := httptest.NewRecorder()
		NewUserHandler(svc).GetUserMFA(w, r)
		assert.Equal(t, http.StatusInternalServerError, w.Code)
	})

	t.Run("success returns 200 with MFA data", func(t *testing.T) {
		mfaEnabledAt := "2025-01-01T00:00:00Z"
		svc := &mockUserService{
			getUserMFAFn: func(uuid.UUID, int64) (*UserMFAResponseDTO, error) {
				return &UserMFAResponseDTO{
					IsTOTPEnabled:      true,
					IsWebAuthnEnabled:  false,
					IsSMSEnabled:       true,
					BackupCodesCount:   5,
					FirstMFAEnrolledAt: &mfaEnabledAt,
					WebAuthnKeys:       []UserMFAWebAuthnKeyDTO{},
				}, nil
			},
		}
		r := withTenant(withChiParam(httptest.NewRequest(http.MethodGet, "/", nil), "user_uuid", testResourceUUID.String()))
		w := httptest.NewRecorder()
		NewUserHandler(svc).GetUserMFA(w, r)
		assert.Equal(t, http.StatusOK, w.Code)
	})
}

func TestUserHandler_SetUserPassword(t *testing.T) {
	body := map[string]any{"password": adminSetPlaintext}

	t.Run("no tenant returns 401", func(t *testing.T) {
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}).SetUserPassword(w, jsonReq(t, http.MethodPut, "/", body))
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("no acting user returns 401", func(t *testing.T) {
		r := withTenant(withChiParam(jsonReq(t, http.MethodPut, "/", body), "user_uuid", testResourceUUID.String()))
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}).SetUserPassword(w, r)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("invalid UUID returns 400", func(t *testing.T) {
		r := withTenantAndActor(withChiParam(jsonReq(t, http.MethodPut, "/", body), "user_uuid", "bad"), 7)
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}).SetUserPassword(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("missing password returns 400", func(t *testing.T) {
		r := withTenantAndActor(withChiParam(jsonReq(t, http.MethodPut, "/", map[string]any{}), "user_uuid", testResourceUUID.String()), 7)
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}).SetUserPassword(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("a policy rejection surfaces as 400, not 500", func(t *testing.T) {
		svc := &mockUserService{setPasswordFn: func(uuid.UUID, int64, string, bool, uuid.UUID) error {
			return apperror.NewValidation("password was used recently and cannot be reused")
		}}
		r := withTenantAndActor(withChiParam(jsonReq(t, http.MethodPut, "/", body), "user_uuid", testResourceUUID.String()), 7)
		w := httptest.NewRecorder()
		NewUserHandler(svc).SetUserPassword(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("service error returns 500", func(t *testing.T) {
		svc := &mockUserService{setPasswordFn: func(uuid.UUID, int64, string, bool, uuid.UUID) error {
			return errors.New("boom")
		}}
		r := withTenantAndActor(withChiParam(jsonReq(t, http.MethodPut, "/", body), "user_uuid", testResourceUUID.String()), 7)
		w := httptest.NewRecorder()
		NewUserHandler(svc).SetUserPassword(w, r)
		assert.Equal(t, http.StatusInternalServerError, w.Code)
	})

	t.Run("success passes the temporary flag through", func(t *testing.T) {
		var gotTemporary bool
		var gotActor uuid.UUID
		svc := &mockUserService{setPasswordFn: func(_ uuid.UUID, _ int64, _ string, temporary bool, actor uuid.UUID) error {
			gotTemporary, gotActor = temporary, actor
			return nil
		}}
		r := withTenantAndActor(withChiParam(
			jsonReq(t, http.MethodPut, "/", map[string]any{"password": adminSetPlaintext, "temporary": true}),
			"user_uuid", testResourceUUID.String()), 7)
		w := httptest.NewRecorder()
		NewUserHandler(svc).SetUserPassword(w, r)
		assert.Equal(t, http.StatusOK, w.Code)
		assert.True(t, gotTemporary)
		// The actor comes from the verified auth context, never the request body.
		assert.Equal(t, testUserUUID, gotActor)
	})

	// The plaintext must never reach the management audit log, which is readable
	// by anyone holding the audit read permission.
	t.Run("the audit trail never records the password", func(t *testing.T) {
		logger := &captureAuditLogger{}
		h := NewUserHandler(&mockUserService{})
		h.SetAuditLogger(logger)
		r := withTenantAndActor(withChiParam(jsonReq(t, http.MethodPut, "/", body), "user_uuid", testResourceUUID.String()), 7)
		h.SetUserPassword(httptest.NewRecorder(), r)
		require.NotEmpty(t, logger.changes)
		assert.NotContains(t, logger.changes[0], adminSetPlaintext)
	})
}

func TestUserHandler_LinkUserIdentity(t *testing.T) {
	idpUUID := uuid.New()
	body := map[string]any{"identity_provider_id": idpUUID.String(), "sub": "google-oauth2|1234"}

	t.Run("no tenant returns 401", func(t *testing.T) {
		r := withUserNoTenant(jsonReq(t, http.MethodPost, "/", body))
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}).LinkUserIdentity(w, r)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("invalid user UUID returns 400", func(t *testing.T) {
		r := withTenantAndActor(withChiParam(jsonReq(t, http.MethodPost, "/", body), "user_uuid", "bad"), 7)
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}).LinkUserIdentity(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("non-UUID provider returns 400", func(t *testing.T) {
		r := withTenantAndActor(withChiParam(
			jsonReq(t, http.MethodPost, "/", map[string]any{"identity_provider_id": "nope", "sub": "s"}),
			"user_uuid", testResourceUUID.String()), 7)
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}).LinkUserIdentity(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("empty sub returns 400", func(t *testing.T) {
		r := withTenantAndActor(withChiParam(
			jsonReq(t, http.MethodPost, "/", map[string]any{"identity_provider_id": idpUUID.String(), "sub": ""}),
			"user_uuid", testResourceUUID.String()), 7)
		w := httptest.NewRecorder()
		NewUserHandler(&mockUserService{}).LinkUserIdentity(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("an already-linked sub surfaces as 409", func(t *testing.T) {
		svc := &mockUserService{adminLinkIdentityFn: func(uuid.UUID, int64, uuid.UUID, string, uuid.UUID) (*UserIdentityServiceDataResult, error) {
			return nil, apperror.NewConflict("this identity is already linked to another user")
		}}
		r := withTenantAndActor(withChiParam(jsonReq(t, http.MethodPost, "/", body), "user_uuid", testResourceUUID.String()), 7)
		w := httptest.NewRecorder()
		NewUserHandler(svc).LinkUserIdentity(w, r)
		assert.Equal(t, http.StatusConflict, w.Code)
	})

	t.Run("success returns 200 with the linked identity", func(t *testing.T) {
		var gotSub string
		var gotProvider uuid.UUID
		svc := &mockUserService{adminLinkIdentityFn: func(_ uuid.UUID, _ int64, providerUUID uuid.UUID, sub string, _ uuid.UUID) (*UserIdentityServiceDataResult, error) {
			gotSub, gotProvider = sub, providerUUID
			return &UserIdentityServiceDataResult{UserIdentityUUID: uuid.New(), Provider: "google", Sub: sub}, nil
		}}
		r := withTenantAndActor(withChiParam(jsonReq(t, http.MethodPost, "/", body), "user_uuid", testResourceUUID.String()), 7)
		w := httptest.NewRecorder()
		NewUserHandler(svc).LinkUserIdentity(w, r)
		assert.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, "google-oauth2|1234", gotSub)
		assert.Equal(t, idpUUID, gotProvider)
	})
}
