package user

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAccountHandler_DeleteAccount_ReportsSchedule(t *testing.T) {
	when := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	for name, tc := range map[string]struct {
		res     *AccountDeletionResult
		message string
	}{
		"grace period": {&AccountDeletionResult{ScheduledFor: when}, "Account deletion scheduled"},
		"immediate":    {&AccountDeletionResult{ScheduledFor: when, Erased: true}, "Account deleted"},
	} {
		t.Run(name, func(t *testing.T) {
			svc := &mockAccountService{deleteAccountFn: func(int64, string) (*AccountDeletionResult, error) { return tc.res, nil }}
			w := httptest.NewRecorder()
			NewAccountHandler(svc, &mockSessionService{}, nil).DeleteAccount(w,
				withAuthUser(jsonReq(t, http.MethodDelete, "/account", map[string]string{"current_password": "pass"})))
			require.Equal(t, http.StatusOK, w.Code)
			var body struct {
				Message string                     `json:"message"`
				Data    AccountDeletionResponseDTO `json:"data"`
			}
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
			assert.Equal(t, tc.message, body.Message)
			assert.True(t, when.Equal(body.Data.ScheduledFor))
			assert.Equal(t, tc.res.Erased, body.Data.Erased)
		})
	}

	t.Run("wrong password returns 401", func(t *testing.T) {
		svc := &mockAccountService{deleteAccountFn: func(int64, string) (*AccountDeletionResult, error) {
			return nil, apperror.NewUnauthorized("invalid current password")
		}}
		w := httptest.NewRecorder()
		NewAccountHandler(svc, &mockSessionService{}, nil).DeleteAccount(w,
			withAuthUser(jsonReq(t, http.MethodDelete, "/account", map[string]string{"current_password": "nope"})))
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})
}

// The account page states the grace period before the user asks (D1).
func TestAccountHandler_GetAccount_ReportsDeletionGraceDays(t *testing.T) {
	w := httptest.NewRecorder()
	NewAccountHandler(&mockAccountService{}, &mockSessionService{}, nil).GetAccount(w,
		withTenantAndActor(httptest.NewRequest(http.MethodGet, "/account", nil), 42))
	require.Equal(t, http.StatusOK, w.Code)
	var body struct {
		Data AccountResponseDTO `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.Equal(t, 14, body.Data.AccountDeletionGraceDays)
}

func TestAccountHandler_CancelAccountDeletion(t *testing.T) {
	t.Run("invalid JSON returns 400", func(t *testing.T) {
		w := httptest.NewRecorder()
		NewAccountHandler(&mockAccountService{}, &mockSessionService{}, nil).CancelAccountDeletion(w, badJSONReq(t, http.MethodPost, "/account/deletion/cancel"))
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("missing token returns 400", func(t *testing.T) {
		w := httptest.NewRecorder()
		NewAccountHandler(&mockAccountService{}, &mockSessionService{}, nil).CancelAccountDeletion(w,
			jsonReq(t, http.MethodPost, "/account/deletion/cancel", map[string]string{"token": ""}))
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	// Every service failure, including a conflict or an internal error, gets
	// the same generic answer: the endpoint is no existence oracle.
	for name, svcErr := range map[string]error{
		"invalid":  errDeletionCancelInvalid,
		"too late": apperror.NewConflict("the account deletion can no longer be cancelled"),
		"internal": errors.New("db down"),
	} {
		t.Run(name+" answers the generic error", func(t *testing.T) {
			svc := &mockAccountService{cancelDeletionFn: func(string) error { return svcErr }}
			w := httptest.NewRecorder()
			NewAccountHandler(svc, &mockSessionService{}, nil).CancelAccountDeletion(w,
				jsonReq(t, http.MethodPost, "/account/deletion/cancel", map[string]string{"token": "t"}))
			assert.Equal(t, http.StatusBadRequest, w.Code)
			assert.Contains(t, w.Body.String(), "invalid or has expired")
			assert.NotContains(t, w.Body.String(), "no longer")
		})
	}

	t.Run("success returns 200", func(t *testing.T) {
		var got string
		svc := &mockAccountService{cancelDeletionFn: func(tok string) error { got = tok; return nil }}
		w := httptest.NewRecorder()
		NewAccountHandler(svc, &mockSessionService{}, nil).CancelAccountDeletion(w,
			jsonReq(t, http.MethodPost, "/account/deletion/cancel", map[string]string{"token": "abc"}))
		assert.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, "abc", got)
	})
}

func TestAccountHandler_CancelAccountDeletionAdmin(t *testing.T) {
	target := uuid.New()
	req := func(t *testing.T, id string) *http.Request {
		return withChiParam(httptest.NewRequest(http.MethodPost, "/users/"+id+"/deletion/cancel", nil), "user_uuid", id)
	}

	t.Run("invalid UUID returns 400", func(t *testing.T) {
		w := httptest.NewRecorder()
		NewAccountHandler(&mockAccountService{}, &mockSessionService{}, nil).CancelAccountDeletionAdmin(w, withTenantAndActor(req(t, "nope"), 9))
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("no tenant returns 401", func(t *testing.T) {
		w := httptest.NewRecorder()
		NewAccountHandler(&mockAccountService{}, &mockSessionService{}, nil).CancelAccountDeletionAdmin(w, req(t, target.String()))
		assert.NotEqual(t, http.StatusOK, w.Code)
	})

	t.Run("no pending deletion returns 404", func(t *testing.T) {
		svc := &mockAccountService{cancelDeletionAdminFn: func(uuid.UUID, int64, int64) error {
			return apperror.NewNotFound("pending account deletion")
		}}
		w := httptest.NewRecorder()
		NewAccountHandler(svc, &mockSessionService{}, nil).CancelAccountDeletionAdmin(w, withTenantAndActor(req(t, target.String()), 9))
		assert.Equal(t, http.StatusNotFound, w.Code)
	})

	t.Run("success passes the tenant and the acting admin", func(t *testing.T) {
		var gotUser uuid.UUID
		var gotTenant, gotActor int64
		svc := &mockAccountService{cancelDeletionAdminFn: func(u uuid.UUID, tenant, actor int64) error {
			gotUser, gotTenant, gotActor = u, tenant, actor
			return nil
		}}
		w := httptest.NewRecorder()
		NewAccountHandler(svc, &mockSessionService{}, nil).CancelAccountDeletionAdmin(w, withTenantAndActor(req(t, target.String()), 9))
		assert.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, target, gotUser)
		assert.Equal(t, tenantID, gotTenant)
		assert.Equal(t, int64(9), gotActor)
	})
}
