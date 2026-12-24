package idp

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
)

func TestIdentityProviderHandler_Get(t *testing.T) {
	t.Run("no tenant returns 401", func(t *testing.T) {
		r := jsonReq(t, http.MethodGet, "/idps", nil)
		w := httptest.NewRecorder()
		NewIdentityProviderHandler(&mockIdentityProviderService{}).Get(w, r)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("validation error returns 400", func(t *testing.T) {
		// invalid sort_order triggers IdentityProviderFilterDTO.Validate failure
		r := withTenant(jsonReq(t, http.MethodGet, "/idps?sort_order=invalid", nil))
		w := httptest.NewRecorder()
		NewIdentityProviderHandler(&mockIdentityProviderService{}).Get(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("with filters and rows", func(t *testing.T) {
		// Covers is_default/is_system bool parse, status/provider array branches,
		// loop body (rows[i] = toIdpListResponseDTO), and toIdpListResponseDTO itself.
		svc := &mockIdentityProviderService{
			getFn: func(f IdentityProviderServiceGetFilter) (*IdentityProviderServiceGetResult, error) {
				return &IdentityProviderServiceGetResult{
					Data: []IdentityProviderServiceDataResult{{Name: "idp1"}},
				}, nil
			},
		}
		r := withTenant(jsonReq(t, http.MethodGet,
			"/idps?page=1&limit=10&is_default=true&is_system=false&status=active&provider=google", nil))
		w := httptest.NewRecorder()
		NewIdentityProviderHandler(svc).Get(w, r)
		assert.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("success", func(t *testing.T) {
		r := jsonReq(t, http.MethodGet, "/idps?page=1&limit=10", nil)
		r = withTenant(r)
		w := httptest.NewRecorder()
		NewIdentityProviderHandler(&mockIdentityProviderService{}).Get(w, r)
		assert.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("service error returns 500", func(t *testing.T) {
		svc := &mockIdentityProviderService{
			getFn: func(f IdentityProviderServiceGetFilter) (*IdentityProviderServiceGetResult, error) {
				return nil, errors.New("db error")
			},
		}
		r := jsonReq(t, http.MethodGet, "/idps?page=1&limit=10", nil)
		r = withTenant(r)
		w := httptest.NewRecorder()
		NewIdentityProviderHandler(svc).Get(w, r)
		assert.Equal(t, http.StatusInternalServerError, w.Code)
	})
}

func TestIdentityProviderHandler_GetByUUID(t *testing.T) {
	idpUUID := uuid.New()

	t.Run("no tenant returns 401", func(t *testing.T) {
		r := withChiParam(jsonReq(t, http.MethodGet, "/", nil), "identity_provider_uuid", idpUUID.String())
		w := httptest.NewRecorder()
		NewIdentityProviderHandler(&mockIdentityProviderService{}).GetByUUID(w, r)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("invalid uuid returns 400", func(t *testing.T) {
		r := jsonReq(t, http.MethodGet, "/", nil)
		r = withTenant(r)
		r = withChiParam(r, "identity_provider_uuid", "bad")
		w := httptest.NewRecorder()
		NewIdentityProviderHandler(&mockIdentityProviderService{}).GetByUUID(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("service error returns 404", func(t *testing.T) {
		svc := &mockIdentityProviderService{
			getByUUIDFn: func(id uuid.UUID, tid int64) (*IdentityProviderServiceDataResult, error) {
				return nil, errNotFound
			},
		}
		r := jsonReq(t, http.MethodGet, "/", nil)
		r = withTenant(r)
		r = withChiParam(r, "identity_provider_uuid", idpUUID.String())
		w := httptest.NewRecorder()
		NewIdentityProviderHandler(svc).GetByUUID(w, r)
		assert.Equal(t, http.StatusNotFound, w.Code)
	})

	t.Run("success", func(t *testing.T) {
		svc := &mockIdentityProviderService{
			getByUUIDFn: func(id uuid.UUID, tid int64) (*IdentityProviderServiceDataResult, error) {
				return &IdentityProviderServiceDataResult{IdentityProviderUUID: id}, nil
			},
		}
		r := jsonReq(t, http.MethodGet, "/", nil)
		r = withTenant(r)
		r = withChiParam(r, "identity_provider_uuid", idpUUID.String())
		w := httptest.NewRecorder()
		NewIdentityProviderHandler(svc).GetByUUID(w, r)
		assert.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("success with tenant covers toIdpDetailResponseDTO tenant branch", func(t *testing.T) {
		svc := &mockIdentityProviderService{
			getByUUIDFn: func(id uuid.UUID, tid int64) (*IdentityProviderServiceDataResult, error) {
				return &IdentityProviderServiceDataResult{
					IdentityProviderUUID: id,
					Tenant: &TenantServiceDataResult{
						TenantUUID: testTenantUUID,
						Name:       "main",
					},
				}, nil
			},
		}
		r := withTenant(withChiParam(jsonReq(t, http.MethodGet, "/", nil), "identity_provider_uuid", idpUUID.String()))
		w := httptest.NewRecorder()
		NewIdentityProviderHandler(svc).GetByUUID(w, r)
		assert.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("success with config covers toIdpDetailResponseDTO config branch", func(t *testing.T) {
		cfg := datatypes.JSON(json.RawMessage(`{}`))
		svc := &mockIdentityProviderService{
			getByUUIDFn: func(id uuid.UUID, tid int64) (*IdentityProviderServiceDataResult, error) {
				return &IdentityProviderServiceDataResult{
					IdentityProviderUUID: id,
					Config:               &cfg,
				}, nil
			},
		}
		r := withTenant(withChiParam(jsonReq(t, http.MethodGet, "/", nil), "identity_provider_uuid", idpUUID.String()))
		w := httptest.NewRecorder()
		NewIdentityProviderHandler(svc).GetByUUID(w, r)
		assert.Equal(t, http.StatusOK, w.Code)
	})
}

func TestIdentityProviderHandler_Create(t *testing.T) {
	validBody := map[string]any{
		"name":          "test-idp",
		"display_name":  "Test Identity Provider",
		"provider":      "maintainerd",
		"provider_type": "system",
		"status":        "active",
		"config":        map[string]any{},
	}

	t.Run("no tenant returns 401", func(t *testing.T) {
		r := jsonReq(t, http.MethodPost, "/idps", validBody)
		w := httptest.NewRecorder()
		NewIdentityProviderHandler(&mockIdentityProviderService{}).Create(w, r)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("no user returns 401", func(t *testing.T) {
		r := withTenant(jsonReq(t, http.MethodPost, "/idps", validBody))
		w := httptest.NewRecorder()
		NewIdentityProviderHandler(&mockIdentityProviderService{}).Create(w, r)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("bad json returns 400", func(t *testing.T) {
		r := withTenantAndUser(badJSONReq(t, http.MethodPost, "/idps"))
		w := httptest.NewRecorder()
		NewIdentityProviderHandler(&mockIdentityProviderService{}).Create(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("validation error returns 400", func(t *testing.T) {
		r := jsonReq(t, http.MethodPost, "/idps", map[string]any{"name": ""})
		r = withTenantAndUser(r)
		w := httptest.NewRecorder()
		NewIdentityProviderHandler(&mockIdentityProviderService{}).Create(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("service error returns 500", func(t *testing.T) {
		svc := &mockIdentityProviderService{
			createFn: func(in IdentityProviderCreateInput) (*IdentityProviderServiceDataResult, error) {
				return nil, errors.New("db error")
			},
		}
		r := jsonReq(t, http.MethodPost, "/idps", validBody)
		r = withTenantAndUser(r)
		w := httptest.NewRecorder()
		NewIdentityProviderHandler(svc).Create(w, r)
		assert.Equal(t, http.StatusInternalServerError, w.Code)
	})

	t.Run("success", func(t *testing.T) {
		svc := &mockIdentityProviderService{
			createFn: func(in IdentityProviderCreateInput) (*IdentityProviderServiceDataResult, error) {
				return &IdentityProviderServiceDataResult{Name: in.Name}, nil
			},
		}
		r := jsonReq(t, http.MethodPost, "/idps", validBody)
		r = withTenantAndUser(r)
		w := httptest.NewRecorder()
		NewIdentityProviderHandler(svc).Create(w, r)
		assert.Equal(t, http.StatusCreated, w.Code)
	})
}

func TestIdentityProviderHandler_Update(t *testing.T) {
	idpUUID := uuid.New()
	validBody := map[string]any{
		"name":          "upd-idp",
		"display_name":  "Updated Provider Name",
		"provider":      "maintainerd",
		"provider_type": "system",
		"status":        "active",
		"config":        map[string]any{},
	}

	t.Run("no tenant returns 401", func(t *testing.T) {
		r := withChiParam(jsonReq(t, http.MethodPut, "/", validBody), "identity_provider_uuid", idpUUID.String())
		w := httptest.NewRecorder()
		NewIdentityProviderHandler(&mockIdentityProviderService{}).Update(w, r)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("no user returns 401", func(t *testing.T) {
		r := withTenant(withChiParam(jsonReq(t, http.MethodPut, "/", validBody), "identity_provider_uuid", idpUUID.String()))
		w := httptest.NewRecorder()
		NewIdentityProviderHandler(&mockIdentityProviderService{}).Update(w, r)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("invalid uuid returns 400", func(t *testing.T) {
		r := jsonReq(t, http.MethodPut, "/", validBody)
		r = withTenantAndUser(r)
		r = withChiParam(r, "identity_provider_uuid", "bad")
		w := httptest.NewRecorder()
		NewIdentityProviderHandler(&mockIdentityProviderService{}).Update(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("bad json returns 400", func(t *testing.T) {
		r := withTenantAndUser(withChiParam(badJSONReq(t, http.MethodPut, "/"), "identity_provider_uuid", idpUUID.String()))
		w := httptest.NewRecorder()
		NewIdentityProviderHandler(&mockIdentityProviderService{}).Update(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("validation error returns 400", func(t *testing.T) {
		r := withTenantAndUser(withChiParam(jsonReq(t, http.MethodPut, "/", map[string]any{}), "identity_provider_uuid", idpUUID.String()))
		w := httptest.NewRecorder()
		NewIdentityProviderHandler(&mockIdentityProviderService{}).Update(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("service error returns 500", func(t *testing.T) {
		svc := &mockIdentityProviderService{
			updateFn: func(in IdentityProviderUpdateInput) (*IdentityProviderServiceDataResult, error) {
				return nil, errors.New("db error")
			},
		}
		r := jsonReq(t, http.MethodPut, "/", validBody)
		r = withTenantAndUser(r)
		r = withChiParam(r, "identity_provider_uuid", idpUUID.String())
		w := httptest.NewRecorder()
		NewIdentityProviderHandler(svc).Update(w, r)
		assert.Equal(t, http.StatusInternalServerError, w.Code)
	})

	t.Run("success", func(t *testing.T) {
		svc := &mockIdentityProviderService{
			updateFn: func(in IdentityProviderUpdateInput) (*IdentityProviderServiceDataResult, error) {
				return &IdentityProviderServiceDataResult{IdentityProviderUUID: in.IdpUUID}, nil
			},
		}
		r := jsonReq(t, http.MethodPut, "/", validBody)
		r = withTenantAndUser(r)
		r = withChiParam(r, "identity_provider_uuid", idpUUID.String())
		w := httptest.NewRecorder()
		NewIdentityProviderHandler(svc).Update(w, r)
		assert.Equal(t, http.StatusOK, w.Code)
	})
}

func TestIdentityProviderHandler_SetStatus(t *testing.T) {
	idpUUID := uuid.New()

	t.Run("no tenant returns 401", func(t *testing.T) {
		r := withChiParam(jsonReq(t, http.MethodPatch, "/", map[string]any{"status": "active"}), "identity_provider_uuid", idpUUID.String())
		w := httptest.NewRecorder()
		NewIdentityProviderHandler(&mockIdentityProviderService{}).SetStatus(w, r)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("no user returns 401", func(t *testing.T) {
		r := withTenant(withChiParam(jsonReq(t, http.MethodPatch, "/", map[string]any{"status": "active"}), "identity_provider_uuid", idpUUID.String()))
		w := httptest.NewRecorder()
		NewIdentityProviderHandler(&mockIdentityProviderService{}).SetStatus(w, r)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("invalid uuid returns 400", func(t *testing.T) {
		r := withTenantAndUser(withChiParam(jsonReq(t, http.MethodPatch, "/", map[string]any{"status": "active"}), "identity_provider_uuid", "bad"))
		w := httptest.NewRecorder()
		NewIdentityProviderHandler(&mockIdentityProviderService{}).SetStatus(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("bad json returns 400", func(t *testing.T) {
		r := withTenantAndUser(withChiParam(badJSONReq(t, http.MethodPatch, "/"), "identity_provider_uuid", idpUUID.String()))
		w := httptest.NewRecorder()
		NewIdentityProviderHandler(&mockIdentityProviderService{}).SetStatus(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("validation error returns 400", func(t *testing.T) {
		r := withTenantAndUser(withChiParam(jsonReq(t, http.MethodPatch, "/", map[string]any{"status": "invalid"}), "identity_provider_uuid", idpUUID.String()))
		w := httptest.NewRecorder()
		NewIdentityProviderHandler(&mockIdentityProviderService{}).SetStatus(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("service error returns 500", func(t *testing.T) {
		svc := &mockIdentityProviderService{
			setStatusByUUIDFn: func(id uuid.UUID, status string, tid int64, actor uuid.UUID) (*IdentityProviderServiceDataResult, error) {
				return nil, errors.New("db error")
			},
		}
		r := withTenantAndUser(withChiParam(jsonReq(t, http.MethodPatch, "/", map[string]any{"status": "active"}), "identity_provider_uuid", idpUUID.String()))
		w := httptest.NewRecorder()
		NewIdentityProviderHandler(svc).SetStatus(w, r)
		assert.Equal(t, http.StatusInternalServerError, w.Code)
	})

	t.Run("success", func(t *testing.T) {
		svc := &mockIdentityProviderService{
			setStatusByUUIDFn: func(id uuid.UUID, status string, tid int64, actor uuid.UUID) (*IdentityProviderServiceDataResult, error) {
				return &IdentityProviderServiceDataResult{IdentityProviderUUID: id}, nil
			},
		}
		r := withTenantAndUser(withChiParam(jsonReq(t, http.MethodPatch, "/", map[string]any{"status": "active"}), "identity_provider_uuid", idpUUID.String()))
		w := httptest.NewRecorder()
		NewIdentityProviderHandler(svc).SetStatus(w, r)
		assert.Equal(t, http.StatusOK, w.Code)
	})
}

func TestIdentityProviderHandler_Delete(t *testing.T) {
	idpUUID := uuid.New()

	t.Run("no tenant returns 401", func(t *testing.T) {
		r := withChiParam(jsonReq(t, http.MethodDelete, "/", nil), "identity_provider_uuid", idpUUID.String())
		w := httptest.NewRecorder()
		NewIdentityProviderHandler(&mockIdentityProviderService{}).Delete(w, r)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("no user returns 401", func(t *testing.T) {
		r := withTenant(withChiParam(jsonReq(t, http.MethodDelete, "/", nil), "identity_provider_uuid", idpUUID.String()))
		w := httptest.NewRecorder()
		NewIdentityProviderHandler(&mockIdentityProviderService{}).Delete(w, r)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("invalid uuid returns 400", func(t *testing.T) {
		r := jsonReq(t, http.MethodDelete, "/", nil)
		r = withTenantAndUser(r)
		r = withChiParam(r, "identity_provider_uuid", "bad")
		w := httptest.NewRecorder()
		NewIdentityProviderHandler(&mockIdentityProviderService{}).Delete(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("service error returns 500", func(t *testing.T) {
		svc := &mockIdentityProviderService{
			deleteByUUIDFn: func(id uuid.UUID, tid int64, actor uuid.UUID) (*IdentityProviderServiceDataResult, error) {
				return nil, errors.New("db error")
			},
		}
		r := withTenantAndUser(withChiParam(httptest.NewRequest(http.MethodDelete, "/", nil), "identity_provider_uuid", idpUUID.String()))
		w := httptest.NewRecorder()
		NewIdentityProviderHandler(svc).Delete(w, r)
		assert.Equal(t, http.StatusInternalServerError, w.Code)
	})

	t.Run("success", func(t *testing.T) {
		svc := &mockIdentityProviderService{
			deleteByUUIDFn: func(id uuid.UUID, tid int64, actor uuid.UUID) (*IdentityProviderServiceDataResult, error) {
				return &IdentityProviderServiceDataResult{IdentityProviderUUID: id}, nil
			},
		}
		r := jsonReq(t, http.MethodDelete, "/", nil)
		r = withTenantAndUser(r)
		r = withChiParam(r, "identity_provider_uuid", idpUUID.String())
		w := httptest.NewRecorder()
		NewIdentityProviderHandler(svc).Delete(w, r)
		assert.Equal(t, http.StatusOK, w.Code)
	})
}

// IDP-042: allow_registration=false is kept; an omitted field defaults to true.
func TestIdentityProviderHandler_Create_AllowRegistration(t *testing.T) {
	cases := map[string]struct {
		extra map[string]any
		want  bool
	}{
		"explicit false": {map[string]any{"allow_registration": false}, false},
		"explicit true":  {map[string]any{"allow_registration": true}, true},
		"omitted":        {nil, true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			body := map[string]any{
				"name": "test-idp", "display_name": "  Test Identity Provider  ", "provider": "maintainerd",
				"provider_type": "system", "status": "active", "config": map[string]any{},
			}
			for k, v := range tc.extra {
				body[k] = v
			}
			var got IdentityProviderCreateInput
			svc := &mockIdentityProviderService{
				createFn: func(in IdentityProviderCreateInput) (*IdentityProviderServiceDataResult, error) {
					got = in
					return &IdentityProviderServiceDataResult{Name: in.Name}, nil
				},
			}
			w := httptest.NewRecorder()
			NewIdentityProviderHandler(svc).Create(w, withTenantAndUser(jsonReq(t, http.MethodPost, "/idps", body)))
			require.Equal(t, http.StatusCreated, w.Code)
			assert.Equal(t, tc.want, got.AllowRegistration)
			assert.Equal(t, "Test Identity Provider", got.DisplayName, "the stored label is trimmed")
		})
	}
}
