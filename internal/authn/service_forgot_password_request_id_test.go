package authn

import (
	"context"
	"html"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/branding"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// UIX-106: a reset started from a relying party's sign-in carries its pending
// authorize request_id in the signed link, so signing in after the reset
// returns to that application instead of the identity account page.
func TestSendPasswordResetEmail_CarriesRequestID(t *testing.T) {
	var body string
	orig := email.SendEmail
	t.Cleanup(func() { email.SendEmail = orig })
	email.SendEmail = func(_ context.Context, _ *gorm.DB, p email.SendEmailParams) error {
		body = html.UnescapeString(p.BodyHTML)
		return nil
	}
	svc := &forgotPasswordService{emailTemplateRepo: &mockEmailTemplateRepo{
		findByNameFn: func(string) (*branding.EmailTemplate, error) {
			return &branding.EmailTemplate{Subject: "Reset", BodyHTML: `{{.ResetURL}}`}, nil
		},
	}}

	const requestID = "0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b"
	ctx := contextWithResetLinkRequestID(context.Background(), requestID)
	require.NoError(t, svc.sendPasswordResetEmail(ctx, "u@example.com", "tok", buildActiveClient(), false, nil))
	assert.Contains(t, body, "request_id="+requestID)

	require.NoError(t, svc.sendPasswordResetEmail(context.Background(), "u@example.com", "tok", buildActiveClient(), false, nil))
	assert.NotContains(t, body, "request_id=")
}

func TestForgotPasswordRequestDTO_RequestIDMustBeUUID(t *testing.T) {
	assert.Error(t, (&ForgotPasswordRequestDTO{Email: "u@example.com", RequestID: "not-a-uuid"}).Validate())
	assert.NoError(t, (&ForgotPasswordRequestDTO{Email: "u@example.com", RequestID: "0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b"}).Validate())
}
