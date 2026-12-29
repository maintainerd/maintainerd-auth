package oauth

import (
	"context"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

// OAuthConsentService manages user consent grants (the persisted records of
// which scopes a user has approved for a client).
type OAuthConsentService interface {
	// ListGrants returns all consent grants for the authenticated user.
	ListGrants(ctx context.Context, userID int64) ([]OAuthConsentGrantResponseDTO, error)

	// RevokeGrant removes a consent grant, forcing the user to re-consent on
	// the next authorization request.
	RevokeGrant(ctx context.Context, grantUUID uuid.UUID, userID int64) error
}

type oauthConsentService struct {
	consentGrantRepo OAuthConsentGrantRepository
	refreshTokenRepo OAuthRefreshTokenRepository
	authEventService authevent.AuthEventService
}

// NewOAuthConsentService creates a new OAuthConsentService.
func NewOAuthConsentService(
	consentGrantRepo OAuthConsentGrantRepository,
	refreshTokenRepo OAuthRefreshTokenRepository,
	authEventService authevent.AuthEventService,
) OAuthConsentService {
	return &oauthConsentService{
		consentGrantRepo: consentGrantRepo,
		refreshTokenRepo: refreshTokenRepo,
		authEventService: authEventService,
	}
}

// ListGrants implements OAuthConsentService.
func (s *oauthConsentService) ListGrants(ctx context.Context, userID int64) ([]OAuthConsentGrantResponseDTO, error) {
	ctx, span := tracer.Start(ctx, "oauth_consent.list_grants")
	defer span.End()
	span.SetAttributes(attribute.Int64("user.id", userID))

	grants, err := s.consentGrantRepo.FindByUserID(ctx, userID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "consent grants lookup failed")
		return nil, apperror.NewInternal("failed to retrieve consent grants", err)
	}

	result := make([]OAuthConsentGrantResponseDTO, len(grants))
	for i, g := range grants {
		scopes := []string(g.Scopes)
		clientName := ""
		clientUUID := ""
		clientLogo := ""
		if g.Client != nil {
			clientName = g.Client.DisplayName
			clientUUID = g.Client.ClientUUID.String()
			clientLogo = ptr.Deref(g.Client.LogoURI)
		}
		result[i] = OAuthConsentGrantResponseDTO{
			ConsentGrantUUID: g.OAuthConsentGrantUUID.String(),
			ClientName:       clientName,
			ClientUUID:       clientUUID,
			ClientLogoURL:    clientLogo,
			Scopes:           scopes,
			GrantedAt:        g.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
			UpdatedAt:        g.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z"),
		}
	}

	span.SetStatus(codes.Ok, "")
	return result, nil
}

// RevokeGrant implements OAuthConsentService.
func (s *oauthConsentService) RevokeGrant(ctx context.Context, grantUUID uuid.UUID, userID int64) error {
	ctx, span := tracer.Start(ctx, "oauth_consent.revoke_grant")
	defer span.End()
	span.SetAttributes(
		attribute.String("consent.grant_uuid", grantUUID.String()),
		attribute.Int64("user.id", userID),
	)

	// Look up the grant to verify ownership.
	grants, err := s.consentGrantRepo.FindByUserID(ctx, userID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "consent grant lookup failed")
		return apperror.NewInternal("failed to revoke consent grant", err)
	}

	var found *OAuthConsentGrant
	for i, g := range grants {
		if g.OAuthConsentGrantUUID == grantUUID {
			found = &grants[i]
			break
		}
	}

	if found == nil {
		span.SetStatus(codes.Error, "consent grant not found or not owned by user")
		return apperror.NewNotFoundWithReason("consent grant not found")
	}

	// The consent is the grant the client's refresh tokens rest on, so
	// withdrawing it ends them (OAU-020). Revoked first: if the delete then
	// fails, the user retries and nothing was left usable.
	if _, err := s.refreshTokenRepo.RevokeByUserAndClient(ctx, userID, found.ClientID); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "refresh token revocation failed")
		return apperror.NewInternal("failed to revoke consent grant", err)
	}

	if err := s.consentGrantRepo.DeleteByUserAndClient(ctx, userID, found.ClientID); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "consent grant deletion failed")
		return apperror.NewInternal("failed to revoke consent grant", err)
	}

	if s.authEventService != nil {
		s.authEventService.Log(ctx, authevent.AuthEventInput{
			TenantID:    found.TenantID,
			ActorUserID: &userID,
			Category:    authevent.AuthEventCategoryAuthn,
			EventType:   authevent.AuthEventTypeOAuthConsentRevoke,
			Severity:    authevent.AuthEventSeverityInfo,
			Result:      authevent.AuthEventResultSuccess,
			Description: ptr.Ptr("Consent grant revoked"),
		})
	}

	span.SetStatus(codes.Ok, "")
	return nil
}
