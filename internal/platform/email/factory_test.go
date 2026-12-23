package email

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeConfigs is a ConfigSource: own holds per-tenant active configs, system is
// the system tenant's.
type fakeConfigs struct {
	own       map[int64]*Config
	system    *Config
	ownErr    error
	systemErr error
}

func (f *fakeConfigs) ActiveConfig(_ context.Context, tenantID int64) (*Config, error) {
	return f.own[tenantID], f.ownErr
}

func (f *fakeConfigs) SystemConfig(context.Context) (*Config, error) { return f.system, f.systemErr }

func TestNewProviderFromConfig(t *testing.T) {
	ctx := context.Background()
	sys := &Config{TenantID: 1, Provider: "smtp", Host: "sys.example.com", Port: 587, FromAddress: "sys@example.com"}
	own := &Config{TenantID: 7, Provider: "", Host: "own.example.com", Port: 465, FromAddress: "own@example.com", Encryption: "ssl"}

	t.Run("own config wins", func(t *testing.T) {
		p, err := NewProviderFromConfig(ctx, NewMailer(&fakeConfigs{own: map[int64]*Config{7: own}, system: sys}, nil, nil), 7)
		require.NoError(t, err)
		assert.Equal(t, "own.example.com", p.(*smtpProvider).host)
	})
	t.Run("falls back to the system tenant", func(t *testing.T) {
		p, err := NewProviderFromConfig(ctx, NewMailer(&fakeConfigs{system: sys}, nil, nil), 7)
		require.NoError(t, err)
		assert.Equal(t, "sys.example.com", p.(*smtpProvider).host)
	})
	t.Run("no config anywhere", func(t *testing.T) {
		_, err := NewProviderFromConfig(ctx, NewMailer(&fakeConfigs{}, nil, nil), 7)
		require.EqualError(t, err, "email: no active email_config for tenant 7 or system tenant")
	})
	t.Run("system lookup fails", func(t *testing.T) {
		_, err := NewProviderFromConfig(ctx, NewMailer(&fakeConfigs{systemErr: errors.New("down")}, nil, nil), 7)
		require.EqualError(t, err, "email: no active email_config for tenant 7 or system tenant")
	})
	t.Run("own lookup fails", func(t *testing.T) {
		boom := errors.New("down")
		_, err := NewProviderFromConfig(ctx, NewMailer(&fakeConfigs{ownErr: boom, system: sys}, nil, nil), 7)
		require.ErrorIs(t, err, boom)
		assert.Contains(t, err.Error(), "email: lookup config for tenant 7")
	})
	t.Run("nil mailer or source", func(t *testing.T) {
		_, err := NewProviderFromConfig(ctx, nil, 7)
		require.Error(t, err)
		_, err = NewProviderFromConfig(ctx, NewMailer(nil, nil, nil), 7)
		require.Error(t, err)
	})
	t.Run("undecryptable password", func(t *testing.T) {
		bad := *own
		bad.PasswordEncrypted = "not-ciphertext"
		_, err := NewProviderFromConfig(ctx, NewMailer(&fakeConfigs{own: map[int64]*Config{7: &bad}}, nil, nil), 7)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "email: decrypt password")
	})
}

func TestSendEmail(t *testing.T) {
	ctx := context.Background()
	t.Run("nil mailer is a no-op", func(t *testing.T) {
		require.NoError(t, sendEmail(ctx, nil, SendEmailParams{TenantID: 7}))
	})
	t.Run("no config fails", func(t *testing.T) {
		require.Error(t, sendEmail(ctx, NewMailer(&fakeConfigs{}, nil, nil), SendEmailParams{TenantID: 7}))
	})
}

func TestGetLogoURL(t *testing.T) {
	ctx := context.Background()
	assert.Empty(t, GetLogoURL(ctx, nil, 7))
	assert.Empty(t, GetLogoURL(ctx, NewMailer(nil, nil, nil), 7))
	assert.Equal(t, "own.png", GetLogoURL(ctx, NewMailer(&fakeConfigs{own: map[int64]*Config{7: {LogoURL: "own.png"}}, system: &Config{LogoURL: "sys.png"}}, nil, nil), 7))
	assert.Equal(t, "sys.png", GetLogoURL(ctx, NewMailer(&fakeConfigs{own: map[int64]*Config{7: {}}, system: &Config{LogoURL: "sys.png"}}, nil, nil), 7), "an own config without a logo falls back")
	assert.Equal(t, "sys.png", GetLogoURL(ctx, NewMailer(&fakeConfigs{system: &Config{LogoURL: "sys.png"}}, nil, nil), 7))
	assert.Empty(t, GetLogoURL(ctx, NewMailer(&fakeConfigs{ownErr: errors.New("x")}, nil, nil), 7))
}
