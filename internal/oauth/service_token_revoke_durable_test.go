package oauth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// recordingRevocations is the Postgres revocation store as the token service sees it.
type recordingRevocations struct {
	tenantID int64
	jti      string
	reason   string
	err      error
}

func (r *recordingRevocations) Revoke(_ context.Context, tenantID int64, jti, _, reason string, _ time.Time, _, _ *int64) error {
	r.tenantID, r.jti, r.reason = tenantID, jti, reason
	return r.err
}

func (r *recordingRevocations) IsRevoked(context.Context, int64, string) (bool, error) {
	return false, nil
}

// PLT-034: an access token revoked through /revoke or a code replay is held in
// Postgres as well as Redis, so a Redis flush cannot revive it. The call fails
// only when no durable record exists.
func TestRevokeAccessJTI(t *testing.T) {
	redisDown := errors.New("redis down")
	exp := time.Now().Add(time.Hour)
	for name, tc := range map[string]struct {
		tenantID        int64
		redisErr, dbErr error
		wantErr         error
		wantRecorded    bool
	}{
		"both stores":                   {tenantID: 3, wantRecorded: true},
		"redis down, postgres holds it": {tenantID: 3, redisErr: redisDown, wantRecorded: true},
		"no tenant and redis down":      {redisErr: redisDown, wantErr: redisDown},
		"postgres fails":                {tenantID: 3, dbErr: assert.AnError, wantErr: assert.AnError},
		"no tenant: redis only":         {},
	} {
		t.Run(name, func(t *testing.T) {
			denylist := &recordingJTIDenylister{err: tc.redisErr}
			store := &recordingRevocations{err: tc.dbErr}
			svc := &oauthTokenService{jtiDenylist: denylist, revocations: store}

			err := svc.revokeAccessJTI(context.Background(), tc.tenantID, "jti-9", "logout", exp, nil)

			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, "jti-9", denylist.jti)
			assert.InDelta(t, time.Hour, denylist.ttl, float64(time.Minute))
			if tc.wantRecorded {
				assert.Equal(t, int64(3), store.tenantID)
				assert.Equal(t, "jti-9", store.jti)
				assert.Equal(t, "logout", store.reason)
			} else if tc.tenantID == 0 {
				assert.Empty(t, store.jti, "no tenant, no row")
			}
		})
	}
}
