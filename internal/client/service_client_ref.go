package client

import (
	"context"

	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

func toClientRef(c *Client) *shared.ClientRef {
	if c == nil {
		return nil
	}
	ref := &shared.ClientRef{ClientID: c.ClientID, TenantID: c.TenantID, Status: c.Status}
	if c.Identifier != nil {
		ref.Identifier = *c.Identifier
	}
	return ref
}

// SystemIdentityClient implements ClientService.
func (s *clientService) SystemIdentityClient(ctx context.Context, tenantID int64) (*shared.ClientRef, error) {
	c, err := s.clientRepo.FindActiveSystemByTenantIDAndName(ctx, tenantID, shared.SystemClientNameAuthIdentity)
	if err != nil {
		return nil, err
	}
	return toClientRef(c), nil
}

// ClientRef implements ClientService.
func (s *clientService) ClientRef(ctx context.Context, clientID int64) (*shared.ClientRef, error) {
	c, err := s.clientRepo.FindByID(ctx, clientID)
	if err != nil {
		return nil, err
	}
	return toClientRef(c), nil
}

// MatchRedirectURI implements ClientService.
func (s *clientService) MatchRedirectURI(ctx context.Context, tenantID, clientID int64, candidate string) (mismatch, err error) {
	uris, err := s.clientURIRepo.FindByClientIDAndType(ctx, clientID, shared.ClientURITypeRedirect, tenantID)
	if err != nil {
		return nil, err
	}
	matches := make([]RedirectURIMatch, len(uris))
	for i, u := range uris {
		matches[i] = RedirectURIMatch{URI: u.URI, Type: u.Type}
	}
	return MatchClientRedirectURI(matches, candidate), nil
}
