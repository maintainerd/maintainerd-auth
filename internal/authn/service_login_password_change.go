package authn

import (
	"context"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/clock"
	platformjwt "github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/signedurl"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// passwordChangeTicketTTL bounds the reset ticket a forced-change login hands
// out; the user is on the change screen right now, so minutes are enough.
const passwordChangeTicketTTL = 10 * time.Minute

// passwordChangeTicketAMRParam is the signed ticket parameter recording the
// factors this login already proved. Only a login-issued ticket carries it, so
// an emailed reset link can never be redeemed at /login/password-change.
const passwordChangeTicketAMRParam = "amr"

// passwordChangeRequiredLoginResponse still issues no session or credential.
// It mints a short-lived password-reset ticket, signed exactly as an emailed
// reset link, so the client can finish the change through the existing public
// /reset-password endpoint (policy, history, flag clear, session revocation),
// or through /login/password-change, which also signs the user in with the
// factors already proven (amr) instead of asking for them a second time.
func (s *loginService) passwordChangeRequiredLoginResponse(ctx context.Context, user *User, client *Client, amr []string) (*LoginResponseDTO, error) {
	if client == nil || client.Identifier == nil || *client.Identifier == "" {
		return nil, apperror.NewInternal("cannot issue password change ticket: client has no identifier", nil)
	}
	ticket := generateSecureToken(32)
	expiresAt := clock.Now(s.clock).Add(passwordChangeTicketTTL)
	if _, err := s.userTokenRepo.Create(ctx, &UserToken{
		UserID:    user.UserID,
		TokenType: shared.TokenTypePasswordReset,
		Token:     hashUserBearerToken(ticket),
		ExpiresAt: &expiresAt,
	}); err != nil {
		return nil, apperror.NewInternal("failed to create password change ticket", err)
	}
	signed, err := signedurl.GenerateSignedURL(signedurl.PurposeResetPassword, "", map[string]string{"token": ticket, "client_id": *client.Identifier, passwordChangeTicketAMRParam: strings.Join(amr, ",")}, passwordChangeTicketTTL)
	if err != nil {
		return nil, apperror.NewInternal("failed to sign password change ticket", err)
	}
	query, err := url.ParseQuery(strings.TrimPrefix(signed, "?"))
	if err != nil {
		return nil, apperror.NewInternal("failed to sign password change ticket", err)
	}
	params := make(map[string]string, len(query))
	for k := range query {
		params[k] = query.Get(k)
	}
	return &LoginResponseDTO{RequirePasswordChange: true, PasswordChangeParams: params}, nil
}

// IssuePasswordChangeSession signs the user in after a forced password change
// redeemed a login-issued ticket (AUN-022, UIX-101). The ticket recorded the
// factors the login already proved, so the session carries them and the user
// is not asked for MFA a second time; the change itself has already revoked the
// old sessions and trusted devices.
func (s *loginService) IssuePasswordChangeSession(ctx context.Context, userUUID uuid.UUID, clientID string, amr []string) (*LoginResponseDTO, error) {
	client, err := resolvePublicClient(ctx, s.tenants, s.clientRepo, &clientID, nil)
	if err != nil || client == nil || client.Status != shared.StatusActive {
		return nil, apperror.OnMiss(err, apperror.NewUnauthorized("authentication failed"))
	}
	user, err := s.userRepo.FindByUUID(ctx, userUUID)
	if err != nil || user == nil || user.Status != shared.StatusActive || user.ForcePasswordChange {
		return nil, apperror.OnMiss(err, apperror.NewUnauthorized("authentication failed"))
	}
	if len(amr) == 0 {
		return nil, apperror.NewUnauthorized("authentication failed")
	}
	identity, err := ensureUserIdentityForClient(ctx, s.userIdentityRepo, user, client)
	if err != nil {
		return nil, err
	}
	acr := platformjwt.ACRLevel1
	if len(amr) > 1 {
		acr = platformjwt.ACRLevel2
	}
	return s.generateTokenResponseWithAuth(ctx, identity.Sub, user, client, amr, acr)
}
