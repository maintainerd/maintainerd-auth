package branding

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/stretchr/testify/assert"
	"gorm.io/datatypes"
)

// TestBrandingHandlers_PassTheCallersTenant (TST-013 case 7): every
// tenant-scoped branding, email-template and SMS-template handler hands the
// service the auth-context tenant. The tenant is deliberately not testTenantID
// so a fixture constant cannot pass.
func TestBrandingHandlers_PassTheCallersTenant(t *testing.T) {
	const callerTenant int64 = 7331
	var got []int64
	spy := func(tid int64) { got = append(got, tid) }
	one := &BrandingServiceDataResult{BrandingUUID: uuid.New()}
	b := NewBrandingHandler(&mockBrandingService{
		listFn: func(tid int64) ([]*BrandingServiceDataResult, error) { spy(tid); return nil, nil },
		createFn: func(tid int64, _, _, _, _ string, _ datatypes.JSON, _, _, _ string) (*BrandingServiceDataResult, error) {
			spy(tid)
			return one, nil
		},
		updateByUUIDFn: func(_ uuid.UUID, tid int64, _, _, _, _ string, _ datatypes.JSON, _, _, _ string) (*BrandingServiceDataResult, error) {
			spy(tid)
			return one, nil
		},
		activateFn: func(_ uuid.UUID, tid int64) (*BrandingServiceDataResult, error) { spy(tid); return one, nil },
		restoreFn:  func(_ uuid.UUID, tid int64) (*BrandingServiceDataResult, error) { spy(tid); return one, nil },
		deleteFn:   func(_ uuid.UUID, tid int64) error { spy(tid); return nil },
	})
	e := NewEmailTemplateHandler(&mockEmailTemplateService{
		getAllFn: func(tid int64, _ *string, _ []string, _, _ *bool, _, _ int, _, _ string) (*EmailTemplateServiceListResult, error) {
			spy(tid)
			return &EmailTemplateServiceListResult{}, nil
		},
		getByUUIDFn: func(_ uuid.UUID, tid int64) (*EmailTemplateServiceDataResult, error) {
			spy(tid)
			return &EmailTemplateServiceDataResult{}, nil
		},
		updateFn: func(_ uuid.UUID, tid int64, _, _ string, _ *string, _ string) (*EmailTemplateServiceDataResult, error) {
			spy(tid)
			return &EmailTemplateServiceDataResult{}, nil
		},
		updateStatusFn: func(_ uuid.UUID, tid int64, _ string) (*EmailTemplateServiceDataResult, error) {
			spy(tid)
			return &EmailTemplateServiceDataResult{}, nil
		},
	})
	s := NewSMSTemplateHandler(&mockSMSTemplateService{
		getAllFn: func(tid int64, _ *string, _ []string, _, _ *bool, _, _ int, _, _ string) (*SMSTemplateServiceListResult, error) {
			spy(tid)
			return &SMSTemplateServiceListResult{}, nil
		},
		getByUUIDFn: func(_ uuid.UUID, tid int64) (*SMSTemplateServiceDataResult, error) {
			spy(tid)
			return &SMSTemplateServiceDataResult{}, nil
		},
		updateFn: func(_ uuid.UUID, tid int64, _ *string, _ string, _ string) (*SMSTemplateServiceDataResult, error) {
			spy(tid)
			return &SMSTemplateServiceDataResult{}, nil
		},
		updateStatusFn: func(_ uuid.UUID, tid int64, _ string) (*SMSTemplateServiceDataResult, error) {
			spy(tid)
			return &SMSTemplateServiceDataResult{}, nil
		},
	})

	id := testResourceUUID.String()
	asCaller := func(r *http.Request) *http.Request {
		for _, p := range []string{"branding_uuid", "email_template_uuid", "sms_template_uuid"} {
			r = withChiParam(r, p, id)
		}
		return middleware.WithAuthContext(r, &authctx.AuthContext{Tenant: &authctx.AuthTenant{TenantID: callerTenant, TenantUUID: uuid.New()}})
	}
	get := func() *http.Request { return asCaller(httptest.NewRequest(http.MethodGet, "/x", nil)) }
	body := func(m map[string]any) *http.Request { return asCaller(jsonReq(t, http.MethodPut, "/x", m)) }
	status := map[string]any{"status": "active"}
	calls := map[string]func(w http.ResponseWriter){
		"branding List":     func(w http.ResponseWriter) { b.List(w, get()) },
		"branding Create":   func(w http.ResponseWriter) { b.Create(w, body(map[string]any{"name": "nn", "company_name": "Acme"})) },
		"branding Update":   func(w http.ResponseWriter) { b.Update(w, body(map[string]any{"name": "nn", "company_name": "Acme"})) },
		"branding Activate": func(w http.ResponseWriter) { b.Activate(w, get()) },
		"branding Restore":  func(w http.ResponseWriter) { b.RestoreSystem(w, get()) },
		"branding Delete":   func(w http.ResponseWriter) { b.Delete(w, get()) },
		"email GetAll":      func(w http.ResponseWriter) { e.GetAll(w, get()) },
		"email Get":         func(w http.ResponseWriter) { e.Get(w, get()) },
		"email Update": func(w http.ResponseWriter) {
			e.Update(w, body(map[string]any{"name": "tmpl1", "subject": "Hello", "body_html": "<p>hi</p>"}))
		},
		"email UpdateStatus": func(w http.ResponseWriter) { e.UpdateStatus(w, body(status)) },
		"sms GetAll":         func(w http.ResponseWriter) { s.GetAll(w, get()) },
		"sms Get":            func(w http.ResponseWriter) { s.Get(w, get()) },
		"sms Update":         func(w http.ResponseWriter) { s.Update(w, body(map[string]any{"name": "upd", "message": "Hi"})) },
		"sms UpdateStatus":   func(w http.ResponseWriter) { s.UpdateStatus(w, body(status)) },
	}
	for name, run := range calls {
		t.Run(name, func(t *testing.T) {
			got = nil
			w := httptest.NewRecorder()
			run(w)
			assert.Less(t, w.Code, 300, w.Body.String())
			assert.Equal(t, []int64{callerTenant}, got, "the service must receive the auth-context tenant exactly once")
		})
	}
}
