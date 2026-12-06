package email

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// IDP-005/IDP-022: a security-relevant change mails the account holder; with no
// template the built-in message goes out, and an account with no email is skipped.
func TestSendSecurityNotice(t *testing.T) {
	orig := SendEmail
	t.Cleanup(func() { SendEmail = orig })
	var sent []SendEmailParams
	SendEmail = func(_ context.Context, _ *gorm.DB, p SendEmailParams) error {
		sent = append(sent, p)
		return nil
	}

	SendSecurityNotice(context.Background(), nil, nil, 7, " ", NoticePasswordChanged)
	assert.Empty(t, sent, "no address, no mail")

	SendSecurityNotice(context.Background(), nil, nil, 7, "owner@example.com", NoticeMFARemoved)
	require.Len(t, sent, 1)
	assert.Equal(t, int64(7), sent[0].TenantID)
	assert.Equal(t, "owner@example.com", sent[0].To)
	assert.Equal(t, "Security alert for your account", sent[0].Subject)
	assert.Contains(t, sent[0].BodyPlain, NoticeMFARemoved)
	assert.Contains(t, sent[0].BodyHTML, NoticeMFARemoved)
}
