package oauth

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
)

// DAT-005: approve and deny only move a request out of 'pending'. A late
// approval of a device code or CIBA request that was already redeemed used to
// set it back to approved, and the client could poll a second token.
func TestDeviceAndCIBATransitions_RequirePending(t *testing.T) {
	isConflict := func(err error) bool {
		var c *apperror.ConflictError
		return errors.As(err, &c)
	}
	userID := int64(5)

	cases := []struct {
		name  string
		table string
		call  func(OAuthDeviceCodeRepository, OAuthCIBARequestRepository) error
	}{
		{"device approve", "oauth_device_codes", func(d OAuthDeviceCodeRepository, _ OAuthCIBARequestRepository) error {
			return d.UpdateApproval(context.Background(), 1, userID, "", nil)
		}},
		{"device deny", "oauth_device_codes", func(d OAuthDeviceCodeRepository, _ OAuthCIBARequestRepository) error {
			return d.UpdateStatus(context.Background(), 1, DeviceCodeStatusDenied, nil)
		}},
		{"ciba approve", "oauth_ciba_requests", func(_ OAuthDeviceCodeRepository, c OAuthCIBARequestRepository) error {
			return c.UpdateApproval(context.Background(), 1, userID)
		}},
		{"ciba deny", "oauth_ciba_requests", func(_ OAuthDeviceCodeRepository, c OAuthCIBARequestRepository) error {
			return c.UpdateStatus(context.Background(), 1, CIBAStatusDenied)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock := newOAuthRepoMockDB(t)
			d, c := NewOAuthDeviceCodeRepository(db), NewOAuthCIBARequestRepository(db)

			mock.ExpectBegin()
			mock.ExpectExec(`UPDATE "` + tc.table + `" SET .* WHERE .*status = \$\d+`).
				WillReturnResult(sqlmock.NewResult(0, 0))
			mock.ExpectCommit()
			err := tc.call(d, c)
			require.Error(t, err)
			assert.True(t, isConflict(err), "no longer pending must be a Conflict, got %v", err)
		})
	}
}
