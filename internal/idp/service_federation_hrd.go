package idp

import (
	"context"
	"strings"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/codes"
)

// homeRealmDiscovery maps an email domain to the tenant's provider for it. A
// match is returned only when that provider is active and usable reports it
// usable (connected to the calling client); otherwise the tenant default is
// returned, so login is never routed into a provider that will refuse (IDP-032).
func (s *federationService) homeRealmDiscovery(ctx context.Context, tenantID int64, email string, usable func(*IdentityProvider) bool) (*HRDResponseDTO, error) {
	ctx, span := tracer.Start(ctx, "federation.hrd")
	defer span.End()

	domain := emailDomain(email)
	if domain == "" {
		return nil, apperror.NewValidation("invalid email address")
	}

	// Single indexed lookup on the child table (uq_idp_email_domain) replaces the
	// former full-scan-and-JSON-parse over every provider in the tenant.
	match, err := s.emailDomainRepo.FindByTenantAndDomain(ctx, tenantID, domain)
	if err != nil {
		return nil, apperror.NewInternal("provider lookup failed", err)
	}
	if match != nil {
		idp, lookupErr := s.idpRepo.FindByID(ctx, match.IdentityProviderID)
		if lookupErr == nil && idp != nil && idp.Status == shared.StatusActive && usable(idp) {
			span.SetStatus(codes.Ok, "")
			return hrdResponseFrom(idp), nil
		}
	}

	// No domain mapped to an external provider — return the default (maintainerd) IDP.
	defaultIDP, _ := s.idpRepo.FindDefaultByTenantID(ctx, tenantID)
	if defaultIDP == nil {
		return nil, apperror.NewNotFoundWithReason("no identity provider found for this tenant")
	}
	span.SetStatus(codes.Ok, "")
	return hrdResponseFrom(defaultIDP), nil
}

// HomeRealmDiscoveryByClient resolves the tenant from the public client_id and
// delegates to HomeRealmDiscovery. The public surface only ever accepts client_id.
func (s *federationService) HomeRealmDiscoveryByClient(ctx context.Context, clientID string, email string) (*HRDResponseDTO, error) {
	clientID = strings.TrimSpace(clientID)
	if clientID == "" {
		return nil, apperror.NewValidation("client_id is required")
	}

	client, err := s.clientRepo.FindByClientIDAndIdentityProvider(ctx, clientID, "")
	if err != nil {
		return nil, apperror.NewInternal("client lookup failed", err)
	}
	if client == nil {
		return nil, apperror.NewNotFoundWithReason("unknown client")
	}

	connected := func(idp *IdentityProvider) bool {
		c, cerr := s.clientRepo.FindByClientIDAndIdentityProvider(ctx, clientID, idp.Identifier)
		return cerr == nil && c != nil
	}
	return s.homeRealmDiscovery(ctx, client.TenantID, email, connected)
}

func emailDomain(email string) string {
	parts := strings.SplitN(email, "@", 2)
	if len(parts) != 2 || parts[1] == "" {
		return ""
	}
	return strings.ToLower(parts[1])
}

func hrdResponseFrom(idp *IdentityProvider) *HRDResponseDTO {
	return &HRDResponseDTO{
		ProviderIdentifier: idp.Identifier,
		Provider:           idp.Provider,
		DisplayName:        idp.DisplayName,
	}
}
