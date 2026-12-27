package sms

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeProvider struct {
	to, body string
	err      error
}

func (f *fakeProvider) Send(_ context.Context, to, body string) error {
	f.to, f.body = to, body
	return f.err
}

func TestSendOTP(t *testing.T) {
	msg := OTPMessage{TenantID: 7, Phone: "+15550001111", Code: "123456", Template: "sms:mfa:enroll", Fallback: "Your code is: ", Purpose: "test"}
	rendered := NewMessenger(nil, &fakeTemplates{messages: map[string]string{"sms:mfa:enroll": "Code {{.OTP}}"}}, nil)
	unrendered := NewMessenger(nil, &fakeTemplates{err: errors.New("no templates")}, nil)

	t.Run("sends the rendered template", func(t *testing.T) {
		p := &fakeProvider{}
		require.NoError(t, SendOTP(context.Background(), rendered, p, nil, msg))
		assert.Equal(t, "+15550001111", p.to)
		assert.Equal(t, "Code 123456", p.body)
	})
	t.Run("falls back to a plain sentence", func(t *testing.T) {
		p := &fakeProvider{}
		require.NoError(t, SendOTP(context.Background(), unrendered, p, nil, msg))
		assert.Contains(t, p.body, "123456")
	})
	t.Run("says so when nothing was sent", func(t *testing.T) {
		assert.Error(t, SendOTP(context.Background(), rendered, nil, nil, msg))
		assert.Error(t, SendOTP(context.Background(), rendered, nil, errors.New("bad config"), msg))
		assert.Error(t, SendOTP(context.Background(), rendered, &fakeProvider{err: errors.New("refused")}, nil, msg))
	})
}
