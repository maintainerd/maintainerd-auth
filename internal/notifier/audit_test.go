package notifier

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
)

// captureAuditLogger keeps every audit row a service writes.
type captureAuditLogger struct{ entries []auditlog.LogEntry }

func (c *captureAuditLogger) Log(_ context.Context, e auditlog.LogEntry) error {
	c.entries = append(c.entries, e)
	return nil
}

func testAudit(t *testing.T) (*auditlog.Recorder, *captureAuditLogger) {
	t.Helper()
	l := &captureAuditLogger{}
	rec, err := auditlog.NewRecorder(l, nil)
	require.NoError(t, err)
	return rec, l
}

// discardAudit is the recorder of tests that do not look at audit rows.
func discardAudit() *auditlog.Recorder {
	rec, err := auditlog.NewRecorder(&captureAuditLogger{}, nil)
	if err != nil {
		panic(err)
	}
	return rec
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func changes(t *testing.T, e auditlog.LogEntry) map[string]map[string]any {
	t.Helper()
	var c map[string]map[string]any
	require.NoError(t, json.Unmarshal([]byte(e.Changes), &c))
	return c
}

func TestNewConfigServices_RequireAnAuditRecorder(t *testing.T) {
	_, err := NewEmailConfigService(&mockEmailConfigRepo{}, nil, nil)
	require.Error(t, err)
	_, err = NewSMSConfigService(&mockSMSConfigRepo{}, nil, nil)
	require.Error(t, err)
}

func TestEmailConfigService_Update_RecordsAudit(t *testing.T) {
	t.Run("first save has no before and never the password", func(t *testing.T) {
		rec, logs := testAudit(t)
		svc := must(NewEmailConfigService(&mockEmailConfigRepo{}, nil, rec))

		_, err := svc.Update(context.Background(), 7, "smtp", "smtp.example.com", 587, "user", "s3cret-pass", "a@example.com", "A", "", "tls", "", nil)
		require.NoError(t, err)

		require.Len(t, logs.entries, 1)
		e := logs.entries[0]
		assert.Equal(t, int64(7), e.TenantID)
		assert.Equal(t, "email_config.update", e.Action)
		assert.Equal(t, "email_config", e.ResourceType)
		assert.Equal(t, "success", e.Outcome)
		assert.NotContains(t, e.Changes, "s3cret-pass")
		c := changes(t, e)
		assert.Nil(t, c["before"])
		assert.Equal(t, "smtp.example.com", c["after"]["host"])
		assert.Equal(t, true, c["after"]["password_changed"])
	})

	t.Run("update keeps the before state", func(t *testing.T) {
		rec, logs := testAudit(t)
		repo := &mockEmailConfigRepo{findByTenantIDFn: func(int64) (*EmailConfig, error) {
			return &EmailConfig{TenantID: 7, Provider: "smtp", Host: "old.example.com", PasswordEncrypted: "stored-ciphertext"}, nil
		}}
		svc := must(NewEmailConfigService(repo, nil, rec))

		_, err := svc.Update(context.Background(), 7, "smtp", "new.example.com", 587, "", "", "a@example.com", "", "", "", "", nil)
		require.NoError(t, err)

		require.Len(t, logs.entries, 1)
		c := changes(t, logs.entries[0])
		assert.Equal(t, "old.example.com", c["before"]["host"])
		assert.Equal(t, "new.example.com", c["after"]["host"])
		assert.Equal(t, false, c["after"]["password_changed"])
		assert.NotContains(t, logs.entries[0].Changes, "stored-ciphertext")
	})

	t.Run("a failed save records nothing", func(t *testing.T) {
		rec, logs := testAudit(t)
		repo := &mockEmailConfigRepo{createOrUpdateFn: func(*EmailConfig) (*EmailConfig, error) { return nil, errors.New("db down") }}
		svc := must(NewEmailConfigService(repo, nil, rec))

		_, err := svc.Update(context.Background(), 7, "smtp", "h", 25, "", "", "a@example.com", "", "", "", "", nil)
		require.Error(t, err)
		assert.Empty(t, logs.entries)
	})
}

func TestSMSConfigService_Update_RecordsAudit(t *testing.T) {
	t.Run("records the change and never the auth token", func(t *testing.T) {
		rec, logs := testAudit(t)
		repo := &mockSMSConfigRepo{findByTenantIDFn: func(int64) (*SMSConfig, error) {
			return &SMSConfig{TenantID: 3, Provider: "twilio", FromNumber: "+15550000000"}, nil
		}}
		svc := must(NewSMSConfigService(repo, nil, rec))

		_, err := svc.Update(context.Background(), 3, SMSConfigInput{Provider: "twilio", AccountSID: "AC123", AuthToken: "tok-secret-value", FromNumber: "+15551111111"})
		require.NoError(t, err)

		require.Len(t, logs.entries, 1)
		e := logs.entries[0]
		assert.Equal(t, int64(3), e.TenantID)
		assert.Equal(t, "sms_config.update", e.Action)
		assert.Equal(t, "sms_config", e.ResourceType)
		assert.NotContains(t, e.Changes, "tok-secret-value")
		c := changes(t, e)
		assert.Equal(t, "+15550000000", c["before"]["from_number"])
		assert.Equal(t, "+15551111111", c["after"]["from_number"])
		assert.Equal(t, true, c["after"]["auth_token_changed"])
	})

	t.Run("a failed save records nothing", func(t *testing.T) {
		rec, logs := testAudit(t)
		repo := &mockSMSConfigRepo{createOrUpdateFn: func(*SMSConfig) (*SMSConfig, error) { return nil, errors.New("db down") }}
		svc := must(NewSMSConfigService(repo, nil, rec))

		_, err := svc.Update(context.Background(), 3, SMSConfigInput{Provider: "twilio", AccountSID: "AC1", AuthToken: "tok", FromNumber: "+1555"})
		require.Error(t, err)
		assert.Empty(t, logs.entries)
	})
}
