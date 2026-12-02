package authn

import (
	"bytes"
	"context"
	"fmt"
	"html/template"
	"strings"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/branding"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/platform/signedurl"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	"gorm.io/gorm"
)

// MagicLinkTokenTTL is how long a magic-link token remains valid.
const MagicLinkTokenTTL = 15 * time.Minute

// MagicLinkTemplateName is the template name registered in the seeder.
const MagicLinkTemplateName = "user:magic_link"

type MagicLinkService interface {
	SendMagicLink(ctx context.Context, email string, clientID, providerID *string, isInternal bool) (*SendMagicLinkResponseDTO, error)
	LoginWithMagicLink(ctx context.Context, token string, clientID, tenantID *string) (*LoginResponseDTO, error)
	SetLoginCoordinator(coordinator MagicLinkLoginCoordinator)
}

type MagicLinkLoginCoordinator interface {
	// EnforcePhoneVerification blocks the login when the tenant requires phone
	// verification and the user's phone is unverified. Magic-link proves email,
	// not phone, so this gate applies here just as it does to password login.
	EnforcePhoneVerification(ctx context.Context, user *User, tenantID int64) error
	MagicLinkMFAChallenge(ctx context.Context, user *User, client *Client) (*LoginResponseDTO, error)
	IssueMagicLinkSession(ctx context.Context, sub string, user *User, client *Client) (*LoginResponseDTO, error)
}

type magicLinkService struct {
	db                   *gorm.DB
	userRepo             UserRepository
	userTokenRepo        UserTokenRepository
	clientRepo           ClientRepository
	userIdentityRepo     UserIdentityRepository
	identityProviderRepo IdentityProviderRepository
	emailTemplateRepo    branding.EmailTemplateRepository
	loginCoordinator     MagicLinkLoginCoordinator
	minter               AccessTokenMinter
}

func (s *magicLinkService) SetLoginCoordinator(coordinator MagicLinkLoginCoordinator) {
	s.loginCoordinator = coordinator
}

func NewMagicLinkService(
	db *gorm.DB,
	userRepo UserRepository,
	userTokenRepo UserTokenRepository,
	clientRepo ClientRepository,
	userIdentityRepo UserIdentityRepository,
	identityProviderRepo IdentityProviderRepository,
	emailTemplateRepo branding.EmailTemplateRepository,
	minter AccessTokenMinter,
) MagicLinkService {
	return &magicLinkService{
		db:                   db,
		userRepo:             userRepo,
		userTokenRepo:        userTokenRepo,
		clientRepo:           clientRepo,
		userIdentityRepo:     userIdentityRepo,
		identityProviderRepo: identityProviderRepo,
		emailTemplateRepo:    emailTemplateRepo,
		minter:               minter,
	}
}

func (s *magicLinkService) SendMagicLink(ctx context.Context, emailAddr string, clientID, tenantID *string, isInternal bool) (*SendMagicLinkResponseDTO, error) {
	return s.sendMagicLink(ctx, emailAddr, clientID, tenantID, isInternal)
}

