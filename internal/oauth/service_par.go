package oauth

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	clientpkg "github.com/maintainerd/maintainerd-auth/internal/client"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/clock"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"gorm.io/gorm"
)

const (
	parRequestTTL    = 90 * time.Second
	parRequestLength = 32
	// parURIPrefix is the request_uri prefix per RFC 9126 §2.2.
	parURIPrefix = "urn:ietf:params:oauth:request-uri:"
)

// OAuthPARService handles Pushed Authorization Requests (RFC 9126).
type OAuthPARService interface {
	// Push validates the client and stores the authorization request parameters.
	// Returns a request_uri and its TTL in seconds.
	Push(ctx context.Context, req OAuthPARRequestDTO, creds OAuthClientCredentials) (*OAuthPARResponseDTO, *apperror.OAuthError)

	// ConsumeRequestURI looks up and marks-as-used a PAR request_uri. Returns
	// the stored authorization parameters so the authorize endpoint can proceed.
	ConsumeRequestURI(ctx context.Context, requestURI string) (*OAuthAuthorizeRequestDTO, *apperror.OAuthError)
}

type oauthPARService struct {
	assertionReplay *ClientAssertionReplay // nil → every client assertion is refused
	clock           clock.Clock
	db              *gorm.DB
	clientRepo      ClientRepository
	// audiences is the client domain's API-audience rule (client_apis).
	audiences           ClientAudienceChecker
	clientURIRepo       ClientURIRepository
	parRepo             OAuthPARRequestRepository
	authEventService    authevent.AuthEventService
	securitySettingRepo secpolicy.SecuritySettingRepository
}

// NewOAuthPARService creates a new OAuthPARService.
func NewOAuthPARService(
	db *gorm.DB,
	clk clock.Clock,
	clientRepo ClientRepository,
	audiences ClientAudienceChecker,
	clientURIRepo ClientURIRepository,
	parRepo OAuthPARRequestRepository,
	authEventService authevent.AuthEventService,
	assertionReplay *ClientAssertionReplay,
	securitySettingRepo ...secpolicy.SecuritySettingRepository,
) OAuthPARService {
	var settings secpolicy.SecuritySettingRepository
	if len(securitySettingRepo) > 0 {
		settings = securitySettingRepo[0]
	}
	return &oauthPARService{
		assertionReplay:     assertionReplay,
		clock:               clk,
		db:                  db,
		clientRepo:          clientRepo,
		audiences:           audiences,
		clientURIRepo:       clientURIRepo,
		parRepo:             parRepo,
		authEventService:    authEventService,
		securitySettingRepo: settings,
	}
}

