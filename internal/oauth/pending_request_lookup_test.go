package oauth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/lib/pq"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// UIX-108: before approving, the user sees which application and permissions a
// pending device code would authorize (RFC 8628 §5.4), and a CIBA request's
// binding message comes from the server's record, never from the URL.
func TestDescribeUserCode(t *testing.T) {
	identifier := "tv-app"
	record := &OAuthDeviceCode{
		TenantID: 1, Status: DeviceCodeStatusPending, Scope: pq.StringArray{"openid", "offline_access"},
		ExpiresAt: time.Now().Add(time.Minute),
		Client:    &Client{DisplayName: "Living Room TV", Identifier: &identifier},
	}
	svc := &oauthDeviceService{deviceCodeRepo: &mockOAuthDeviceCodeRepo{findByUserCodeFn: func(string) (*OAuthDeviceCode, error) { return record, nil }}}

	got, oerr := svc.DescribeUserCode(context.Background(), OAuthDeviceVerifyRequestDTO{UserCode: "ABCD-EFGH"}, 1)
	require.Nil(t, oerr)
	assert.Equal(t, "Living Room TV", got.ClientName)
	assert.Equal(t, "tv-app", got.ClientID)
	assert.Equal(t, []string{"openid", "offline_access"}, got.Scopes)

	_, oerr = svc.DescribeUserCode(context.Background(), OAuthDeviceVerifyRequestDTO{UserCode: "ABCD-EFGH"}, 2)
	require.NotNil(t, oerr, "another tenant's code is not described")
	assert.Equal(t, "invalid_grant", oerr.Code)
}

func TestDescribeCIBARequest(t *testing.T) {
	user := int64(7)
	msg := "Pay 42 EUR to Shop"
	record := &OAuthCIBARequest{
		TenantID: 1, UserID: &user, Status: CIBAStatusPending, BindingMessage: &msg,
		Scope: pq.StringArray{"openid"}, ExpiresAt: time.Now().Add(time.Minute),
		Client: &Client{DisplayName: "Shop"},
	}
	svc := newOAuthCIBASvc(nil, &mockOAuthCIBARepo{findCIBAReqByHashFn: func(string) (*OAuthCIBARequest, error) { return record, nil }}, &mockUserRepo{}, &mockAuthEventService{})

	got, oerr := svc.DescribeRequest(context.Background(), "req", 7, 1)
	require.Nil(t, oerr)
	assert.Equal(t, msg, got.BindingMessage)
	assert.Equal(t, "Shop", got.ClientName)

	_, oerr = svc.DescribeRequest(context.Background(), "req", 8, 1)
	require.NotNil(t, oerr, "only the user the request names may read it")
}

func TestCIBAHandler_DescribeRequest(t *testing.T) {
	var gotID string
	h := NewOAuthCIBAHandler(&mockOAuthCIBAService{describeFn: func(_ context.Context, id string, _, _ int64) (*OAuthPendingRequestDTO, *apperror.OAuthError) {
		gotID = id
		return &OAuthPendingRequestDTO{BindingMessage: "server text"}, nil
	}})
	r := httptest.NewRequest(http.MethodGet, "/oauth/ciba/lookup?auth_req_id=abc&binding_message=attacker", nil)
	r = middleware.WithAuthContext(r, &authctx.AuthContext{User: &User{UserID: 7}})
	r = r.WithContext(tenancy.With(r.Context(), &tenancy.Scope{TenantID: 1}))
	w := httptest.NewRecorder()
	h.DescribeRequest(w, r)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, "abc", gotID)
	assert.Contains(t, w.Body.String(), "server text")
	assert.NotContains(t, w.Body.String(), "attacker")
}
