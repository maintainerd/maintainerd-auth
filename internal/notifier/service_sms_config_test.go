package notifier

import (
	"context"
	"errors"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newSMSConfigSvc(repo *mockSMSConfigRepo) SMSConfigService {
	return must(NewSMSConfigService(repo, nil, discardAudit()))
}

// ---------------------------------------------------------------------------
// Get
// ---------------------------------------------------------------------------

func TestSMSConfigService_Get(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		sc := &SMSConfig{
			SMSConfigUUID: uuid.New(),
			TenantID:      1,
			Provider:      "twilio",
			AccountSID:    "AC123",
			FromNumber:    "+15551234567",
			Status:        shared.StatusActive,
		}
		svc := newSMSConfigSvc(&mockSMSConfigRepo{
			findByTenantIDFn: func(_ int64) (*SMSConfig, error) { return sc, nil },
		})
		res, err := svc.Get(context.Background(), 1)
		require.NoError(t, err)
		assert.Equal(t, sc.SMSConfigUUID, res.SMSConfigUUID)
		assert.Equal(t, "twilio", res.Provider)
	})

	t.Run("not found returns defaults", func(t *testing.T) {
		svc := newSMSConfigSvc(&mockSMSConfigRepo{
			findByTenantIDFn: func(_ int64) (*SMSConfig, error) { return nil, nil },
		})
		res, err := svc.Get(context.Background(), 1)
		require.NoError(t, err)
		assert.Equal(t, 1000, res.DailySendLimit)
		assert.Equal(t, shared.StatusActive, res.Status)
	})

	t.Run("repo error", func(t *testing.T) {
		svc := newSMSConfigSvc(&mockSMSConfigRepo{
			findByTenantIDFn: func(_ int64) (*SMSConfig, error) { return nil, errors.New("db") },
		})
		_, err := svc.Get(context.Background(), 1)
		require.Error(t, err)
	})
}

// ---------------------------------------------------------------------------
// Update
// ---------------------------------------------------------------------------

