package oauth

import (
	"context"
	"testing"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/clock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TST-027 case 1: the refresh grant decides expiry on the service's clock. At
// expires_at the credential is still live (the grant goes on to the client
// check, which this fixture fails on purpose); one second later it is expired.
func TestOAuthTokenService_RefreshExpiryBoundaryOnTheInjectedClock(t *testing.T) {
	exp := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name string
		at   time.Time
		want string
	}{
		{"T-1s", exp.Add(-time.Second), "not issued to this client"},
		{"T", exp, "not issued to this client"},
		{"T+1s", exp.Add(time.Second), "expired"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock := newMockDB(t)
			expectClientLookup(mock, mockClientRows())
			svc := newOAuthTokenSvc(db, &mockClientRepo{}, &mockOAuthAuthCodeRepo{},
				&mockOAuthRefreshTokenRepo{findByTokenHashFn: func(string) (*OAuthRefreshToken, error) {
					return &OAuthRefreshToken{ClientID: 999, ExpiresAt: exp}, nil
				}},
				&mockUserRepo{}, &mockUserIdentityRepo{}, &mockAuthEventService{})
			svc.(*oauthTokenService).clock = clock.NewFake(tc.at)

			_, oerr := svc.Exchange(context.Background(), OAuthTokenRequestDTO{GrantType: "refresh_token", RefreshToken: "rt"}, OAuthClientCredentials{ClientID: "my-client"})

			require.NotNil(t, oerr)
			assert.Contains(t, oerr.Description, tc.want)
		})
	}
}

// A PAR request_uri is consumable at its expires_at and dead one second
// after it, on the service clock.
func TestOAuthPARService_RequestURIExpiryBoundaryOnTheInjectedClock(t *testing.T) {
	exp := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name    string
		at      time.Time
		expired bool
	}{
		{"T", exp, false},
		{"T+1s", exp.Add(time.Second), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			marked := false
			svc := &oauthPARService{
				clock: clock.NewFake(tc.at),
				parRepo: &mockOAuthPARRepo{
					findByRequestURIHashFn: func(string) (*OAuthPARRequest, error) {
						return &OAuthPARRequest{OAuthPARRequestID: 1, ExpiresAt: exp}, nil
					},
					markUsedFn: func(int64) error { marked = true; return nil },
				},
			}

			_, oerr := svc.ConsumeRequestURI(context.Background(), parURIPrefix+"x")

			if tc.expired {
				require.NotNil(t, oerr)
				assert.Contains(t, oerr.Description, "expired")
				assert.False(t, marked, "an expired request_uri is never consumed")
				return
			}
			assert.True(t, marked, "a live request_uri is consumed")
		})
	}
}