func (s *magicLinkService) sendMagicLink(ctx context.Context, emailAddr string, clientID, tenantID *string, isInternal bool) (*SendMagicLinkResponseDTO, error) {
	_, span := otel.Tracer("service").Start(ctx, "magicLink.send")
	defer span.End()
	// Same timing floor as forgot password: an unknown address must not answer
	// faster than a known one (AUN-006).
	defer padToMinDuration(time.Now())

	var user *User
	var Client *Client
	var token string
	var linkTenantID *string

	err := s.db.Transaction(func(tx *gorm.DB) error {
		txUserRepo := s.userRepo.WithTx(tx)
		txUserTokenRepo := s.userTokenRepo.WithTx(tx)
		txClientRepo := s.clientRepo.WithTx(tx)

		// Resolve the client: public surface requires client_id; internal/system
		// callers fall back to the tenant default → system client.
		var txErr error
		Client, txErr = resolveClientForContext(ctx, txClientRepo, clientID, tenantID)
		linkTenantID = tenantID
		if txErr != nil {
			return apperror.NewInternal("failed to find auth client", txErr)
		}
		if Client == nil {
			return apperror.NewInternal("auth client not found", nil)
		}

		// Passwordless email sign-in is opt-in per client, and enforced here
		// rather than only hidden in the UI: the endpoint is public, so a client
		// that has not enabled it must not be able to mint a login link by
		// calling directly. Internal/system callers are not the hosted page and
		// keep their existing behaviour.
		if !isInternal && !Client.AllowMagicLink {
			return apperror.NewForbidden("magic-link sign-in is not enabled for this application")
		}

		// Find the user by email within the resolved tenant. An unknown address
		// gets the same generic answer as a known one, so this public endpoint is
		// not an account-existence oracle (AUN-006).
		user, txErr = txUserRepo.FindByEmailAndTenantID(emailAddr, clientTenantID(Client))
		if txErr != nil {
			return apperror.NewInternal("failed to find user", txErr)
		}
		if user == nil {
			return nil
		}

		// Skip if user is inactive — don't reveal status.
		if user.Status != shared.StatusActive {
			user = nil
			return nil
		}

		// Revoke any existing magic-link tokens for this user.
		existingTokens, txErr := txUserTokenRepo.FindByUserIDAndTokenType(user.UserID, shared.TokenTypeMagicLink)
		if txErr != nil {
			return apperror.NewInternal("failed to find existing tokens", txErr)
		}
		for _, t := range existingTokens {
			if txErr := txUserTokenRepo.RevokeByUUID(t.UserTokenUUID); txErr != nil {
				return apperror.NewInternal("failed to revoke existing token", txErr)
			}
		}

		// Generate secure opaque token (32 bytes -> 64 hex chars).
		token = generateSecureToken(32)

		expiresAt := time.Now().Add(MagicLinkTokenTTL)
		if _, txErr := txUserTokenRepo.Create(&UserToken{
			UserID:    user.UserID,
			TokenType: shared.TokenTypeMagicLink,
			Token:     hashUserBearerToken(token),
			ExpiresAt: &expiresAt,
		}); txErr != nil {
			return apperror.NewInternal("failed to create magic link token", txErr)
		}

		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "transaction failed")
		return nil, err
	}

	response := &SendMagicLinkResponseDTO{
		Message: "If an account with that email exists, we've sent a sign-in link to it.",
		Success: true,
	}

	if user != nil && token != "" && Client != nil {
		// Off the request path, like forgot password: SMTP time would otherwise
		// reveal that the address exists.
		sendCtx := context.WithoutCancel(ctx)
		toEmail, userUUID := user.Email, user.UserUUID.String()
		forgotPasswordDispatch(func() {
			if err := s.sendMagicLinkEmail(sendCtx, toEmail, token, Client, isInternal, linkTenantID); err != nil {
				security.LogSecurityEvent(security.SecurityEvent{
					EventType: "magic_link_send_failure",
					UserID:    userUUID,
					Details:   fmt.Sprintf("Failed to send magic link email: %v", err),
					Severity:  "HIGH",
					Timestamp: time.Now(),
				})
			}
		})
	}

	span.SetStatus(codes.Ok, "")
	return response, nil
}

