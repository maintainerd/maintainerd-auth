package email

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type checkConfigs struct {
	own, system *Config
	ownErr      error
	systemErr   error
}

func (f checkConfigs) ActiveConfig(context.Context, int64) (*Config, error) { return f.own, f.ownErr }
func (f checkConfigs) SystemConfig(context.Context) (*Config, error)        { return f.system, f.systemErr }

// TEN-030: CheckConfigured says "not set up" before anything is created.
func TestCheckConfigured(t *testing.T) {
	ctx := context.Background()
	boom := errors.New("db down")

	assert.NoError(t, CheckConfigured(ctx, nil, 1), "a nil mailer is no delivery by design")
	assert.ErrorIs(t, CheckConfigured(ctx, NewMailer(nil, nil, nil), 1), ErrNotConfigured)
	assert.ErrorIs(t, CheckConfigured(ctx, NewMailer(checkConfigs{}, nil, nil), 1), ErrNotConfigured)
	assert.NoError(t, CheckConfigured(ctx, NewMailer(checkConfigs{own: &Config{}}, nil, nil), 1))
	assert.NoError(t, CheckConfigured(ctx, NewMailer(checkConfigs{system: &Config{}}, nil, nil), 1), "the system config is the fallback")

	err := CheckConfigured(ctx, NewMailer(checkConfigs{ownErr: boom}, nil, nil), 1)
	require.ErrorIs(t, err, boom)
	assert.NotErrorIs(t, err, ErrNotConfigured, "a failed lookup is not 'not configured'")
	err = CheckConfigured(ctx, NewMailer(checkConfigs{systemErr: boom}, nil, nil), 1)
	require.ErrorIs(t, err, boom)
}
