package sms

import (
	"context"
	"log/slog"

	"github.com/maintainerd/maintainerd-auth/internal/platform/logging"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
)

// OTPMessage is a one-time code on its way to a phone.
type OTPMessage struct {
	TenantID int64
	Phone    string
	Code     string
	// Template is the SMS template to render; Fallback is the sentence sent
	// before the code when the template cannot be rendered.
	Template string
	Fallback string
	// Purpose names the flow in the log.
	Purpose string
}

// SendOTP renders and sends a one-time code through provider, the result of a
// provider lookup together with its error. A missing or failing provider is
// logged and answered with security.OTPUndelivered (AUN-033).
func SendOTP(ctx context.Context, messenger *Messenger, provider Provider, providerErr error, m OTPMessage) error {
	attrs := []any{"purpose", m.Purpose, "phone", logging.Sanitize(m.Phone), "otp", security.RedactedOTP(m.Code)}
	if providerErr != nil {
		slog.WarnContext(ctx, "SMS provider init failed; code not delivered", append(attrs, "error", providerErr)...)
		return security.OTPUndelivered()
	}
	if provider == nil {
		slog.WarnContext(ctx, "no SMS provider configured; code not delivered", attrs...)
		return security.OTPUndelivered()
	}
	text, err := RenderTemplate(ctx, messenger, m.Template, m.TenantID, struct{ OTP string }{OTP: m.Code})
	if err != nil {
		slog.WarnContext(ctx, "SMS template render failed, using fallback", "error", err)
		text = m.Fallback + m.Code
	}
	if err := provider.Send(ctx, m.Phone, text); err != nil {
		slog.ErrorContext(ctx, "SMS code send failed", append(attrs, "error", err)...)
		return security.OTPUndelivered()
	}
	return nil
}
