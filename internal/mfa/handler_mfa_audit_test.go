package mfa

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
)

func withMFAParams(req *http.Request, params map[string]string) *http.Request {
	rctx := chi.NewRouteContext()
	for k, v := range params {
		rctx.URLParams.Add(k, v)
	}
	return req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
}

type captureAuditLogger struct{ entries []auditlog.LogEntry }

func (c *captureAuditLogger) Log(_ context.Context, e auditlog.LogEntry) error {
	c.entries = append(c.entries, e)
	return nil
}

// PLT-013: an admin wiping another user's MFA writes one management audit row,
// on success and on failure.
func TestMFAHandler_AdminReset_WritesAuditRow(t *testing.T) {
	path := "/mfa/admin/users/" + mfaTestUserUUID.String() + "/reset"
	cases := []struct {
		name        string
		handler     func(*MFAHandler, http.ResponseWriter, *http.Request)
		req         *http.Request
		svcErr      error
		wantAction  string
		wantOutcome string
	}{
		{"reset all success", (*MFAHandler).AdminResetMFA,
			authenticatedMFARequestWithParam(t, http.MethodPost, path, nil, "user_uuid", mfaTestUserUUID.String()),
			nil, "mfa.admin_reset", "success"},
		{"reset all failure", (*MFAHandler).AdminResetMFA,
			authenticatedMFARequestWithParam(t, http.MethodPost, path, nil, "user_uuid", mfaTestUserUUID.String()),
			apperror.NewNotFound("target user not found"), "mfa.admin_reset", "failure"},
		{"reset one method success", (*MFAHandler).AdminResetMFAMethod,
			withMFAParams(authenticatedMFARequest(t, http.MethodPost, path+"/totp", nil), map[string]string{"user_uuid": mfaTestUserUUID.String(), "method": "totp"}),
			nil, "mfa.admin_reset_method", "success"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := &mockMFAService{
				adminResetMFAFn: func(_ context.Context, _ string, _, tid int64) error {
					assert.Equal(t, mfaTestTenantID, tid)
					return tc.svcErr
				},
				adminResetMFAMethodFn: func(_ context.Context, _, _ string, _, tid int64) error {
					assert.Equal(t, mfaTestTenantID, tid)
					return tc.svcErr
				},
			}
			h := NewMFAHandler(svc, &mockWebAuthnService{})
			audit := &captureAuditLogger{}
			h.SetAuditLogger(audit)

			tc.handler(h, httptest.NewRecorder(), tc.req)

			require.Len(t, audit.entries, 1)
			e := audit.entries[0]
			assert.Equal(t, tc.wantAction, e.Action)
			assert.Equal(t, tc.wantOutcome, e.Outcome)
			assert.Equal(t, mfaTestTenantID, e.TenantID)
			require.NotNil(t, e.ActorUserID)
			assert.Equal(t, mfaTestUserID, *e.ActorUserID)
			require.NotNil(t, e.ResourceUUID)
			assert.Equal(t, mfaTestUserUUID, *e.ResourceUUID)
		})
	}
}
