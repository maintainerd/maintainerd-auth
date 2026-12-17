package oauth

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
)

// DAT-008: every OAuth cleanup is a hard delete bounded by a primary-key
// subquery. GORM dropped LIMIT on a Postgres DELETE (one unbounded statement),
// and on soft-delete models it only set deleted_at, so rows were never purged.
func TestOAuthCleanup_HardDeletesInBatches(t *testing.T) {
	cases := []struct {
		table, pk string
		run       func(db *gorm.DB) (int64, error)
	}{
		{"oauth_authorization_codes", "oauth_authorization_code_id", func(db *gorm.DB) (int64, error) {
			return NewOAuthAuthorizationCodeRepository(db).DeleteExpired(context.Background(), time.Now())
		}},
		{"oauth_consent_challenges", "oauth_consent_challenge_id", func(db *gorm.DB) (int64, error) {
			return NewOAuthConsentChallengeRepository(db).DeleteExpired(context.Background(), time.Now())
		}},
		{"oauth_par_requests", "oauth_par_request_id", func(db *gorm.DB) (int64, error) {
			return NewOAuthPARRequestRepository(db).DeleteExpired(context.Background(), time.Now())
		}},
		{"oauth_device_codes", "oauth_device_code_id", func(db *gorm.DB) (int64, error) {
			return NewOAuthDeviceCodeRepository(db).DeleteExpired(context.Background(), time.Now())
		}},
		{"oauth_ciba_requests", "oauth_ciba_request_id", func(db *gorm.DB) (int64, error) {
			return NewOAuthCIBARequestRepository(db).DeleteExpired(context.Background(), time.Now())
		}},
		{"oauth_authorize_requests", "oauth_authorize_request_id", func(db *gorm.DB) (int64, error) {
			return NewOAuthAuthorizeRequestRepository(db).DeleteExpired(context.Background(), time.Now())
		}},
		{"oauth_broker_sessions", "oauth_broker_session_id", func(db *gorm.DB) (int64, error) {
			return NewOAuthBrokerSessionRepository(db).DeleteExpired(context.Background(), time.Now())
		}},
		{"oauth_token_revocations", "oauth_token_revocation_id", func(db *gorm.DB) (int64, error) {
			return NewOAuthTokenRevocationRepository(db).DeleteExpired(context.Background())
		}},
		{"oauth_dpop_nonces", "oauth_dpop_nonce_id", func(db *gorm.DB) (int64, error) {
			return NewOAuthDPoPNonceRepository(db).DeleteExpired(context.Background())
		}},
	}
	for _, c := range cases {
		t.Run(c.table, func(t *testing.T) {
			db, mock := newOAuthRepoMockDB(t)
			mock.ExpectBegin()
			mock.ExpectExec(`DELETE FROM "` + c.table + `" WHERE ` + c.pk + ` IN \(SELECT "` + c.pk + `" FROM "` + c.table + `" WHERE expires_at < \$1 LIMIT \$2\)`).
				WillReturnResult(sqlmock.NewResult(0, 3))
			mock.ExpectCommit()
			n, err := c.run(db)
			require.NoError(t, err)
			assert.Equal(t, int64(3), n)
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// DAT-022: the refresh delete is one batched statement; its revoked branch
// needs is_revoked = true and a revoked_at past the cutoff, so an unrevoked row
// can never match it.
func TestRefreshTokenRepo_DeleteExpired_Predicate(t *testing.T) {
	db, mock := newOAuthRepoMockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(`DELETE FROM "oauth_refresh_tokens" WHERE oauth_refresh_token_id IN \(SELECT "oauth_refresh_token_id" FROM "oauth_refresh_tokens" WHERE expires_at < \$1 OR \(is_revoked = true AND revoked_at < \$2\) LIMIT \$3\)`).
		WillReturnResult(sqlmock.NewResult(0, 4))
	mock.ExpectCommit()
	n, err := NewOAuthRefreshTokenRepository(db).DeleteExpired(context.Background(), time.Now(), time.Now())
	require.NoError(t, err)
	assert.Equal(t, int64(4), n)
	assert.NoError(t, mock.ExpectationsWereMet())
}

// DAT-022: the refresh purge deletes revoked rows at now minus the reuse
// window; a zero window falls back to the default instead of deleting every
// revoked row at once.
func TestExpiredRowPurges_RefreshPurgeUsesReuseWindow(t *testing.T) {
	for name, tc := range map[string]struct {
		window time.Duration
		want   time.Duration
	}{
		"configured": {6 * time.Hour, 6 * time.Hour},
		"zero":       {0, config.DefaultRefreshTokenReuseWindow},
	} {
		t.Run(name, func(t *testing.T) {
			db, mock := newOAuthRepoMockDB(t)
			now := time.Now()
			mock.ExpectBegin()
			mock.ExpectExec(`is_revoked = true AND revoked_at < \$2`).
				WithArgs(now, now.Add(-tc.want), sqlmock.AnyArg()).
				WillReturnResult(sqlmock.NewResult(0, 5))
			mock.ExpectCommit()
			for _, p := range ExpiredRowPurges(db, tc.window) {
				if p.Table != "oauth_refresh_tokens" {
					continue
				}
				n, err := p.Purge(context.Background(), now)
				require.NoError(t, err)
				assert.Equal(t, int64(5), n)
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
