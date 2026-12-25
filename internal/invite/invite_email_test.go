package invite

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/branding"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"github.com/maintainerd/maintainerd-auth/internal/setup/seeder/emailtemplate"
)

type inviteTemplate struct {
	branding.EmailTemplateRepository
	template branding.EmailTemplate
}

func (s inviteTemplate) FindByNameAndTenantID(context.Context, string, int64) (*branding.EmailTemplate, error) {
	return &s.template, nil
}

// ARC-005: the invite shows the tenant's logo like every other email (it never
// set one, so each showed a broken image), and a plain part keeps the link.
func TestSendInviteEmail_LogoAndPlainLink(t *testing.T) {
	var sent email.SendEmailParams
	orig := email.SendEmail
	t.Cleanup(func() { email.SendEmail = orig })
	email.SendEmail = func(_ context.Context, _ *email.Mailer, p email.SendEmailParams) error { sent = p; return nil }
	plain := "Join: {{.InviteURL}}"
	send := func(cfg *email.Config) {
		svc := &inviteService{
			mailer:            email.NewMailer(stubDelivery{own: cfg}, nil, nil),
			emailTemplateRepo: inviteTemplate{template: branding.EmailTemplate{BodyHTML: emailtemplate.InviteEmailHTML, BodyPlain: &plain}},
		}
		require.NoError(t, svc.sendInviteEmail(context.Background(), 7, "u@example.com", "https://id.example.com/invite?a=1&b=2"))
	}

	send(&email.Config{LogoURL: "https://cdn.example.com/logo.png"})
	assert.Contains(t, sent.BodyHTML, `<img src="https://cdn.example.com/logo.png"`)
	assert.Equal(t, "Join: https://id.example.com/invite?a=1&b=2", sent.BodyPlain)

	send(&email.Config{})
	assert.NotContains(t, sent.BodyHTML, "<img")
}
