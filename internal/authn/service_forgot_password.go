package authn

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"html/template"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/branding"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/platform/signedurl"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/codes"
	"gorm.io/gorm"
)

type ForgotPasswordService interface {
	SendPasswordResetEmail(ctx context.Context, email string, clientID, providerID *string, isInternal bool) (*ForgotPasswordResponseDTO, error)
}

// The generic "if an account with that email exists…" body is only as good as
// the time it takes to produce. An unknown address used to return as soon as the
// user lookup missed, while a known one first revoked N old tokens, inserted a
// new one, rendered a template and then blocked on a SYNCHRONOUS SMTP round
// trip. Hundreds of milliseconds to several seconds of difference turns the
// endpoint into a reliable account-enumeration oracle regardless of what the
// body says.
//
// Two changes close it, and both are needed: the SMTP work moves off the request
// path (it is the dominant, seconds-scale term and cannot be matched by a
// not-found path that has nothing to send), and every response is then padded to
// a common floor so the remaining DB-shaped difference is not observable either.
var (
	// forgotPasswordDispatch runs the reset-email send. Overridden in tests to
	// run inline so assertions on the send are deterministic.
	forgotPasswordDispatch = func(fn func()) { go fn() }
	// forgotPasswordMinDuration is the floor every response is padded to.
	forgotPasswordMinDuration = 250 * time.Millisecond
	// forgotPasswordSince and forgotPasswordSleep are the clock of the floor;
	// tests replace them so the floor is asserted as awaited, not measured.
	forgotPasswordSince = time.Since
	forgotPasswordSleep = time.Sleep
)

type forgotPasswordService struct {
	db                *gorm.DB
	userRepo          UserRepository
	userTokenRepo     UserTokenRepository
	clientRepo        ClientRepository
	tenants           TenantResolver
	emailTemplateRepo branding.EmailTemplateRepository
	mailer            *email.Mailer
}

// ForgotPasswordServiceDeps are the collaborators of the forgot-password service.
type ForgotPasswordServiceDeps struct {
	DB                *gorm.DB
	UserRepo          UserRepository
	UserTokenRepo     UserTokenRepository
	ClientRepo        ClientRepository
	Tenants           TenantResolver
	EmailTemplateRepo branding.EmailTemplateRepository
	// Mailer delivers the reset mail; nil sends nothing.
	Mailer *email.Mailer
}

func NewForgotPasswordService(d ForgotPasswordServiceDeps) ForgotPasswordService {
	return &forgotPasswordService{
		db:                d.DB,
		userRepo:          d.UserRepo,
		userTokenRepo:     d.UserTokenRepo,
		clientRepo:        d.ClientRepo,
		tenants:           d.Tenants,
		emailTemplateRepo: d.EmailTemplateRepo,
		mailer:            d.Mailer,
	}
}

