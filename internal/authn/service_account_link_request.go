package authn

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

// accountLinkTokenBytes is the size of the cryptographically random confirmation
// token (32 bytes, per the plan). GenerateRandomString base64url-encodes it.
const accountLinkTokenBytes = 32

// accountLinkTTL is the short lifetime of a pending link request (15 minutes).
const accountLinkTTL = 15 * time.Minute

// ProviderNamer names a provider the way its sign-in button does, or answers ""
// (idp.IdentityProviderService).
type ProviderNamer interface {
	ProviderDisplayName(ctx context.Context, tenantID, identityProviderID int64) (string, error)
}

// AccountIdentityLinker is the narrow capability the account-link flow needs to
// inspect and create external identity links. It is satisfied by an app-layer
// adapter over the user_identities repository, so the authn package does not
// import the user domain.
type AccountIdentityLinker interface {
	// FindLinkedUserID returns the user_id an external (provider, sub) identity
	// is already linked to within a tenant, or found=false when unlinked.
	FindLinkedUserID(ctx context.Context, tenantID int64, provider, sub string) (userID int64, found bool, err error)
	// LinkIdentity creates a user_identities row attaching the external identity
	// to userID under identityProviderID. Identities are scoped to the provider
	// that authenticated them, never to a client — which clients may use the
	// identity is resolved through client_identity_providers.
	LinkIdentity(ctx context.Context, tenantID, userID, identityProviderID int64, provider, sub string, claims []byte) error
}

// InitiateAccountLinkInput carries the parameters for creating a pending link
// request when a social login collides with an existing local account.
type InitiateAccountLinkInput struct {
	TenantID           int64
	ExistingUserID     int64
	IdentityProviderID int64
	ProviderName       string
	ProviderSubject    string
	ProviderEmail      string
	ProviderClaims     []byte
	IPAddress          string
}

// AccountLinkConfirmResult is returned after a successful confirmation.
type AccountLinkConfirmResult struct {
	UUID           string
	ExistingUserID int64
	ProviderName   string
}

// AccountLinkRequestService manages the social-login account-linking flow.
type AccountLinkRequestService interface {
	// Initiate creates a pending link request with a 32-byte crypto-random
	// confirmation token and a 15-minute TTL. It is called by the social-login
	// provisioning path on an email collision.
	Initiate(ctx context.Context, in InitiateAccountLinkInput) (*AccountLinkRequest, error)
	// Confirm finalizes a link request: it validates the token, requires the
	// caller to be authenticated as the existing account, attaches the external
	// identity, and marks the request confirmed.
	// browserBinding is the broker binding cookie of the calling browser: only
	// the browser that started the sign-in may confirm (IDP-003).
	Confirm(ctx context.Context, token, browserBinding string, authUserID, authTenantID int64) (*AccountLinkConfirmResult, error)
	// Describe returns what the confirmation page shows, to the bound browser
	// only, so the link URL carries no email or provider (IDP-003).
	Describe(ctx context.Context, token, browserBinding string) (*AccountLinkDescription, error)
	// ExpireStale marks pending requests past their TTL as expired.
	ExpireStale(ctx context.Context) (int64, error)
}

type accountLinkRequestService struct {
	repo      AccountLinkRequestRepository
	userRepo  UserRepository
	linker    AccountIdentityLinker
	providers ProviderNamer
}

// NewAccountLinkRequestService creates a new AccountLinkRequestService.
func NewAccountLinkRequestService(repo AccountLinkRequestRepository, userRepo UserRepository, linker AccountIdentityLinker, providers ProviderNamer) AccountLinkRequestService {
	return &accountLinkRequestService{repo: repo, userRepo: userRepo, linker: linker, providers: providers}
}

// Initiate implements AccountLinkRequestService.
func (s *accountLinkRequestService) Initiate(ctx context.Context, in InitiateAccountLinkInput) (*AccountLinkRequest, error) {
	ctx, span := tracer.Start(ctx, "accountLink.initiate")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", in.TenantID), attribute.Int64("user.id", in.ExistingUserID))

	token, err := crypto.GenerateRandomString(accountLinkTokenBytes)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "token generation failed")
		return nil, apperror.NewInternal("failed to generate confirmation token", err)
	}

	claims := in.ProviderClaims
	if len(claims) == 0 {
		claims = []byte("{}")
	}

	req := &AccountLinkRequest{
		TenantID:           in.TenantID,
		ExistingUserID:     in.ExistingUserID,
		IdentityProviderID: in.IdentityProviderID,
		ProviderName:       in.ProviderName,
		ProviderSubject:    in.ProviderSubject,
		ProviderEmail:      strPtrOrNil(in.ProviderEmail),
		ProviderClaims:     claims,
		Status:             "pending",
		// Stored hashed like every other bearer value (AUN-009); the raw value
		// only goes back to the caller.
		ConfirmationToken: hashUserBearerToken(token),
		IPAddress:         strPtrOrNil(in.IPAddress),
		ExpiresAt:         time.Now().Add(accountLinkTTL),
	}
	created, err := s.repo.Create(ctx, req)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "create failed")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	out := *created
	out.ConfirmationToken = token
	return &out, nil
}

// AccountLinkDescription is the upstream identity a pending link would attach.
type AccountLinkDescription struct {
	Provider string
	// ProviderName is the provider as its button on the sign-in page names it.
	ProviderName string
	Email        string
	DisplayName  string
	ExpiresAt    time.Time
}

// errLinkNotForThisBrowser is the one answer for a request that is missing,
// finished or bound to another browser, so a forwarded link reveals nothing.
var errLinkNotForThisBrowser = apperror.NewForbidden("open this link in the browser where you signed in with the provider")

