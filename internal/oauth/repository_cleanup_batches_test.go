package oauth

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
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
		{"oauth_refresh_tokens", "oauth_refresh_token_id", func(db *gorm.DB) (int64, error) {
			return NewOAuthRefreshTokenRepository(db).DeleteExpired(context.Background(), time.Now())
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
