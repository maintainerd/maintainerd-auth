package authn

import (
	"context"
	"errors"
	"testing"
	"time"

	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// recordingRevoker is the Postgres revocation store as logout sees it.
type recordingRevoker struct {
	tenantID int64
	jti      string
	err      error
}

func (r *recordingRevoker) Revoke(_ context.Context, tenantID int64, jti, _, _ string, _ time.Time, _, _ *int64) error {
	r.tenantID, r.jti = tenantID, jti
	return r.err
}

// PLT-034: a logged-out access token is revoked in Postgres, which the JTI
// checker trusts, so a Redis outage or flush cannot bring it back. Logout fails
// when the revocation is held nowhere durable.
func TestLoginService_Logout_RevocationIsDurable(t *testing.T) {
	tenantUUID := uuid.New()
	ctx := shared.WithTenantRefs(context.Background(), staticTenantRef{id: 42, id2uuid: tenantUUID})
	redisDown := errors.New("redis down")

	for name, tc := range map[string]struct {
		tenant          string
		redisErr, dbErr error
		wantErr         error
		wantRecordedJTI bool
	}{
		"both stores record":            {tenant: tenantUUID.String(), wantRecordedJTI: true},
		"redis down, postgres holds it": {tenant: tenantUUID.String(), redisErr: redisDown, wantRecordedJTI: true},
		"postgres fails: logout fails":  {tenant: tenantUUID.String(), dbErr: assert.AnError, wantErr: assert.AnError},
		"unknown tenant: redis only":    {tenant: uuid.NewString()},
		"unknown tenant and redis down": {tenant: uuid.NewString(), redisErr: redisDown, wantErr: redisDown},
	} {
		t.Run(name, func(t *testing.T) {
			token := signLogoutToken(t, jwtlib.MapClaims{
				"jti": "jti-1", "exp": time.Now().Add(time.Hour).Unix(), "tenant_id": tc.tenant,
			})
			denylist := &recordingLogoutJTIDenylister{err: tc.redisErr}
			revoker := &recordingRevoker{err: tc.dbErr}
			svc := &loginService{userRepo: &mockLogoutUserRepo{}, sessionService: &mockLogoutSessionService{}, jtiDenylist: denylist, tokenRevoker: revoker}

			err := svc.Logout(ctx, token)

			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, "jti-1", denylist.jti, "redis fast path is always tried")
			if tc.wantRecordedJTI {
				assert.Equal(t, int64(42), revoker.tenantID)
				assert.Equal(t, "jti-1", revoker.jti)
			}
		})
	}

	t.Run("nothing to record without a jti", func(t *testing.T) {
		svc := &loginService{tokenRevoker: &recordingRevoker{}}
		recorded, err := svc.revokeLogoutJTI(ctx, jwtlib.MapClaims{"exp": time.Now().Add(time.Hour).Unix()})
		require.NoError(t, err)
		assert.False(t, recorded)
		recorded, err = svc.revokeLogoutJTI(ctx, jwtlib.MapClaims{"jti": "j"})
		require.NoError(t, err)
		assert.False(t, recorded, "no exp")
		recorded, err = (&loginService{}).revokeLogoutJTI(ctx, jwtlib.MapClaims{"jti": "j"})
		require.NoError(t, err)
		assert.False(t, recorded, "no revoker")
	})
}