// Push implements OAuthPARService.
func (s *oauthPARService) Push(ctx context.Context, req OAuthPARRequestDTO, creds OAuthClientCredentials) (*OAuthPARResponseDTO, *apperror.OAuthError) {
	ctx, span := tracer.Start(ctx, "oauth_par.push")
	defer span.End()
	span.SetAttributes(
		attribute.String("oauth.client_id", creds.ClientID),
		attribute.String("oauth.response_type", req.ResponseType),
	)

	client, oerr := s.resolveAndAuthenticateClient(ctx, creds)
	if oerr != nil {
		span.SetStatus(codes.Error, "client auth failed")
		return nil, oerr
	}

	// Validate that the client supports authorization_code.
	if !clientHasGrant(client, GrantTypeAuthorizationCode) {
		span.SetStatus(codes.Error, "grant not allowed")
		return nil, apperror.NewOAuthUnauthorizedClient("client is not authorized for authorization_code grant")
	}
	// Refused at push, as /authorize would, not after the user has signed in.
	if !clientSupportsResponseType(client, req.ResponseType) {
		span.SetStatus(codes.Error, "response type not supported")
		return nil, apperror.NewOAuthUnsupportedResponseType("response_type is not enabled for this client")
	}

	if oerr := validateClientAllowedScopes(client, req.Scope); oerr != nil {
		span.SetStatus(codes.Error, "scope not allowed")
		return nil, oerr
	}

	if oerr := validateOAuthPKCE(req.CodeChallenge, req.CodeChallengeMethod, oauthEffectiveTokenPolicy(ctx, s.securitySettingRepo, client).RequirePKCE); oerr != nil {
		span.SetStatus(codes.Error, "pkce invalid")
		return nil, oerr
	}

	// Validate redirect_uri against registered URIs.
	if oerr := validateClientRedirectURI(client, req.RedirectURI); oerr != nil {
		span.SetStatus(codes.Error, "invalid redirect_uri")
		return nil, oerr
	}

	// Reject dangerous redirect URI schemes.
	if err := security.ValidateRedirectURI(req.RedirectURI); err != nil {
		span.SetStatus(codes.Error, "dangerous redirect_uri scheme")
		return nil, apperror.NewOAuthInvalidRequest("redirect_uri uses a forbidden scheme")
	}

	// /authorize replaces its query with the pushed request (RFC 9126 §4), so
	// the API audience must be validated and stored here or it is lost.
	audience, oerr := resolveRequestedAudience(ctx, s.audiences, client, req.Audience, req.Resource)
	if oerr != nil {
		span.SetStatus(codes.Error, "invalid audience")
		return nil, oerr
	}

	// Generate a unique request_uri token and hash it for storage.
	rawToken, err := crypto.GenerateRandomString(parRequestLength)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "token generation failed")
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}
	tokenHash := crypto.HashAuthorizationCode(rawToken)

	parReq := &OAuthPARRequest{
		RequestURIHash:      tokenHash,
		ClientID:            client.ClientID,
		TenantID:            client.TenantID,
		ResponseType:        req.ResponseType,
		RedirectURI:         req.RedirectURI,
		Scope:               parseScopeFields(req.Scope),
		CodeChallenge:       req.CodeChallenge,
		CodeChallengeMethod: req.CodeChallengeMethod,
		Audience:            ptr.PtrOrNil(audience),
		ExtraParams:         map[string]string{},
		ExpiresAt:           clock.Now(s.clock).Add(parRequestTTL),
	}
	for key, value := range map[string]string{
		"prompt": req.Prompt, "max_age": req.MaxAge, "acr_values": req.ACRValues,
		"login_hint": req.LoginHint, "ui_locales": req.UILocales,
		"idp_hint": req.IdpHint, "screen_hint": req.ScreenHint, "dpop_jkt": req.DPoPJKT,
	} {
		if value != "" {
			parReq.ExtraParams[key] = value
		}
	}
	if req.State != "" {
		parReq.State = &req.State
	}
	if req.Nonce != "" {
		parReq.Nonce = &req.Nonce
	}

	if _, err := s.parRepo.Create(ctx, parReq); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "par request creation failed")
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}

	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:    client.TenantID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthn,
		EventType:   authevent.AuthEventTypeOAuthAuthorize,
		Severity:    authevent.AuthEventSeverityInfo,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr("PAR request pushed"),
	})

	span.SetStatus(codes.Ok, "")
	return &OAuthPARResponseDTO{
		RequestURI: parURIPrefix + rawToken,
		ExpiresIn:  int(parRequestTTL.Seconds()),
	}, nil
}

