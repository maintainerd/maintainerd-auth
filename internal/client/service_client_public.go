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
		return nil, apperror.NewNotFound("auth client")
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
		return nil, apperror.NewNotFound("console client")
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
		return nil, apperror.NewNotFound("identity client")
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

// IsDeletedClient reports whether no client has this identifier any more, as
// after its tenant was deleted. A failed lookup says no.
func (s *clientService) IsDeletedClient(ctx context.Context, clientIdentifier string) bool {
	c, err := s.clientRepo.FindByIdentifier(ctx, strings.TrimSpace(clientIdentifier))
	return err == nil && c == nil
}

// IsFirstPartyClient reports whether clientIdentifier resolves to a client this
// deployment owns. Only those may use the end-user self-service API: a token
// for a consented third-party app must never manage the account itself.
// First-party means the client's domain and every redirect URI share a
// registrable domain (eTLD+1) with this deployment's public hostname, the same
// boundary the browser applies to the session cookie. It never reads IsSystem
// and never uses caller input. See docs/adr/0001-first-party-clients-by-registrable-domain.md.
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