func (s *forgotPasswordService) SendPasswordResetEmail(ctx context.Context, email string, clientID, tenantID *string, isInternal bool) (*ForgotPasswordResponseDTO, error) {
	ctx, span := tracer.Start(ctx, "forgotPassword.sendResetEmail")
	defer span.End()

	// Pad every exit — including the error returns below — to a common floor so
	// the response time carries no signal about whether the address exists.
	defer padToMinDuration(time.Now())

	var user *User
	var Client *Client
	var resetToken string
	var linkTenantID *string

	err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		var txErr error
		switch {
		case clientID != nil && tenantID != nil && !isInternal:
			// Compatibility for already-issued legacy links.
			Client, txErr = s.clientRepo.FindByClientIDAndIdentityProvider(txCtx, *clientID, *tenantID)
		case publicAuthSurfaceFromContext(txCtx):
			Client, txErr = resolvePublicClient(txCtx, s.tenants, s.clientRepo, clientID, tenantID)
			linkTenantID = tenantID
		case clientID != nil:
			Client, txErr = s.clientRepo.FindByIdentifier(txCtx, *clientID)
		case tenantID != nil:
			Client, txErr = resolveClient(txCtx, s.clientRepo, nil, tenantID)
		default:
			Client, txErr = s.clientRepo.FindSystem(txCtx)
		}
		if txErr != nil {
			return apperror.NewInternal("failed to find auth client", txErr)
		}
		if Client == nil {
			// No client/tenant context → cannot scope the lookup; respond
			// generically without revealing anything.
			return nil
		}

		// Find user by email, scoped to the client's tenant (users are
		// tenant-isolated, so the same email may exist in other tenants).
		user, txErr = s.userRepo.FindByEmailAndTenantID(txCtx, email, clientTenantID(Client))
		if txErr != nil {
			// Don't reveal if email exists or not for security
			return nil //nolint:nilerr // anti-enumeration: a failed lookup answers like an unknown address
		}
		if user == nil {
			// Don't reveal if email exists or not for security
			return nil
		}

		// Check if user is active
		if user.Status != shared.StatusActive {
			// Don't reveal if user is inactive for security. Cleared as well:
			// the mail below goes to whoever is still in `user` (AUN-028), and an
			// account that may not sign in is not sent credential mail.
			user = nil
			return nil
		}

		// Revoke any existing password reset tokens for this user
		existingTokens, txErr := s.userTokenRepo.FindByUserIDAndTokenType(txCtx, user.UserID, shared.TokenTypePasswordReset)
		if txErr != nil {
			return apperror.NewInternal("failed to find existing tokens", txErr)
		}
		for _, token := range existingTokens {
			if txErr := s.userTokenRepo.RevokeByUUID(txCtx, token.UserTokenUUID); txErr != nil {
				return apperror.NewInternal("failed to revoke existing token", txErr)
			}
		}

		// Generate secure reset token
		resetToken = generateSecureToken(32)

		// Create password reset token (expires in 1 hour)
		expiresAt := time.Now().Add(1 * time.Hour)
		userToken := &UserToken{
			UserID:    user.UserID,
			TokenType: shared.TokenTypePasswordReset,
			Token:     hashUserBearerToken(resetToken),
			ExpiresAt: &expiresAt,
		}
		_, txErr = s.userTokenRepo.Create(txCtx, userToken)
		if txErr != nil {
			return apperror.NewInternal("failed to create reset token", txErr)
		}

		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "transaction failed")
		return nil, err
	}

	// Always send success response for security (don't reveal if email exists)
	response := &ForgotPasswordResponseDTO{
		Message: "If an account with that email exists, we've sent a password reset link to it.",
		Success: true,
	}

	// Only send email if user was found (user will be nil if not found due to security)
	//
	// Dispatched off the request path: the caller learns nothing from a delivery
	// failure anyway (it is logged, never surfaced), so blocking on SMTP buys no
	// information and leaks the one timing difference that matters. The context is
	// detached from the request so the send survives the response being written.
	if user != nil {
		sendCtx := context.WithoutCancel(ctx)
		toEmail, userUUID := user.Email, user.UserUUID.String()
		forgotPasswordDispatch(func() {
			if err := s.sendPasswordResetEmail(sendCtx, toEmail, resetToken, Client, isInternal, linkTenantID); err != nil {
				// authevent.Log error but don't reveal it to user for security
				security.LogSecurityEvent(security.SecurityEvent{
					EventType: "password_reset_email_failure",
					UserID:    userUUID,
					Details:   fmt.Sprintf("Failed to send password reset email: %v", err),
					Severity:  "HIGH",
					Timestamp: time.Now(),
				})
			}
		})
	}

	span.SetStatus(codes.Ok, "")
	return response, nil
}

// padToMinDuration blocks until forgotPasswordMinDuration has elapsed since
// start. A no-op once the work already took longer.
func padToMinDuration(start time.Time) {
	if remaining := forgotPasswordMinDuration - forgotPasswordSince(start); remaining > 0 {
		forgotPasswordSleep(remaining)
	}
}

// generateSecureToken generates a cryptographically secure random token.
// rand.Read always succeeds in Go 1.24+ (see go.dev/issue/66821).
func generateSecureToken(length int) string {
	bytes := make([]byte, length)
	_, _ = rand.Read(bytes)
	return hex.EncodeToString(bytes)
}