func (s *magicLinkService) LoginWithMagicLink(ctx context.Context, token string, clientID, tenantID *string) (*LoginResponseDTO, error) {
	_, span := otel.Tracer("service").Start(ctx, "magicLink.login")
	defer func() { span.End() }()
	startTime := time.Now()

	token = strings.TrimSpace(token)

	var user *User
	var Client *Client
	var userIdentitySub string

	err := s.db.Transaction(func(tx *gorm.DB) error {
		txUserRepo := s.userRepo.WithTx(tx)
		txUserTokenRepo := s.userTokenRepo.WithTx(tx)
		txClientRepo := s.clientRepo.WithTx(tx)
		txUserIdentityRepo := s.userIdentityRepo.WithTx(tx)

		// Resolve client using the same pattern as login (client_id or tenant_id).
		var txErr error
		Client, txErr = resolvePublicClient(ctx, txClientRepo, clientID, tenantID)
		if txErr != nil || Client == nil ||
			Client.Status != shared.StatusActive ||
			Client.Domain == nil || *Client.Domain == "" ||
			clientTenantID(Client) == 0 {
			return apperror.NewUnauthorized("authentication failed")
		}

		// Find an active, non-revoked magic-link token matching the supplied value.
		var matches []UserToken
		if txErr := tx.Where(
			"token_type = ? AND token = ? AND is_revoked = false",
			shared.TokenTypeMagicLink, hashUserBearerToken(token),
		).Find(&matches).Error; txErr != nil {
			return apperror.NewInternal("failed to find magic link token", txErr)
		}
		if len(matches) == 0 {
			return apperror.NewUnauthorized("invalid or expired sign-in link")
		}
		match := &matches[0]

		if match.ExpiresAt != nil && time.Now().After(*match.ExpiresAt) {
			return apperror.NewUnauthorized("sign-in link has expired")
		}

		// Resolve user.
		user, txErr = txUserRepo.FindByID(match.UserID)
		if txErr != nil || user == nil {
			return apperror.NewUnauthorized("authentication failed")
		}
		if user.TenantID != clientTenantID(Client) {
			return apperror.NewUnauthorized("authentication failed")
		}
		if user.Status != shared.StatusActive {
			return apperror.NewUnauthorized("account is not active")
		}

		// Resolve user identity sub for token issuance.
		userIdentity, txErr := txUserIdentityRepo.FindByUserIDAndClientReachable(user.UserID, Client.ClientID)
		if txErr != nil || userIdentity == nil {
			return apperror.NewUnauthorized("authentication failed")
		}
		userIdentitySub = userIdentity.Sub

		// Single-use: spend this token with a compare-and-set first, so a
		// concurrent request with the same link loses (AUN-010), then revoke
		// any other outstanding magic-link tokens.
		if spent, txErr := txUserTokenRepo.ConsumeByUUID(match.UserTokenUUID); txErr != nil {
			return apperror.NewInternal("failed to consume magic link token", txErr)
		} else if !spent {
			return apperror.NewUnauthorized("this link or code has already been used")
		}
		existingTokens, txErr := txUserTokenRepo.FindByUserIDAndTokenType(user.UserID, shared.TokenTypeMagicLink)
		if txErr != nil {
			return apperror.NewInternal("failed to find existing tokens", txErr)
		}
		for _, t := range existingTokens {
			if txErr := txUserTokenRepo.RevokeByUUID(t.UserTokenUUID); txErr != nil {
				return apperror.NewInternal("failed to revoke magic link token", txErr)
			}
		}

		// Possessing the magic-link implies email ownership; mark verified if not already.
		if !user.IsEmailVerified {
			if _, txErr := txUserRepo.UpdateByID(user.UserID, map[string]any{
				"is_email_verified": true,
				"email_verified_at": time.Now(),
			}); txErr != nil {
				return apperror.NewInternal("failed to update user verification status", txErr)
			}
			user.IsEmailVerified = true
		}

		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "magic link login failed")
		security.LogSecurityEvent(security.SecurityEvent{
			EventType: "magic_link_login_failure",
			ClientID: func() string {
				if clientID != nil {
					return *clientID
				}
				return ""
			}(),
			Timestamp: startTime,
			Details:   fmt.Sprintf("Magic link login failed: %v", err),
			Severity:  "MEDIUM",
		})
		return nil, err
	}

	security.LogSecurityEvent(security.SecurityEvent{
		EventType: "magic_link_login_success",
		UserID:    user.UserUUID.String(),
		ClientID: func() string {
			if clientID != nil {
				return *clientID
			}
			return ""
		}(),
		Timestamp: startTime,
		Details:   fmt.Sprintf("Successful magic link login for user %s", user.Username),
	})

	span.SetStatus(codes.Ok, "")
	if s.loginCoordinator != nil {
		tenantID := clientTenantID(Client)
		// Magic-link proved email above; it does not prove phone, so honor the
		// tenant's require_phone_verification gate before issuing anything.
		if err := s.loginCoordinator.EnforcePhoneVerification(ctx, user, tenantID); err != nil {
			return nil, err
		}
		mfaResponse, mfaErr := s.loginCoordinator.MagicLinkMFAChallenge(ctx, user, Client)
		if mfaErr != nil || mfaResponse != nil {
			return mfaResponse, mfaErr
		}
		return s.loginCoordinator.IssueMagicLinkSession(ctx, userIdentitySub, user, Client)
	}
	// No coordinator means no session store, and a login token with no `sid`
	// cannot be revoked and is rejected by the session middleware. Fail closed
	// rather than hand back a credential that dies on the next request.
	return nil, apperror.NewInternal("magic link login is not fully configured", nil)
}

