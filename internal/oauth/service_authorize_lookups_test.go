package oauth

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeSignupFlows struct {
	id   int64
	ok   bool
	err  error
	args []any
}

func (f *fakeSignupFlows) SignupFlowID(_ context.Context, clientID, tenantID int64, name string) (int64, bool, error) {
	f.args = []any{clientID, tenantID, name}
	return f.id, f.ok, f.err
}

func TestAuthorizeService_SessionAuthTime(t *testing.T) {
	sid := uuid.New().String()
	at := time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)
	cases := []struct {
		name     string
		sessions SessionAuthContextResolver
		sid      string
		want     bool
	}{
		{"no session store", nil, sid, false},
		{"no session id", fakeSessionAuthResolver{result: &SessionAuthContext{AuthTime: at}}, "", false},
		{"session id is not a uuid", fakeSessionAuthResolver{result: &SessionAuthContext{AuthTime: at}}, "nope", false},
		{"read error", fakeSessionAuthResolver{err: assert.AnError}, sid, false},
		{"no such session", fakeSessionAuthResolver{}, sid, false},
		{"zero auth_time is unknown", fakeSessionAuthResolver{result: &SessionAuthContext{}}, sid, false},
		{"live session", fakeSessionAuthResolver{result: &SessionAuthContext{AuthTime: at}}, sid, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := &oauthAuthorizeService{sessions: tc.sessions}
			got, ok := svc.sessionAuthTime(context.Background(), tc.sid)
			assert.Equal(t, tc.want, ok)
			if tc.want {
				assert.Equal(t, at, got)
			} else {
				assert.True(t, got.IsZero())
			}
		})
	}
}

func TestAuthorizeService_ValidateRegistrationFlow(t *testing.T) {
	t.Run("the flow owner's answer is used", func(t *testing.T) {
		flows := &fakeSignupFlows{id: 5, ok: true}
		svc := &oauthAuthorizeService{signupFlows: flows}
		id, oerr := svc.validateRegistrationFlowForAuthorize(context.Background(), 10, 1, "Partners")
		require.Nil(t, oerr)
		assert.Equal(t, int64(5), id)
		assert.Equal(t, []any{int64(10), int64(1), "Partners"}, flows.args)
	})
	// One undifferentiated error for every refusal, so the unauthenticated
	// endpoint does not confirm which flow names exist.
	for name, svc := range map[string]*oauthAuthorizeService{
		"unknown, system or inactive": {signupFlows: &fakeSignupFlows{}},
		"read error":                  {signupFlows: &fakeSignupFlows{err: assert.AnError}},
		"no flow owner wired":         {},
	} {
		t.Run(name, func(t *testing.T) {
			id, oerr := svc.validateRegistrationFlowForAuthorize(context.Background(), 10, 1, "x")
			require.NotNil(t, oerr)
			assert.Equal(t, "invalid_request", oerr.Code)
			assert.Equal(t, "unknown registration flow", oerr.Description)
			assert.Zero(t, id)
		})
	}
}

func TestTokenService_PermissionNamesForAudience(t *testing.T) {
	user, client := &User{UserID: 42}, &Client{ClientID: 10, TenantID: 1}

	t.Run("the client domain answers", func(t *testing.T) {
		perms := &fixedPermissions{names: []string{"a:read"}}
		got, err := (&oauthTokenService{audiences: perms}).permissionNamesForAudience(context.Background(), user, client, "https://api")
		require.NoError(t, err)
		assert.Equal(t, []string{"a:read"}, got)
		assert.Equal(t, []any{int64(42), int64(1), int64(10), "https://api"}, perms.got)
	})
	t.Run("an error is returned", func(t *testing.T) {
		_, err := (&oauthTokenService{audiences: &fixedPermissions{err: assert.AnError}}).permissionNamesForAudience(context.Background(), user, client, "https://api")
		require.ErrorIs(t, err, assert.AnError)
	})
	t.Run("nothing to ask", func(t *testing.T) {
		for _, svc := range []*oauthTokenService{nil, {}} {
			got, err := svc.permissionNamesForAudience(context.Background(), user, client, "https://api")
			require.NoError(t, err)
			assert.Nil(t, got)
		}
		got, err := (&oauthTokenService{audiences: &fixedPermissions{}}).permissionNamesForAudience(context.Background(), nil, client, "https://api")
		require.NoError(t, err)
		assert.Nil(t, got)
	})
}