// boundToBrowser reports whether browserBinding is the binding of the sign-in
// that raised req. A request with no binding is never confirmable here.
func boundToBrowser(req *AccountLinkRequest, browserBinding string) bool {
	if req.BrowserBindingHash == nil || browserBinding == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(crypto.HashAuthorizationCode(browserBinding)), []byte(*req.BrowserBindingHash)) == 1
}

// Describe implements AccountLinkRequestService.
func (s *accountLinkRequestService) Describe(ctx context.Context, token, browserBinding string) (*AccountLinkDescription, error) {
	req, err := s.repo.FindByToken(ctx, token)
	if err != nil {
		return nil, apperror.NewInternal("failed to look up link request", err)
	}
	if req == nil || req.Status != "pending" || req.IsExpired() || !boundToBrowser(req, browserBinding) {
		return nil, errLinkNotForThisBrowser
	}
	name, err := s.providers.ProviderDisplayName(ctx, req.TenantID, req.IdentityProviderID)
	if err != nil {
		return nil, apperror.NewInternal("failed to look up the provider", err)
	}
	out := &AccountLinkDescription{Provider: req.ProviderName, ProviderName: name, ExpiresAt: req.ExpiresAt}
	if req.ProviderEmail != nil {
		out.Email = *req.ProviderEmail
	}
	var claims map[string]any
	if json.Unmarshal(req.ProviderClaims, &claims) == nil {
		for _, k := range []string{"preferred_username", "name", "login"} {
			if v, ok := claims[k].(string); ok && v != "" {
				out.DisplayName = v
				break
			}
		}
	}
	return out, nil
}

// Confirm implements AccountLinkRequestService.
func (s *accountLinkRequestService) Confirm(ctx context.Context, token, browserBinding string, authUserID, authTenantID int64) (*AccountLinkConfirmResult, error) {
	ctx, span := tracer.Start(ctx, "accountLink.confirm")
	defer span.End()

	req, err := s.repo.FindByToken(ctx, token)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "lookup failed")
		return nil, apperror.NewInternal("failed to look up link request", err)
	}
	if req == nil {
		return nil, apperror.NewNotFoundWithReason("link request not found")
	}
	// A forwarded link is useless: the confirm must come from the browser that
	// signed in with the provider (IDP-003).
	if !boundToBrowser(req, browserBinding) {
		return nil, errLinkNotForThisBrowser
	}

	// Reject already-finalized requests (confirmed / rejected / expired).
	if req.Status != "pending" {
		return nil, apperror.NewConflict("link request is no longer pending")
	}

	// Reject expired requests (and mark them so the cleanup worker is not needed
	// to observe the transition).
	if req.IsExpired() {
		_ = s.repo.MarkExpired(ctx, req.AccountLinkRequestID, time.Now())
		return nil, apperror.NewConflict("link request has expired")
	}

	// The caller must be authenticated as the existing account (re-auth gate).
	if req.TenantID != authTenantID || req.ExistingUserID != authUserID {
		return nil, apperror.NewForbidden("you must be signed in to the account being linked")
	}

	// Reject if the existing user has been deleted.
	existing, err := s.userRepo.FindByID(ctx, req.ExistingUserID)
	if err != nil || existing == nil {
		return nil, apperror.OnMiss(err, apperror.NewNotFoundWithReason("the account to link no longer exists"))
	}

	// Reject if the provider identity is already linked to a different user.
	linkedUserID, found, err := s.linker.FindLinkedUserID(ctx, req.TenantID, req.ProviderName, req.ProviderSubject)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "identity lookup failed")
		return nil, apperror.NewInternal("failed to check existing identity link", err)
	}
	if found && linkedUserID != req.ExistingUserID {
		return nil, apperror.NewConflict("this provider identity is already linked to a different account")
	}

	// Claim the request before linking, with a compare-and-set on
	// status='pending': two concurrent confirms both passed the status check
	// above, and both went on to link (IDP-003). Only the winner links now.
	now := time.Now()
	claimed, err := s.repo.MarkConfirmed(ctx, req.AccountLinkRequestID, now)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "mark confirmed failed")
		return nil, err
	}
	if claimed == 0 {
		return nil, apperror.NewConflict("link request is no longer pending")
	}
	req.Status = "confirmed"
	req.ConfirmedAt = &now

	// Attach the external identity (idempotent when it already points at this user).
	if !found {
		if err := s.linker.LinkIdentity(ctx, req.TenantID, req.ExistingUserID, req.IdentityProviderID, req.ProviderName, req.ProviderSubject, []byte(req.ProviderClaims)); err != nil {
			// All or nothing: a confirmed request without its identity would
			// still let BrokerResume sign the user in (IDP-003).
			_ = s.repo.RevertConfirmed(ctx, req.AccountLinkRequestID)
			span.RecordError(err)
			span.SetStatus(codes.Error, "link creation failed")
			return nil, apperror.NewInternal("failed to link identity", err)
		}
	}

	span.SetStatus(codes.Ok, "")
	return &AccountLinkConfirmResult{
		UUID:           req.AccountLinkRequestUUID.String(),
		ExistingUserID: req.ExistingUserID,
		ProviderName:   req.ProviderName,
	}, nil
}

// ExpireStale implements AccountLinkRequestService.
func (s *accountLinkRequestService) ExpireStale(ctx context.Context) (int64, error) {
	ctx, span := tracer.Start(ctx, "accountLink.expireStale")
	defer span.End()
	return s.repo.ExpireStale(ctx, time.Now())
}

func strPtrOrNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
