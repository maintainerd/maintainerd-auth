package authn

import (
	"context"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	platformjwt "github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
)

// IssueRecoveryCodeSession issues the tenant-policy session and tokens for a
// password + backup-code recovery login (internal/user verifies both). That is
// two factors, so acr 2 / amr pwd+mfa, like any other MFA-completed login.
func (s *loginService) IssueRecoveryCodeSession(ctx context.Context, sub string, userID int64, clientID string) (*LoginResponseDTO, error) {
	client, err := resolvePublicClient(ctx, s.tenants, s.clientRepo, &clientID, nil)
	if err != nil || client == nil {
		return nil, apperror.OnMiss(err, apperror.NewUnauthorized("authentication failed"))
	}
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil || user == nil {
		return nil, apperror.OnMiss(err, apperror.NewUnauthorized("authentication failed"))
	}
	return s.generateTokenResponseWithAuth(ctx, sub, user, client, []string{platformjwt.AMRPassword, platformjwt.AMRMFA}, platformjwt.ACRLevel2)
}