func (s *magicLinkService) sendMagicLinkEmail(ctx context.Context, to, token string, Client *Client, isInternal bool, linkTenantID *string) error {
	var templateEntity *branding.EmailTemplate
	var err error
	templateEntity, err = s.emailTemplateRepo.FindByNameAndTenantID(MagicLinkTemplateName, clientTenantID(Client))
	if err != nil || templateEntity == nil {
		templateEntity, err = s.emailTemplateRepo.FindByName(MagicLinkTemplateName)
	}
	if err != nil {
		return apperror.NewInternal("failed to fetch magic link email template", err)
	}

	// Build a signed API URL that the frontend forwards to the verify endpoint.
	baseURL := fmt.Sprintf("%s/api/v1/magic-link/verify", config.AppPublicHostname)
	params := map[string]string{"token": token}
	if isInternal {
		if linkTenantID != nil && *linkTenantID != "" {
			params["tenant_id"] = *linkTenantID
		} else if Client.IdentityProvider != nil && Client.IdentityProvider.Tenant != nil {
			params["tenant_id"] = Client.IdentityProvider.Tenant.Name
		} else {
			return apperror.NewInternal("failed to resolve tenant for magic link", nil)
		}
	} else if linkTenantID != nil && *linkTenantID != "" {
		params["tenant_id"] = *linkTenantID
	} else {
		params["client_id"] = *Client.Identifier
	}
	signedAPIURL, err := signedurl.GenerateSignedURL(baseURL, params, MagicLinkTokenTTL)
	if err != nil {
		return apperror.NewInternal("failed to create signed URL", err)
	}

	// Derive the frontend host per-tenant: regular tenants live on their
	// subdomain, the system tenant on the bare host. Internal magic links go to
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
	frontendBaseURL := shared.FrontendURL(surface, linkTenantName, linkTenantIsSystem, "/magic-link")
	magicLinkURL, err := signedurl.ConvertToFrontendURL(signedAPIURL, frontendBaseURL)
	if err != nil {
		return apperror.NewInternal("failed to convert to frontend URL", err)
	}

	data := struct {
		MagicLinkURL string
		LogoURL      string
	}{
		MagicLinkURL: magicLinkURL,
		LogoURL:      email.GetLogoURL(ctx, s.db, clientTenantID(Client)),
	}

	tmpl, err := template.New("magic_link_html").Parse(templateEntity.BodyHTML)
	if err != nil {
		return apperror.NewInternal("failed to parse HTML magic link template", err)
	}
	var bodyHTML bytes.Buffer
	if err := tmpl.Execute(&bodyHTML, data); err != nil {
		return apperror.NewInternal("failed to execute HTML magic link template", err)
	}

	var bodyPlainStr string
	if templateEntity.BodyPlain != nil {
		tmplPlain, err := template.New("magic_link_plain").Parse(*templateEntity.BodyPlain)
		if err != nil {
			return apperror.NewInternal("failed to parse plain magic link template", err)
		}
		var bodyPlain bytes.Buffer
		if err := tmplPlain.Execute(&bodyPlain, data); err != nil {
			return apperror.NewInternal("failed to execute plain magic link template", err)
		}
		bodyPlainStr = bodyPlain.String()
	}

	return email.SendEmail(ctx, s.db, email.SendEmailParams{
		// See sendPasswordResetEmail: tenant 0 silently borrows the system
		// tenant's mail configuration.
		TenantID:  clientTenantID(Client),
		To:        to,
		Subject:   templateEntity.Subject,
		BodyHTML:  bodyHTML.String(),
		BodyPlain: bodyPlainStr,
	})
}

//lint:ignore U1000 pre-existing; retained for future use
func (s *magicLinkService) generateTokenResponse(ctx context.Context, sub string, user *User, client *Client) (*LoginResponseDTO, error) {
	accessToken, idToken, refreshToken, err := generateTokenSetWithContext(ctx, s.minter, sub, user, client)
	if err != nil {
		return nil, err
	}
	return buildLoginTokenResponse(accessToken, idToken, refreshToken, time.Now().Unix()), nil
}