// ConsumeRequestURI implements OAuthPARService.
func (s *oauthPARService) ConsumeRequestURI(ctx context.Context, requestURI string) (*OAuthAuthorizeRequestDTO, *apperror.OAuthError) {
	ctx, span := tracer.Start(ctx, "oauth_par.consume_request_uri")
	defer span.End()

	rawToken := strings.TrimPrefix(requestURI, parURIPrefix)
	if rawToken == requestURI {
		// Prefix not present — not a valid PAR request_uri.
		span.SetStatus(codes.Error, "invalid request_uri format")
		return nil, apperror.NewOAuthInvalidRequest("request_uri is not a valid PAR URI")
	}

	tokenHash := crypto.HashAuthorizationCode(rawToken)
	parReq, err := s.parRepo.FindByRequestURIHash(ctx, tokenHash)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "par lookup failed")
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}

	if parReq == nil {
		span.SetStatus(codes.Error, "par not found")
		return nil, apperror.NewOAuthInvalidRequest("request_uri not found or already used")
	}

	if parReq.IsExpired(clock.Now(s.clock)) {
		span.SetStatus(codes.Error, "par expired")
		return nil, apperror.NewOAuthInvalidRequest("request_uri has expired")
	}

	// Mark as used before returning to prevent replay.
	if err := s.parRepo.MarkUsed(ctx, parReq.OAuthPARRequestID); err != nil {
		// Lost the race to a concurrent use of the same request_uri: a replay,
		// answered like the sequential one, not a server fault (TST-012).
		var conflict *apperror.ConflictError
		if errors.As(err, &conflict) {
			span.SetStatus(codes.Error, "par already used")
			return nil, apperror.NewOAuthInvalidRequest("request_uri not found or already used")
		}
		span.RecordError(err)
		span.SetStatus(codes.Error, "par mark-used failed")
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}

	state := ""
	if parReq.State != nil {
		state = *parReq.State
	}
	nonce := ""
	if parReq.Nonce != nil {
		nonce = *parReq.Nonce
	}

	span.SetStatus(codes.Ok, "")
	return &OAuthAuthorizeRequestDTO{
		ResponseType:        parReq.ResponseType,
		ClientID:            resolveClientIdentifier(parReq.Client),
		RedirectURI:         parReq.RedirectURI,
		Scope:               strings.Join([]string(parReq.Scope), " "),
		State:               state,
		Nonce:               nonce,
		CodeChallenge:       parReq.CodeChallenge,
		CodeChallengeMethod: parReq.CodeChallengeMethod,
		Audience:            ptrOrEmpty(parReq.Audience),
		Prompt:              parReq.ExtraParams["prompt"],
		MaxAge:              parReq.ExtraParams["max_age"],
		ACRValues:           parReq.ExtraParams["acr_values"],
		LoginHint:           parReq.ExtraParams["login_hint"],
		UILocales:           parReq.ExtraParams["ui_locales"],
		IdpHint:             parReq.ExtraParams["idp_hint"],
		ScreenHint:          parReq.ExtraParams["screen_hint"],
		DPoPJKT:             parReq.ExtraParams["dpop_jkt"],
	}, nil
}

// ──────────────────────────────────────────────────────────────────────────────
// Helpers shared across PAR and other OAuth services
// ──────────────────────────────────────────────────────────────────────────────

func (s *oauthPARService) resolveAndAuthenticateClient(ctx context.Context, creds OAuthClientCredentials) (*Client, *apperror.OAuthError) {
	var client Client
	err := s.db.
		Preload("Tenant").
		Preload("ClientURIs").
		Where("identifier = ? AND status = ?", creds.ClientID, shared.StatusActive).
		First(&client).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperror.NewOAuthInvalidClient("unknown client_id")
		}
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}

	// The registered method, exactly as at the token endpoint: it used to check a
	// secret only when one was stored, so a confidential client without a secret
	// hash pushed requests unauthenticated (OAU-017).
	return verifyClientCredentials(ctx, s.assertionReplay, &client, creds)
}

// validateClientRedirectURI is the one redirect_uri check for /authorize and
// PAR, so both honour the RFC 8252 loopback-port rule (OAU-018).
func validateClientRedirectURI(client *Client, redirectURI string) *apperror.OAuthError {
	var uris []clientpkg.RedirectURIMatch
	if client.ClientURIs != nil {
		uris = make([]clientpkg.RedirectURIMatch, len(*client.ClientURIs))
		for i, u := range *client.ClientURIs {
			uris[i] = clientpkg.RedirectURIMatch{URI: u.URI, Type: u.Type}
		}
	}
	if err := clientpkg.MatchClientRedirectURI(uris, redirectURI); err != nil {
		return apperror.NewOAuthInvalidRequest(err.Error())
	}
	return nil
}

func resolveClientIdentifier(client *Client) string {
	if client == nil {
		return ""
	}
	if client.Identifier != nil {
		return *client.Identifier
	}
	return ""
}
