package notifier

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/stretchr/testify/assert"
)

// TestConfigHandlers_PassTheCallersTenant (TST-013 case 7): the email and SMS
// configuration handlers read and write the auth-context tenant's config. The
// tenant is deliberately not testTenantID so a fixture constant cannot pass.
func TestConfigHandlers_PassTheCallersTenant(t *testing.T) {
	const callerTenant int64 = 7331
	var got []int64
	spy := func(tid int64) { got = append(got, tid) }
	email := NewEmailConfigHandler(&mockEmailConfigService{
		getFn: func(tid int64) (*EmailConfigServiceDataResult, error) {
			spy(tid)
			return &EmailConfigServiceDataResult{}, nil
		},
		getStatusFn: func(tid int64) (*ConfigStatusResult, error) { spy(tid); return &ConfigStatusResult{}, nil },
		updateFn: func(tid int64, _, _ string, _ int, _, _, _, _, _, _, _ string, _ *bool) (*EmailConfigServiceDataResult, error) {
			spy(tid)
			return &EmailConfigServiceDataResult{EmailConfigUUID: uuid.New()}, nil
		},
	})
	sms := NewSMSConfigHandler(&mockSMSConfigService{
		getFn: func(tid int64) (*SMSConfigServiceDataResult, error) {
			spy(tid)
			return &SMSConfigServiceDataResult{}, nil
		},
		getStatusFn: func(tid int64) (*ConfigStatusResult, error) { spy(tid); return &ConfigStatusResult{}, nil },
		updateFn: func(tid int64, _ SMSConfigInput) (*SMSConfigServiceDataResult, error) {
			spy(tid)
			return &SMSConfigServiceDataResult{SMSConfigUUID: uuid.New()}, nil
		},
	})
	asCaller := func(r *http.Request) *http.Request {
		return middleware.WithAuthContext(r, &authctx.AuthContext{Tenant: &authctx.AuthTenant{TenantID: callerTenant, TenantUUID: uuid.New()}})
	}
	get := func() *http.Request { return asCaller(httptest.NewRequest(http.MethodGet, "/x?tenant_id=99", nil)) }
	calls := map[string]func(w http.ResponseWriter){
		"email Get":    func(w http.ResponseWriter) { email.Get(w, get()) },
		"email Status": func(w http.ResponseWriter) { email.Status(w, get()) },
		"email Update": func(w http.ResponseWriter) {
			email.Update(w, asCaller(jsonReq(t, http.MethodPut, "/x", map[string]any{"provider": "smtp", "from_address": "noreply@example.com"})))
		},
		"sms Get":    func(w http.ResponseWriter) { sms.Get(w, get()) },
		"sms Status": func(w http.ResponseWriter) { sms.Status(w, get()) },
		"sms Update": func(w http.ResponseWriter) {
			sms.Update(w, asCaller(jsonReq(t, http.MethodPut, "/x", map[string]any{"provider": "twilio", "account_sid": "AC1", "from_number": "+15551234567"})))
		},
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
