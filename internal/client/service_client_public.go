package client

import (
	"context"
	"strings"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

type ClientPublicServiceDataResult struct {
	ClientID         string
	Name             string
	DisplayName      string
	ClientType       string
	Domain           *string
	TenantIdentifier string
}

func (s *clientService) GetPublicByIdentifier(ctx context.Context, identifier string) (*ClientPublicServiceDataResult, error) {
	client, err := s.clientRepo.FindByIdentifier(ctx, strings.TrimSpace(identifier))
	if err != nil {
		return nil, err
	}
	if client == nil || client.Status != shared.StatusActive || client.Identifier == nil ||
		client.Tenant == nil {
		return nil, apperror.NewNotFound("auth client not found")
	}
	return &ClientPublicServiceDataResult{
		ClientID:         *client.Identifier,
		Name:             client.Name,
		DisplayName:      client.DisplayName,
		ClientType:       client.ClientType,
		Domain:           client.Domain,
		TenantIdentifier: client.Tenant.Name,
	}, nil
}

func (s *clientService) GetPublicConsoleByTenantIdentifier(ctx context.Context, tenantIdentifier string) (*ClientPublicServiceDataResult, error) {
	client, err := s.clientRepo.FindSystemByTenantIdentifierAndName(ctx,
		strings.TrimSpace(tenantIdentifier),
		shared.SystemClientNameAuthConsole,
	)
	if err != nil {
		return nil, err
	}
	if client == nil || client.Status != shared.StatusActive || client.Identifier == nil ||
		client.Tenant == nil {
		return nil, apperror.NewNotFound("console client not found")
	}
	return &ClientPublicServiceDataResult{
		ClientID:         *client.Identifier,
		Name:             client.Name,
		DisplayName:      client.DisplayName,
		ClientType:       client.ClientType,
		Domain:           client.Domain,
		TenantIdentifier: client.Tenant.Name,
	}, nil
}

// GetPublicIdentityByTenantIdentifier returns the tenant's seeded identity
// system client (auth-identity). It mirrors GetPublicConsoleByTenantIdentifier
// so the domain-bootstrap endpoint can advertise the correct per-surface client:
// console → auth-console, identity → auth-identity.
func (s *clientService) GetPublicIdentityByTenantIdentifier(ctx context.Context, tenantIdentifier string) (*ClientPublicServiceDataResult, error) {
	client, err := s.clientRepo.FindSystemByTenantIdentifierAndName(ctx,
		strings.TrimSpace(tenantIdentifier),
		shared.SystemClientNameAuthIdentity,
	)
	if err != nil {
		return nil, err
	}
	if client == nil || client.Status != shared.StatusActive || client.Identifier == nil ||
		client.Tenant == nil {
		return nil, apperror.NewNotFound("identity client not found")
	}
	return &ClientPublicServiceDataResult{
		ClientID:         *client.Identifier,
		Name:             client.Name,
		DisplayName:      client.DisplayName,
		ClientType:       client.ClientType,
		Domain:           client.Domain,
		TenantIdentifier: client.Tenant.Name,
	}, nil
}

// IsManagementClient reports whether clientIdentifier resolves to the seeded
// first-party management client (the auth-console system client). The internal
// management API uses this to reject tokens minted for any other client, even
// when their subject holds the required permissions.
func (s *clientService) IsManagementClient(ctx context.Context, clientIdentifier string) bool {
	id := strings.TrimSpace(clientIdentifier)
	if id == "" {
		return false
	}
	c, err := s.clientRepo.FindByIdentifier(ctx, id)
	if err != nil || c == nil {
		return false
	}
	return c.IsSystem && c.Name == shared.SystemClientNameAuthConsole
}

// IsFirstPartyClient reports whether clientIdentifier resolves to a client this
// deployment owns — a seeded system client (the admin console or the hosted
// login app).
//
// The end-user self-service API (/account, /profiles, /mfa, trusted devices,
// data erasure, identity linking) is reachable with any valid access token for
// the subject. Without this, an access token minted for a THIRD-PARTY OAuth
// client — one the user consented to for, say, `openid profile` — could read
// and mutate that user's entire account: change their email, rotate their
// password, enumerate and revoke their sessions, or strip their MFA. Consenting
// to sign in with an app must never hand it the keys to the account itself.
//
// First-party is decided by DOMAIN, not by a flag on the row: a client is
// first-party when its registered domain AND every registered redirect URI share
// a registrable domain (eTLD+1) with this deployment's own public hostname.
//
// That is not a naming convention, it is the actual security boundary being
// defended. This guard exists because a browser will attach the auth session
// cookie to a same-site app; an app on a different registrable domain cannot
// receive that cookie and has to come through OAuth consent like any other
// third party. So "can this client be trusted with the account-management
// surface" and "will the browser hand this client our cookie" are the same
// question, and answering it from the domain keeps them from ever diverging.
//
// It deliberately does NOT read c.IsSystem. A boolean on the row is a second,
// hand-maintained answer to a question the domain already answers, and the two
// drift: mark a client on someone else's domain as system and it silently gains
// the account surface. The seeded console and hosted-login apps are first-party
// here because they are DEPLOYED on this domain, which is the reason they are
// trusted — not because a column says so.
//
// This is a WEB boundary. Native mobile apps hold no cookies and authenticate
// with their own tokens, so they are third-party by this rule and reach the
// account surface through the same consented OAuth path as anyone else.
//
// Never derived from anything the caller supplies: the domain is read from the
// stored client record, and the deployment's own hostname from verified config.
func (s *clientService) IsFirstPartyClient(ctx context.Context, clientIdentifier string) bool {
	id := strings.TrimSpace(clientIdentifier)
	if id == "" {
		return false
	}
	c, err := s.clientRepo.FindByIdentifier(ctx, id)
	if err != nil || c == nil {
		// Fail closed: an unresolvable client is not first-party.
		return false
	}
	if c.Domain == nil {
		// A client with no registered domain cannot be shown to be same-site.
		return false
	}
	if !shared.SameRegistrableDomain(*c.Domain, config.AppPublicHostname) {
		return false
	}
	// The domain is typed by an operator and never verified, so it cannot be the
	// whole answer (TEN-014): the client's tokens go wherever its redirect URIs
	// point. It is first-party only when it has redirect URIs and every one of
	// them is same-site too — a same-site domain with a partner.example callback
	// is a third party.
	redirects, err := s.clientURIRepo.FindByClientIDAndType(ctx, c.ClientID, shared.ClientURITypeRedirect, c.TenantID)
	if err != nil || len(redirects) == 0 {
		return false
	}
	for _, r := range redirects {
		if !shared.SameRegistrableDomain(r.URI, config.AppPublicHostname) {
			return false
		}
	}
	return true
}

// BoundCertThumbprint returns the base64url SHA-256 thumbprint of the
// certificate this client's tokens are bound to, or "" when it has none.
//
// An empty result means "not certificate-bound" and callers treat the token as
// an ordinary bearer token. It deliberately does NOT distinguish "no binding"
// from "client not found": an unresolvable client is not bound to anything, and
// the caller's own authentication already established that the token is valid.
func (s *clientService) BoundCertThumbprint(ctx context.Context, clientIdentifier string) string {
	id := strings.TrimSpace(clientIdentifier)
	if id == "" {
		return ""
	}
	c, err := s.clientRepo.FindByIdentifier(ctx, id)
	if err != nil || c == nil || c.MTLSBoundCertThumbprint == nil {
		return ""
	}
	return strings.TrimSpace(*c.MTLSBoundCertThumbprint)
}
