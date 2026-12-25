package branding

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"gorm.io/datatypes"
)

func TestBrandingHandler_List_NoTenant(t *testing.T) {
	h := NewBrandingHandler(&mockBrandingService{})
	r := httptest.NewRequest(http.MethodGet, "/branding", nil)
	w := httptest.NewRecorder()
	h.List(w, r)
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestBrandingHandler_List_ServiceError(t *testing.T) {
	svc := &mockBrandingService{
		listFn: func(_ int64) ([]*BrandingServiceDataResult, error) {
			return nil, assert.AnError
		},
	}
	h := NewBrandingHandler(svc)
	r := withTenant(httptest.NewRequest(http.MethodGet, "/branding", nil))
	w := httptest.NewRecorder()
	h.List(w, r)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestBrandingHandler_List_Success(t *testing.T) {
	svc := &mockBrandingService{
		listFn: func(_ int64) ([]*BrandingServiceDataResult, error) {
			return []*BrandingServiceDataResult{{BrandingUUID: uuid.New(), CompanyName: "Acme"}}, nil
		},
	}
	h := NewBrandingHandler(svc)
	r := withTenant(httptest.NewRequest(http.MethodGet, "/branding", nil))
	w := httptest.NewRecorder()
	h.List(w, r)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestBrandingHandler_Create_Layout(t *testing.T) {
	svc := &mockBrandingService{
		createFn: func(_ int64, _ string, _ string, _ string, _ string, metadata datatypes.JSON, _ string, _ string, _ string) (*BrandingServiceDataResult, error) {
			return &BrandingServiceDataResult{
				BrandingUUID:          uuid.New(),
				Layout:                metadataString(metadata, BrandingMetadataLayout),
				LogoLabel:             metadataString(metadata, BrandingMetadataLogoLabel),
				ShowLogoLabel:         metadataBool(metadata, BrandingMetadataShowLogoLabel, true),
				LogoDetail:            metadataString(metadata, BrandingMetadataLogoDetail),
				IdentityLogoLabel:     metadataString(metadata, BrandingMetadataIdentityLogoLabel),
				IdentityShowLogoLabel: metadataBool(metadata, BrandingMetadataIdentityShowLogoLabel, true),
			}, nil
		},
	}
	h := NewBrandingHandler(svc)
	r := withTenant(jsonReq(t, http.MethodPost, "/branding", map[string]any{"name": "Acme", "layout": "full_page", "logo_label": "Acme IAM"}))
	w := httptest.NewRecorder()

	h.Create(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"layout":"full_page"`)
	assert.Contains(t, w.Body.String(), `"logo_label":"Acme IAM"`)
	assert.Contains(t, w.Body.String(), `"show_logo_label":true`)
}

func TestBrandingHandler_Create_InvalidLayout(t *testing.T) {
	h := NewBrandingHandler(&mockBrandingService{})
	r := withTenant(jsonReq(t, http.MethodPost, "/branding", map[string]any{"name": "Acme", "layout": "sidebar"}))
	w := httptest.NewRecorder()

	h.Create(w, r)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestBrandingHandler_Update_NoTenant(t *testing.T) {
	h := NewBrandingHandler(&mockBrandingService{})
	r := httptest.NewRequest(http.MethodPut, "/branding", nil)
	w := httptest.NewRecorder()
	h.Update(w, r)
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestBrandingHandler_Update_BadUUID(t *testing.T) {
	h := NewBrandingHandler(&mockBrandingService{})
	r := withChiParam(withTenant(jsonReq(t, http.MethodPut, "/branding/bad", map[string]any{"company_name": "Acme"})), "branding_uuid", "not-a-uuid")
	w := httptest.NewRecorder()
	h.Update(w, r)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestBrandingHandler_Update_BadJSON(t *testing.T) {
	h := NewBrandingHandler(&mockBrandingService{})
	r := withChiParam(withTenant(badJSONReq(t, http.MethodPut, "/branding")), "branding_uuid", uuid.New().String())
	w := httptest.NewRecorder()
	h.Update(w, r)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestBrandingHandler_Update_ValidationError(t *testing.T) {
	h := NewBrandingHandler(&mockBrandingService{})
	body := map[string]any{"company_name": string(make([]byte, 256))}
	r := withChiParam(withTenant(jsonReq(t, http.MethodPut, "/branding", body)), "branding_uuid", uuid.New().String())
	w := httptest.NewRecorder()
	h.Update(w, r)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestBrandingHandler_Update_ServiceError(t *testing.T) {
	svc := &mockBrandingService{
		updateByUUIDFn: func(_ uuid.UUID, _ int64, _ string, _ string, _ string, _ string, _ datatypes.JSON, _ string, _ string, _ string) (*BrandingServiceDataResult, error) {
			return nil, assert.AnError
		},
	}
	h := NewBrandingHandler(svc)
	body := map[string]any{"name": "Acme Theme", "company_name": "Acme"}
	r := withChiParam(withTenant(jsonReq(t, http.MethodPut, "/branding", body)), "branding_uuid", uuid.New().String())
	w := httptest.NewRecorder()
	h.Update(w, r)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestBrandingHandler_Update_Success(t *testing.T) {
	svc := &mockBrandingService{
		updateByUUIDFn: func(_ uuid.UUID, _ int64, _ string, _ string, _ string, _ string, metadata datatypes.JSON, _ string, _ string, _ string) (*BrandingServiceDataResult, error) {
			return &BrandingServiceDataResult{
				BrandingUUID:          uuid.New(),
				CompanyName:           "Acme",
				Layout:                metadataString(metadata, BrandingMetadataLayout),
				LogoLabel:             metadataString(metadata, BrandingMetadataLogoLabel),
				ShowLogoLabel:         metadataBool(metadata, BrandingMetadataShowLogoLabel, true),
				LogoDetail:            metadataString(metadata, BrandingMetadataLogoDetail),
				IdentityLogoLabel:     metadataString(metadata, BrandingMetadataIdentityLogoLabel),
				IdentityShowLogoLabel: metadataBool(metadata, BrandingMetadataIdentityShowLogoLabel, true),
			}, nil
		},
	}
	h := NewBrandingHandler(svc)
	body := map[string]any{"name": "Acme Theme", "company_name": "Acme", "layout": "split", "logo_label": "Acme Console", "show_logo_label": false, "identity_logo_label": "Acme Public", "identity_show_logo_label": true, "logo_detail": "Console detail"}
	r := withChiParam(withTenant(jsonReq(t, http.MethodPut, "/branding", body)), "branding_uuid", uuid.New().String())
	w := httptest.NewRecorder()
	h.Update(w, r)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"layout":"split"`)
	assert.Contains(t, w.Body.String(), `"logo_label":"Acme Console"`)
	assert.Contains(t, w.Body.String(), `"show_logo_label":false`)
	assert.Contains(t, w.Body.String(), `"identity_logo_label":"Acme Public"`)
	assert.Contains(t, w.Body.String(), `"identity_show_logo_label":true`)
	assert.Contains(t, w.Body.String(), `"logo_detail":"Console detail"`)
}

func TestBrandingHandler_RestoreSystem_NoTenant(t *testing.T) {
	h := NewBrandingHandler(&mockBrandingService{})
	r := httptest.NewRequest(http.MethodPatch, "/branding/00000000-0000-0000-0000-000000000001/restore", nil)
	w := httptest.NewRecorder()
	h.RestoreSystem(w, r)
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestBrandingHandler_RestoreSystem_BadUUID(t *testing.T) {
	h := NewBrandingHandler(&mockBrandingService{})
	r := withChiParam(withTenant(httptest.NewRequest(http.MethodPatch, "/branding/bad/restore", nil)), "branding_uuid", "not-a-uuid")
	w := httptest.NewRecorder()
	h.RestoreSystem(w, r)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestBrandingHandler_RestoreSystem_ServiceError(t *testing.T) {
	svc := &mockBrandingService{
		restoreFn: func(_ uuid.UUID, _ int64) (*BrandingServiceDataResult, error) {
			return nil, assert.AnError
		},
	}
	h := NewBrandingHandler(svc)
	r := withChiParam(withTenant(httptest.NewRequest(http.MethodPatch, "/branding/restore", nil)), "branding_uuid", uuid.New().String())
	w := httptest.NewRecorder()
	h.RestoreSystem(w, r)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestBrandingHandler_RestoreSystem_Success(t *testing.T) {
	brandingID := uuid.New()
	svc := &mockBrandingService{
		restoreFn: func(id uuid.UUID, tenantID int64) (*BrandingServiceDataResult, error) {
			assert.Equal(t, brandingID, id)
			assert.Equal(t, testTenantID, tenantID)
			return &BrandingServiceDataResult{BrandingUUID: id, Name: "default", IsSystem: true, Layout: "centered"}, nil
		},
	}
	h := NewBrandingHandler(svc)
	r := withChiParam(withTenant(httptest.NewRequest(http.MethodPatch, "/branding/restore", nil)), "branding_uuid", brandingID.String())
	w := httptest.NewRecorder()
	h.RestoreSystem(w, r)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"name":"default"`)
	assert.Contains(t, w.Body.String(), `"is_system":true`)
}

// TestMergeBrandingPreferences_NullMetadataIsAnObject: a request whose metadata
// is JSON null used to decode into a nil map and panic on the first write; it
// now yields an object, as chk_branding_metadata_object requires (DAT-016).
func TestMergeBrandingPreferences_NullMetadataIsAnObject(t *testing.T) {
	for _, raw := range []string{`null`, `[]`, ``} {
		out := mergeBrandingPreferences(datatypes.JSON(raw), BrandingUpdateRequestDTO{})
		assert.Equal(t, byte('{'), out[0], raw)
	}
}
