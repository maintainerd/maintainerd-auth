package client

import (
	"context"
	"github.com/google/uuid"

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

// WorkloadClientByID implements ClientService.
func (s *clientService) WorkloadClientByID(ctx context.Context, clientID int64) (*shared.WorkloadClientRef, error) {
	c, err := s.clientRepo.FindByID(ctx, clientID)
	if err != nil || c == nil {
		return nil, err
	}
	return toWorkloadClientRef(c), nil
}

// WorkloadClientByUUID implements ClientService. The base by-UUID read loads
// no relations; the tenant rule is applied here, so another tenant's client
// answers like a miss.
func (s *clientService) WorkloadClientByUUID(ctx context.Context, tenantID int64, clientUUID uuid.UUID) (*shared.WorkloadClientRef, error) {
	c, err := s.clientRepo.FindByUUID(ctx, clientUUID)
	if err != nil || c == nil || c.TenantID != tenantID {
		return nil, err
	}
	return toWorkloadClientRef(c), nil
}

// ClientUUIDs implements ClientService.
func (s *clientService) ClientUUIDs(ctx context.Context, tenantID int64, clientIDs []int64) (map[int64]uuid.UUID, error) {
	clients, err := s.clientRepo.FindByIDsAndTenantID(ctx, clientIDs, tenantID)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]uuid.UUID, len(clients))
	for i := range clients {
		out[clients[i].ClientID] = clients[i].ClientUUID
	}
	return out, nil
}

// BackchannelLogoutTargets implements ClientService: the relying parties of a
// session that can be told it ended (OIDC Back-Channel Logout 1.0). A client
// that is gone, inactive or has no logout URI is left out.
func (s *clientService) BackchannelLogoutTargets(ctx context.Context, clientIDs []int64) ([]shared.ClientLogoutTarget, error) {
	var out []shared.ClientLogoutTarget
	for _, id := range clientIDs {
		c, err := s.clientRepo.FindByID(ctx, id)
		if err != nil {
			return nil, err
		}
		if c == nil || c.Status != shared.StatusActive || c.BackchannelLogoutURI == nil || *c.BackchannelLogoutURI == "" {
			continue
		}
		t := shared.ClientLogoutTarget{ClientID: c.ClientID, LogoutURI: *c.BackchannelLogoutURI}
		if c.Identifier != nil {
			t.Identifier = *c.Identifier
		}
		out = append(out, t)
	}
	return out, nil
}

func toWorkloadClientRef(c *Client) *shared.WorkloadClientRef {
	ref := &shared.WorkloadClientRef{
		ClientID: c.ClientID, ClientUUID: c.ClientUUID, TenantID: c.TenantID, Status: c.Status,
		AccessTokenTTL: c.AccessTokenTTL, AllowedScopes: []string(c.AllowedScopes), ServiceID: c.ServiceID,
	}
	if c.Identifier != nil {
		ref.Identifier = *c.Identifier
	}
	return ref
}
