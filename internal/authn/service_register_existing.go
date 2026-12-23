package authn

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"github.com/maintainerd/maintainerd-auth/internal/platform/logging"
	"github.com/maintainerd/maintainerd-auth/internal/platform/valid"
)

// WithRegisterMailer sets the mailer the "you already have an account" notice
// goes through; without one it is not sent (AUN-027).
func WithRegisterMailer(m *email.Mailer) RegisterServiceOption {
	return func(s *registerService) { s.mailer = m }
}

// availableUsername returns base when no user of the tenant has it, otherwise
// base with a short random suffix, so two people with the same email local part
// can both sign up without asking either for a username (AUN-023).
func (s *registerService) availableUsername(ctx context.Context, base string, tenantID int64) (string, error) {
	candidate := base
	for range 5 {
		taken, err := s.userRepo.FindByUsernameAndTenantID(ctx, candidate, tenantID)
		if err != nil {
			return "", err
		}
		if taken == nil {
			return candidate, nil
		}
		candidate = valid.WithUsernameSuffix(base)
	}
	return "", apperror.NewConflict("could not allocate a username, try again")
}

const (
	existingAccountSubject = "You already have an account"
	existingAccountHTML    = "<p>Someone tried to create an account with this email address, but you already have one.</p>" +
		"<p>If it was you, sign in with your email and password. If you have forgotten the password, use <strong>Forgot password</strong> on the sign-in page.</p>" +
		"<p>If it was not you, you can ignore this message: your account was not changed.</p>"
	existingAccountPlain = "Someone tried to create an account with this email address, but you already have one.\n\n" +
		"If it was you, sign in with your email and password. If you have forgotten the password, use \"Forgot password\" on the sign-in page.\n\n" +
		"If it was not you, you can ignore this message: your account was not changed.\n"
)

// notifyExistingAccount mails the owner of an address that was just used to
// sign up again, in place of the 409 that told the caller the address is taken
// (AUN-027). It is dispatched off the request path, like the reset mail: the
// caller learns nothing from delivery, and waiting on it would be the one
// timing difference between a new address and a known one.
func (s *registerService) notifyExistingAccount(ctx context.Context, owner *User) {
	if owner == nil || owner.Email == "" {
		return
	}
	sendCtx := context.WithoutCancel(ctx)
	to, ownerTenant := owner.Email, owner.TenantID
	forgotPasswordDispatch(func() {
		err := email.SendEmail(sendCtx, s.mailer, email.SendEmailParams{
			TenantID:  ownerTenant,
			To:        to,
			Subject:   existingAccountSubject,
			BodyHTML:  existingAccountHTML,
			BodyPlain: existingAccountPlain,
		})
		if err != nil {
			slog.Warn("failed to send the existing-account notice", "email", logging.Sanitize(to), "err", fmt.Sprint(err))
		}
	})
}
