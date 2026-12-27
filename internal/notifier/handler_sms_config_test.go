package notifier

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/response/resptest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSMSConfigHandler_Get_NoTenant(t *testing.T) {
	h := NewSMSConfigHandler(&mockSMSConfigService{})
	w := httptest.NewRecorder()
	h.Get(w, httptest.NewRequest(http.MethodGet, "/sms-config", nil))
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestSMSConfigHandler_Get_ServiceError(t *testing.T) {
	svc := &mockSMSConfigService{
		getFn: func(_ int64) (*SMSConfigServiceDataResult, error) { return nil, assert.AnError },
	}
	h := NewSMSConfigHandler(svc)
	w := httptest.NewRecorder()
	h.Get(w, withTenant(httptest.NewRequest(http.MethodGet, "/sms-config", nil)))
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestSMSConfigHandler_Get_NotFound(t *testing.T) {
	svc := &mockSMSConfigService{
		getFn: func(_ int64) (*SMSConfigServiceDataResult, error) { return nil, errNotFound },
	}
	h := NewSMSConfigHandler(svc)
	w := httptest.NewRecorder()
	h.Get(w, withTenant(httptest.NewRequest(http.MethodGet, "/sms-config", nil)))
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestSMSConfigHandler_Get_Success(t *testing.T) {
	svc := &mockSMSConfigService{
		getFn: func(_ int64) (*SMSConfigServiceDataResult, error) {
			return &SMSConfigServiceDataResult{SMSConfigUUID: uuid.New(), Provider: "twilio"}, nil
		},
	}
	h := NewSMSConfigHandler(svc)
	w := httptest.NewRecorder()
	h.Get(w, withTenant(httptest.NewRequest(http.MethodGet, "/sms-config", nil)))
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSMSConfigHandler_Update_NoTenant(t *testing.T) {
	h := NewSMSConfigHandler(&mockSMSConfigService{})
	w := httptest.NewRecorder()
	h.Update(w, httptest.NewRequest(http.MethodPut, "/sms-config", nil))
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestSMSConfigHandler_Update_BadJSON(t *testing.T) {
	h := NewSMSConfigHandler(&mockSMSConfigService{})
	w := httptest.NewRecorder()
	h.Update(w, withTenant(badJSONReq(t, http.MethodPut, "/sms-config")))
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestSMSConfigHandler_Update_ValidationError(t *testing.T) {
	h := NewSMSConfigHandler(&mockSMSConfigService{})
	body := map[string]any{"account_sid": "AC123"}
	w := httptest.NewRecorder()
	h.Update(w, withTenant(jsonReq(t, http.MethodPut, "/sms-config", body)))
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestSMSConfigHandler_Update_ServiceError(t *testing.T) {
	svc := &mockSMSConfigService{
		updateFn: func(_ int64, _ SMSConfigInput) (*SMSConfigServiceDataResult, error) {
			return nil, assert.AnError
		},
	}
	h := NewSMSConfigHandler(svc)
	body := map[string]any{"provider": "twilio", "account_sid": "AC1", "from_number": "+15005550006"}
	w := httptest.NewRecorder()
	h.Update(w, withTenant(jsonReq(t, http.MethodPut, "/sms-config", body)))
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestSMSConfigHandler_Update_Success(t *testing.T) {
	id := uuid.New()
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	svc := &mockSMSConfigService{
		updateFn: func(_ int64, in SMSConfigInput) (*SMSConfigServiceDataResult, error) {
			assert.Equal(t, "twilio", in.Provider)
			assert.Equal(t, "tok-secret", in.AuthToken)
			return &SMSConfigServiceDataResult{SMSConfigUUID: id, Provider: "twilio", AccountSID: "AC1", FromNumber: "+15005550006",
				Status: "active", CreatedAt: at, UpdatedAt: at}, nil
		},
	}
	h := NewSMSConfigHandler(svc)
	body := map[string]any{"provider": "twilio", "auth_token": "tok-secret", "account_sid": "AC1", "from_number": "+15005550006"}
	w := httptest.NewRecorder()
	h.Update(w, withTenant(jsonReq(t, http.MethodPut, "/sms-config", body)))
	// TST-027 case 7: the whole envelope, and the auth token is never echoed.
	// allowed_providers depends on APP_ENV, so it is taken from the response.
	var env struct {
		Data struct {
			AllowedProviders []string `json:"allowed_providers"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	resptest.AssertEnvelope(t, w, http.StatusOK, map[string]any{
		"sms_config_id": id.String(), "provider": "twilio", "account_sid": "AC1", "from_number": "+15005550006",
		"sender_id": "", "region": "", "test_mode": false, "daily_send_limit": 0, "status": "active",
		"allowed_providers": env.Data.AllowedProviders,
		"created_at":        "2026-01-02T03:04:05Z", "updated_at": "2026-01-02T03:04:05Z",
	})
	assert.NotContains(t, w.Body.String(), "tok-secret")
}
