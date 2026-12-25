package authn

import (
	"context"
	"net/url"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/branding"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"github.com/maintainerd/maintainerd-auth/internal/platform/signedurl"
	"github.com/maintainerd/maintainerd-auth/internal/setup/seeder/emailtemplate"
)

// PLT-024: the link in the plain-text part of the seeded reset and sign-in
// emails is the signed link itself. These senders had their own renderer, which
// wrote "&amp;" for "&", so the link failed verification.
func TestEmailLinks_PlainTextLinkVerifies(t *testing.T) {
	var sent email.SendEmailParams
	orig := email.SendEmail
	t.Cleanup(func() { email.SendEmail = orig })
	email.SendEmail = func(_ context.Context, _ *email.Mailer, p email.SendEmailParams) error { sent = p; return nil }
	seeded := func(html, plain string) *mockEmailTemplateRepo {
		return &mockEmailTemplateRepo{findByNameFn: func(string) (*branding.EmailTemplate, error) {
			return &branding.EmailTemplate{Subject: "s", BodyHTML: html, BodyPlain: &plain}, nil
		}}
	}
	reset := &forgotPasswordService{emailTemplateRepo: seeded(emailtemplate.ForgotPasswordEmailHTML, emailtemplate.ForgotPasswordEmailPlain)}
	magic := &magicLinkService{emailTemplateRepo: seeded(emailtemplate.MagicLinkEmailHTML, emailtemplate.MagicLinkEmailPlain)}

	for name, tc := range map[string]struct {
		send    func() error
		purpose string
	}{
		"password reset": {func() error {
			return reset.sendPasswordResetEmail(context.Background(), "u@example.com", "tok", buildActiveClient(), false, nil)
		}, signedurl.PurposeResetPassword},
		"magic link": {func() error {
			return magic.sendMagicLinkEmail(context.Background(), "u@example.com", "tok", buildActiveClient(), false, nil)
		}, signedurl.PurposeMagicLink},
	} {
		t.Run(name, func(t *testing.T) {
			require.NoError(t, tc.send())
			link, err := url.Parse(regexp.MustCompile(`https?://\S+`).FindString(sent.BodyPlain))
			require.NoError(t, err)
			params, err := signedurl.ValidateSignedURL(tc.purpose, link.Query())
			require.NoError(t, err, sent.BodyPlain)
			assert.Equal(t, "tok", params["token"])
			assert.NotContains(t, sent.BodyHTML, `<img`, "no logo is configured, so no broken image")
		})
	}
}

// A template neither the tenant nor the system tenant has is an error, not a
// nil dereference in the background send.
func TestEmailLinks_MissingTemplateIsAnError(t *testing.T) {
	none := &mockEmailTemplateRepo{findByNameFn: func(string) (*branding.EmailTemplate, error) { return nil, nil }}
	svc := &forgotPasswordService{emailTemplateRepo: none}
	err := svc.sendPasswordResetEmail(context.Background(), "u@example.com", "tok", buildActiveClient(), false, nil)
	require.ErrorIs(t, err, email.ErrTemplateNotFound)
}
