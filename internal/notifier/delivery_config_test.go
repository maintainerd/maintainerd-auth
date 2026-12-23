package notifier

import (
	"context"
	"errors"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"github.com/maintainerd/maintainerd-auth/internal/platform/sms"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type fakeSystemTenant struct {
	id  int64
	err error
}

func (f fakeSystemTenant) SystemTenantID(context.Context) (int64, error) { return f.id, f.err }

func TestEmailConfigRepository_FindActiveByTenantID(t *testing.T) {
	db, mock := newMockGormDB(t)
	mock.ExpectQuery(`SELECT .* FROM "email_config" WHERE status = \$1 AND tenant_id = \$2 AND .*deleted_at. IS NULL`).
		WillReturnRows(emailConfigRows())
	expectNotifierSelect(mock, "email_config").WillReturnError(gorm.ErrRecordNotFound)
	expectNotifierSelect(mock, "email_config").WillReturnError(errors.New("db down"))
	repo := NewEmailConfigRepository(db)

	got, err := repo.FindActiveByTenantID(context.Background(), testTenantID)
	require.NoError(t, err)
	require.NotNil(t, got)
	got, err = repo.FindActiveByTenantID(context.Background(), testTenantID)
	require.NoError(t, err)
	assert.Nil(t, got)
	_, err = repo.FindActiveByTenantID(context.Background(), testTenantID)
	require.Error(t, err)
	assertNotifierExpectationsMet(t, mock)
}

func TestSMSConfigRepository_FindActiveByTenantID(t *testing.T) {
	db, mock := newMockGormDB(t)
	mock.ExpectQuery(`SELECT .* FROM "sms_config" WHERE status = \$1 AND tenant_id = \$2 AND .*deleted_at. IS NULL`).
		WillReturnRows(smsConfigRows())
	expectNotifierSelect(mock, "sms_config").WillReturnError(gorm.ErrRecordNotFound)
	expectNotifierSelect(mock, "sms_config").WillReturnError(errors.New("db down"))
	repo := NewSMSConfigRepository(db)

	got, err := repo.FindActiveByTenantID(context.Background(), testTenantID)
	require.NoError(t, err)
	require.NotNil(t, got)
	got, err = repo.FindActiveByTenantID(context.Background(), testTenantID)
	require.NoError(t, err)
	assert.Nil(t, got)
	_, err = repo.FindActiveByTenantID(context.Background(), testTenantID)
	require.Error(t, err)
	assertNotifierExpectationsMet(t, mock)
}

func TestEmailConfigService_DeliveryConfig(t *testing.T) {
	ctx := context.Background()
	enc := "tls"
	cfg := &EmailConfig{TenantID: 7, Provider: "smtp", Host: "h", Port: 587, Username: "u", PasswordEncrypted: "k1:x",
		FromAddress: "a@b", FromName: "A", ReplyTo: "r@b", Encryption: &enc, LogoURL: "logo", TestMode: true}
	repo := &mockEmailConfigRepo{findActiveFn: func(id int64) (*EmailConfig, error) {
		if id == 7 || id == 1 {
			c := *cfg
			c.TenantID = id
			return &c, nil
		}
		return nil, nil
	}}
	newSvc := func(r *mockEmailConfigRepo, t SystemTenantReader) email.ConfigSource {
		return must(NewEmailConfigService(r, t, discardAudit())).(email.ConfigSource)
	}

	t.Run("ActiveConfig maps the row", func(t *testing.T) {
		got, err := newSvc(repo, nil).ActiveConfig(ctx, 7)
		require.NoError(t, err)
		assert.Equal(t, &email.Config{TenantID: 7, Provider: "smtp", Host: "h", Port: 587, Username: "u", PasswordEncrypted: "k1:x",
			FromAddress: "a@b", FromName: "A", ReplyTo: "r@b", Encryption: "tls", LogoURL: "logo"}, got)
	})
	t.Run("a NULL encryption reads as empty", func(t *testing.T) {
		r := &mockEmailConfigRepo{findActiveFn: func(int64) (*EmailConfig, error) { return &EmailConfig{TenantID: 7}, nil }}
		got, err := newSvc(r, nil).ActiveConfig(ctx, 7)
		require.NoError(t, err)
		assert.Empty(t, got.Encryption)
	})
	t.Run("no active config is nil, nil", func(t *testing.T) {
		got, err := newSvc(repo, nil).ActiveConfig(ctx, 8)
		require.NoError(t, err)
		assert.Nil(t, got)
	})
	t.Run("read error", func(t *testing.T) {
		r := &mockEmailConfigRepo{findActiveFn: func(int64) (*EmailConfig, error) { return nil, errors.New("down") }}
		_, err := newSvc(r, nil).ActiveConfig(ctx, 7)
		require.Error(t, err)
	})
	t.Run("SystemConfig reads the system tenant's", func(t *testing.T) {
		got, err := newSvc(repo, fakeSystemTenant{id: 1}).SystemConfig(ctx)
		require.NoError(t, err)
		require.NotNil(t, got)
		assert.Equal(t, int64(1), got.TenantID)
	})
	t.Run("SystemConfig without a tenant reader, a system tenant or on error", func(t *testing.T) {
		got, err := newSvc(repo, nil).SystemConfig(ctx)
		require.NoError(t, err)
		assert.Nil(t, got)
		got, err = newSvc(repo, fakeSystemTenant{}).SystemConfig(ctx)
		require.NoError(t, err)
		assert.Nil(t, got)
		_, err = newSvc(repo, fakeSystemTenant{err: errors.New("down")}).SystemConfig(ctx)
		require.Error(t, err)
	})
}

func TestSMSConfigService_DeliveryConfig(t *testing.T) {
	ctx := context.Background()
	repo := &mockSMSConfigRepo{findActiveFn: func(id int64) (*SMSConfig, error) {
		if id == 7 || id == 1 {
			return &SMSConfig{TenantID: id, Provider: "twilio", AccountSID: "AC", AuthTokenEncrypted: "k1:x", FromNumber: "+1", DailySendLimit: 50}, nil
		}
		return nil, nil
	}}
	newSvc := func(r *mockSMSConfigRepo, t SystemTenantReader) sms.ConfigSource {
		return must(NewSMSConfigService(r, t, discardAudit())).(sms.ConfigSource)
	}

	got, err := newSvc(repo, nil).ActiveConfig(ctx, 7)
	require.NoError(t, err)
	assert.Equal(t, &sms.Config{TenantID: 7, Provider: "twilio", AccountSID: "AC", AuthTokenEncrypted: "k1:x", FromNumber: "+1", DailySendLimit: 50}, got)

	got, err = newSvc(repo, nil).ActiveConfig(ctx, 8)
	require.NoError(t, err)
	assert.Nil(t, got)

	_, err = newSvc(&mockSMSConfigRepo{findActiveFn: func(int64) (*SMSConfig, error) { return nil, errors.New("down") }}, nil).ActiveConfig(ctx, 7)
	require.Error(t, err)

	got, err = newSvc(repo, fakeSystemTenant{id: 1}).SystemConfig(ctx)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, int64(1), got.TenantID)

	got, err = newSvc(repo, nil).SystemConfig(ctx)
	require.NoError(t, err)
	assert.Nil(t, got)
	got, err = newSvc(repo, fakeSystemTenant{}).SystemConfig(ctx)
	require.NoError(t, err)
	assert.Nil(t, got)
	_, err = newSvc(repo, fakeSystemTenant{err: errors.New("down")}).SystemConfig(ctx)
	require.Error(t, err)
}
