package authn

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/cookie"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// TestBrowserSession (OAU-047): a sign-in for an app keeps the hosted login's
// session in the browser; a token returned in the body stays the app's.
func TestBrowserSession(t *testing.T) {
	r := httptest.NewRequest("POST", "/login", nil)
	api := cookie.ContextWithDelivery(r.Context(), r.Header)
	r.Header.Set(cookie.DeliveryHeader, cookie.DeliveryCookie)
	browser := cookie.ContextWithDelivery(r.Context(), r.Header)

	tenant := &Tenant{TenantID: 7, Name: "acme"}
	app := &Client{ClientID: 1, TenantID: 7, Name: "rp", Status: shared.StatusActive, Tenant: tenant}
	console := &Client{ClientID: 3, TenantID: 7, Name: shared.SystemClientNameAuthConsole, IsSystem: true, Status: shared.StatusActive, Tenant: tenant}
	hosted := &Client{ClientID: 2, TenantID: 7, Name: shared.SystemClientNameAuthIdentity, IsSystem: true, Status: shared.StatusActive, Tenant: tenant}
	user := &User{UserID: 9, TenantID: 7}
	clients := &mockClientRepo{findSystemByTenantIdentifierNameFn: func(string, string) (*Client, error) { return hosted, nil }}
	identities := func(err error) *mockUserIdentityRepo {
		return &mockUserIdentityRepo{findByUserIDAndClientIDFn: func(userID, clientID int64) (*UserIdentity, error) {
			assert.Equal(t, []int64{9, 2}, []int64{userID, clientID}, "the subject is the user's at the hosted login")
			return &UserIdentity{Sub: "hosted-sub"}, err
		}}
	}

	for _, tc := range []struct {
		name  string
		ctx   context.Context
		named *Client
		want  *Client
		sub   string
	}{
		{"an app's browser sign-in", browser, app, hosted, "hosted-sub"},
		{"an app's API sign-in", api, app, app, "app-sub"},
		{"the console", browser, console, console, "app-sub"},
		{"the hosted login itself", browser, hosted, hosted, "app-sub"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, sub, err := browserSession(tc.ctx, clients, identities(nil), user, tc.named, "app-sub")
			require.NoError(t, err)
			assert.Same(t, tc.want, client)
			assert.Equal(t, tc.sub, sub)
		})
	}

	_, _, err := browserSession(browser, clients, identities(errors.New("db down")), user, app, "app-sub")
	assert.Error(t, err, "a failed lookup signs nobody in")

	client, _, err := browserSession(browser, &mockClientRepo{}, identities(nil), user, app, "app-sub")
	require.NoError(t, err)
	assert.Same(t, app, client, "without a hosted client the app's is kept")
}