func TestSMSConfigService_Update(t *testing.T) {
	boolPtr := func(v bool) *bool { return &v }

	t.Run("creates new when not found", func(t *testing.T) {
		svc := newSMSConfigSvc(&mockSMSConfigRepo{
			findByTenantIDFn: func(_ int64) (*SMSConfig, error) { return nil, nil },
			createOrUpdateFn: func(e *SMSConfig) (*SMSConfig, error) {
				e.SMSConfigUUID = uuid.New()
				return e, nil
			},
		})
		res, err := svc.Update(context.Background(), 1, SMSConfigInput{Provider: "twilio", AccountSID: "AC123", AuthToken: "token123", FromNumber: "+15551234567", TestMode: boolPtr(false)})
		require.NoError(t, err)
		assert.Equal(t, "twilio", res.Provider)
		assert.Equal(t, shared.StatusActive, res.Status)
	})

	t.Run("updates existing with auth_token preserved on blank", func(t *testing.T) {
		existing := &SMSConfig{
			SMSConfigUUID:      uuid.New(),
			TenantID:           1,
			AuthTokenEncrypted: "old-token",
			Status:             shared.StatusActive,
		}
		svc := newSMSConfigSvc(&mockSMSConfigRepo{
			findByTenantIDFn: func(_ int64) (*SMSConfig, error) { return existing, nil },
			createOrUpdateFn: func(e *SMSConfig) (*SMSConfig, error) { return e, nil },
		})
		_, err := svc.Update(context.Background(), 1, SMSConfigInput{Provider: "vonage", AccountSID: "AC456", FromNumber: "+15559876543", SenderID: "MySender"})
		require.NoError(t, err)
		assert.Equal(t, "old-token", existing.AuthTokenEncrypted)
	})

	t.Run("updates existing with new auth_token", func(t *testing.T) {
		existing := &SMSConfig{
			SMSConfigUUID:      uuid.New(),
			TenantID:           1,
			AuthTokenEncrypted: "old-token",
			Status:             shared.StatusActive,
		}
		svc := newSMSConfigSvc(&mockSMSConfigRepo{
			findByTenantIDFn: func(_ int64) (*SMSConfig, error) { return existing, nil },
			createOrUpdateFn: func(e *SMSConfig) (*SMSConfig, error) { return e, nil },
		})
		_, err := svc.Update(context.Background(), 1, SMSConfigInput{Provider: "twilio", AccountSID: "AC123", AuthToken: "new-token", FromNumber: "+15551234567", TestMode: boolPtr(true)})
		require.NoError(t, err)
		assert.NotEmpty(t, existing.AuthTokenEncrypted)
		assert.NotEqual(t, "new-token", existing.AuthTokenEncrypted)
		dec, decErr := crypto.DecryptAtRest(existing.AuthTokenEncrypted, crypto.AtRestContext(crypto.PurposeSMSAuthToken, existing.TenantID))
		require.NoError(t, decErr)
		assert.Equal(t, "new-token", dec)
		assert.True(t, existing.TestMode)
	})

	t.Run("refuses a provider change that carries no new secret", func(t *testing.T) {
		existing := &SMSConfig{
			SMSConfigUUID:      uuid.New(),
			TenantID:           1,
			Provider:           "twilio",
			AuthTokenEncrypted: "old-twilio-token",
			Status:             shared.StatusActive,
		}
		saved := false
		svc := newSMSConfigSvc(&mockSMSConfigRepo{
			findByTenantIDFn: func(_ int64) (*SMSConfig, error) { return existing, nil },
			createOrUpdateFn: func(e *SMSConfig) (*SMSConfig, error) { saved = true; return e, nil },
		})
		_, err := svc.Update(context.Background(), 1, SMSConfigInput{Provider: "vonage", AccountSID: "key456", FromNumber: "+15559876543", SenderID: "MySender"})
		var vErr *apperror.ValidationError
		require.ErrorAs(t, err, &vErr)
		assert.Contains(t, err.Error(), "auth_token")
		assert.False(t, saved)
		// Nothing was changed: the stored config still pairs Twilio with its token.
		assert.Equal(t, "twilio", existing.Provider)
		assert.Equal(t, "old-twilio-token", existing.AuthTokenEncrypted)
	})

	t.Run("a provider change with its own secret is stored", func(t *testing.T) {
		existing := &SMSConfig{SMSConfigUUID: uuid.New(), TenantID: 1, Provider: "twilio", AuthTokenEncrypted: "old", Status: shared.StatusActive}
		svc := newSMSConfigSvc(&mockSMSConfigRepo{
			findByTenantIDFn: func(_ int64) (*SMSConfig, error) { return existing, nil },
			createOrUpdateFn: func(e *SMSConfig) (*SMSConfig, error) { return e, nil },
		})
		res, err := svc.Update(context.Background(), 1, SMSConfigInput{Provider: "vonage", AccountSID: "key456", AuthToken: "vonage-secret"})
		require.NoError(t, err)
		assert.Equal(t, "vonage", res.Provider)
		assert.NotEqual(t, "old", existing.AuthTokenEncrypted)
	})

	t.Run("an unchanged provider needs no new secret, a first config does", func(t *testing.T) {
		existing := &SMSConfig{SMSConfigUUID: uuid.New(), TenantID: 1, Provider: "twilio", AuthTokenEncrypted: "keep", Status: shared.StatusActive}
		svc := newSMSConfigSvc(&mockSMSConfigRepo{
			findByTenantIDFn: func(_ int64) (*SMSConfig, error) { return existing, nil },
			createOrUpdateFn: func(e *SMSConfig) (*SMSConfig, error) { return e, nil },
		})
		_, err := svc.Update(context.Background(), 1, SMSConfigInput{Provider: "twilio", AccountSID: "AC1", FromNumber: "+15551234567"})
		require.NoError(t, err)
		assert.Equal(t, "keep", existing.AuthTokenEncrypted)

		fresh := newSMSConfigSvc(&mockSMSConfigRepo{
			findByTenantIDFn: func(_ int64) (*SMSConfig, error) { return nil, nil },
			createOrUpdateFn: func(e *SMSConfig) (*SMSConfig, error) { return e, nil },
		})
		_, err = fresh.Update(context.Background(), 1, SMSConfigInput{Provider: "vonage", AccountSID: "key"})
		require.ErrorContains(t, err, "auth_token is required")
	})

	t.Run("SNS takes both keys, or neither and drops the stored one (PLT-065)", func(t *testing.T) {
		existing := &SMSConfig{SMSConfigUUID: uuid.New(), TenantID: 1, Provider: "sns", AuthTokenEncrypted: "old", Status: shared.StatusActive}
		svc := newSMSConfigSvc(&mockSMSConfigRepo{
			findByTenantIDFn: func(_ int64) (*SMSConfig, error) { return existing, nil },
			createOrUpdateFn: func(e *SMSConfig) (*SMSConfig, error) { return e, nil },
		})
		_, err := svc.Update(context.Background(), 1, SMSConfigInput{Provider: "sns", AuthToken: "secret", Region: "us-east-1"})
		require.ErrorContains(t, err, "account_sid is required")

		res, err := svc.Update(context.Background(), 1, SMSConfigInput{Provider: "sns", Region: "us-east-1"})
		require.NoError(t, err)
		assert.Equal(t, "us-east-1", res.Region)
		assert.Empty(t, existing.AuthTokenEncrypted)
	})

	t.Run("switching to the log provider drops the old token", func(t *testing.T) {
		existing := &SMSConfig{SMSConfigUUID: uuid.New(), TenantID: 1, Provider: "twilio", AuthTokenEncrypted: "old", Status: shared.StatusActive}
		svc := newSMSConfigSvc(&mockSMSConfigRepo{
			findByTenantIDFn: func(_ int64) (*SMSConfig, error) { return existing, nil },
			createOrUpdateFn: func(e *SMSConfig) (*SMSConfig, error) { return e, nil },
		})
		_, err := svc.Update(context.Background(), 1, SMSConfigInput{Provider: "log"})
		require.NoError(t, err)
		assert.Empty(t, existing.AuthTokenEncrypted)
	})

	t.Run("encrypt auth token error", func(t *testing.T) {
		original := crypto.EncryptAtRest
		t.Cleanup(func() { crypto.EncryptAtRest = original })
		crypto.EncryptAtRest = func(string, string) (string, error) { return "", errors.New("encrypt failed") }
		svc := newSMSConfigSvc(&mockSMSConfigRepo{
			findByTenantIDFn: func(_ int64) (*SMSConfig, error) { return nil, nil },
		})

		_, err := svc.Update(context.Background(), 1, SMSConfigInput{Provider: "twilio", AccountSID: "AC123", AuthToken: "token123", FromNumber: "+15551234567", TestMode: boolPtr(false)})

		require.Error(t, err)
		assert.Contains(t, err.Error(), "encrypt failed")
	})

	t.Run("FindByTenantID error", func(t *testing.T) {
		svc := newSMSConfigSvc(&mockSMSConfigRepo{
			findByTenantIDFn: func(_ int64) (*SMSConfig, error) { return nil, errors.New("db") },
		})
		_, err := svc.Update(context.Background(), 1, SMSConfigInput{Provider: "log"})
		require.Error(t, err)
	})

	t.Run("CreateOrUpdate error", func(t *testing.T) {
		svc := newSMSConfigSvc(&mockSMSConfigRepo{
			findByTenantIDFn: func(_ int64) (*SMSConfig, error) { return nil, nil },
			createOrUpdateFn: func(_ *SMSConfig) (*SMSConfig, error) {
				return nil, errors.New("save err")
			},
		})
		_, err := svc.Update(context.Background(), 1, SMSConfigInput{Provider: "log"})
		require.Error(t, err)
	})
}
