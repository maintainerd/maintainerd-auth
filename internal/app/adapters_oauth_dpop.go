package app

import (
	"context"

	"github.com/maintainerd/maintainerd-auth/internal/client"
	"github.com/maintainerd/maintainerd-auth/internal/oauth"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// oauthDPoPRequirementResolver resolves a client's DPoP requirement by its
// presented client_id (identifier) for the token endpoint's RFC 9449 §8 nonce
// gate, through the client domain's gate repository so the oauth handler stays
// decoupled from it and the composition root holds no SQL (ARC-004 row 20).
type oauthDPoPRequirementResolver struct {
	clients client.ClientGateRepository
}

func newOAuthDPoPRequirementResolver(clients client.ClientGateRepository) oauth.DPoPRequirementResolver {
	return &oauthDPoPRequirementResolver{clients: clients}
}

func (a *oauthDPoPRequirementResolver) ResolveDPoPRequirement(ctx context.Context, clientID string) (oauth.DPoPRequirement, bool) {
	if clientID == "" {
		return oauth.DPoPRequirement{}, false
	}
	c, err := a.clients.FindGateByIdentifier(ctx, clientID)
	if err != nil || c == nil || c.Status != shared.StatusActive {
		return oauth.DPoPRequirement{}, false
	}
	return oauth.DPoPRequirement{
		Required:         c.DPoPRequired,
		TenantID:         c.TenantID,
		InternalClientID: c.ClientID,
	}, true
}
