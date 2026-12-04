package invite

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/stretchr/testify/assert"
)

// TestInviteHandler_PassesTheCallersTenant (TST-013 case 7): every
// tenant-scoped invite handler hands the service the auth-context tenant. The
// tenant is deliberately not testTenantID so a fixture constant cannot pass.
func TestInviteHandler_PassesTheCallersTenant(t *testing.T) {
	const callerTenant int64 = 7331
	inviteUUID := uuid.New()
	var got []int64
	svc := &mockInviteService{
		sendInviteFn: func(tid int64, _ string, _ int64, _, _ *string) (*Invite, error) {
			got = append(got, tid)
			return &Invite{}, nil
		},
		resendInviteFn: func(id uuid.UUID, tid int64) (*Invite, error) {
			assert.Equal(t, inviteUUID, id)
			got = append(got, tid)
			return &Invite{}, nil
		},
		listInvitesFn: func(tid int64) ([]Invite, error) {
			got = append(got, tid)
			return nil, nil
		},
		revokeInviteFn: func(id uuid.UUID, tid int64) error {
			assert.Equal(t, inviteUUID, id)
			got = append(got, tid)
			return nil
		},
		getByUUIDFn: func(id uuid.UUID, tid int64) (*Invite, error) {
			assert.Equal(t, inviteUUID, id)
			got = append(got, tid)
			return &Invite{}, nil
		},
	}
	h := NewInviteHandler(svc)
	asCaller := func(r *http.Request) *http.Request {
		rctx := chi.NewRouteContext()
		rctx.URLParams.Add("invite_uuid", inviteUUID.String())
		r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
		return middleware.WithAuthContext(r, &authctx.AuthContext{
			Tenant: &Tenant{TenantID: callerTenant, TenantUUID: uuid.New()},
			User:   &User{UserID: 2, UserUUID: testUserUUID},
		})
	}
	calls := map[string]func(w http.ResponseWriter){
		"Send": func(w http.ResponseWriter) {
			h.Send(w, asCaller(jsonReq(t, http.MethodPost, "/invite", map[string]any{"email": "user@example.com"})))
		},
		"Resend": func(w http.ResponseWriter) { h.Resend(w, asCaller(httptest.NewRequest(http.MethodPost, "/x", nil))) },
		"List":   func(w http.ResponseWriter) { h.List(w, asCaller(httptest.NewRequest(http.MethodGet, "/x", nil))) },
		"Revoke": func(w http.ResponseWriter) { h.Revoke(w, asCaller(httptest.NewRequest(http.MethodDelete, "/x", nil))) },
		"Get":    func(w http.ResponseWriter) { h.Get(w, asCaller(httptest.NewRequest(http.MethodGet, "/x", nil))) },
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