func (s *forgotPasswordService) sendPasswordResetEmail(ctx context.Context, to, resetToken string, Client *Client, isInternal bool, linkTenantID *string) error {
	var templateEntity *branding.EmailTemplate
	var err error
	templateEntity, err = s.emailTemplateRepo.FindByNameAndTenantID(ctx, "user:password:reset", clientTenantID(Client))
	if err != nil || templateEntity == nil {
		templateEntity, err = s.emailTemplateRepo.FindByName(ctx, "user:password:reset")
	}
	if err != nil {
		return apperror.NewInternal("failed to fetch password reset email template", err)
	}

	// Create signed URL for password reset
	baseURL := fmt.Sprintf("%s/api/v1/reset-password", config.AppPublicHostname)
	params := map[string]string{"token": resetToken}
	if isInternal {
		if linkTenantID != nil && *linkTenantID != "" {
			params["tenant_id"] = *linkTenantID
		} else if Client.IdentityProvider != nil && Client.IdentityProvider.Tenant != nil {
			params["tenant_id"] = Client.IdentityProvider.Tenant.Identifier
		} else {
			return apperror.NewInternal("failed to resolve tenant for reset link", nil)
		}
	} else if linkTenantID != nil && *linkTenantID != "" {
		params["tenant_id"] = *linkTenantID
	} else {
		params["client_id"] = *Client.Identifier
	}
	// Signed with the rest, so the link cannot be pointed at another request;
	// resuming it still needs this browser's binding cookie.
	if requestID := resetLinkRequestIDFromContext(ctx); requestID != "" {
		params["request_id"] = requestID
	}
	signedAPIURL, err := signedurl.GenerateSignedURL(signedurl.PurposeResetPassword, baseURL, params, 1*time.Hour)
	if err != nil {
		return apperror.NewInternal("failed to create signed URL", err)
	}

	// Derive the frontend host per-tenant: regular tenants live on their
	// subdomain, the system tenant on the bare host. Internal resets go to
	// the console surface, public ones to the identity surface.
	surface := shared.FrontendSurfaceIdentity
	if isInternal {
		surface = shared.FrontendSurfaceConsole
	}
	linkTenantName := ""
	linkTenantIsSystem := true
	if Client.IdentityProvider != nil && Client.IdentityProvider.Tenant != nil {
		linkTenantName = Client.IdentityProvider.Tenant.Name
		linkTenantIsSystem = Client.IdentityProvider.Tenant.IsSystem
	}
	frontendBaseURL := shared.FrontendURL(surface, linkTenantName, linkTenantIsSystem, "/reset-password")
	resetURL, err := signedurl.ConvertToFrontendURL(signedAPIURL, frontendBaseURL)
	if err != nil {
		return apperror.NewInternal("failed to convert to frontend URL", err)
	}

	// Prepare data for the template
	data := struct {
		ResetURL string
		LogoURL  string
	}{
		ResetURL: resetURL,
		LogoURL:  email.GetLogoURL(ctx, s.mailer, clientTenantID(Client)),
	}

	// Parse HTML template
	tmpl, err := template.New("reset_html").Parse(templateEntity.BodyHTML)
	if err != nil {
		return apperror.NewInternal("failed to parse HTML reset template", err)
	}
	var bodyHTML bytes.Buffer
	if err := tmpl.Execute(&bodyHTML, data); err != nil {
		return apperror.NewInternal("failed to execute HTML reset template", err)
	}

	// Parse plain-text template if available
	var bodyPlainStr string
	if templateEntity.BodyPlain != nil {
		tmplPlain, err := template.New("reset_plain").Parse(*templateEntity.BodyPlain)
		if err != nil {
			return apperror.NewInternal("failed to parse plain reset template", err)
		}
		var bodyPlain bytes.Buffer
		if err := tmplPlain.Execute(&bodyPlain, data); err != nil {
			return apperror.NewInternal("failed to execute plain reset template", err)
		}
		bodyPlainStr = bodyPlain.String()
	}

	// Send email
	return email.SendEmail(ctx, s.mailer, email.SendEmailParams{
		// Without this the provider lookup runs with tenant 0, misses, and falls
		// back to the SYSTEM tenant's SMTP config — so a tenant's password-reset
		// mail would go out through another tenant's server and From address.
		TenantID:  clientTenantID(Client),
		To:        to,
		Subject:   templateEntity.Subject,
		BodyHTML:  bodyHTML.String(),
		BodyPlain: bodyPlainStr,
	})
}
