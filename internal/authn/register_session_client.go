package authn

import (
	"context"

	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// hostedSessionClient is the client a registration's session is issued to: the
// tenant's hosted login (auth-identity) when the client the link names is
// anything else, the named client itself when it already is that one or the
// hosted client cannot be found.
func (s *registerService) hostedSessionClient(ctx context.Context, named *Client) *Client {
	if named == nil || (named.IsSystem && named.Name == shared.SystemClientNameAuthIdentity) || named.Tenant == nil || named.Tenant.Name == "" {
		return named
	}
	hosted, err := s.clientRepo.FindSystemByTenantIdentifierAndName(ctx, named.Tenant.Name, shared.SystemClientNameAuthIdentity)
	if err != nil || hosted == nil || hosted.Status != shared.StatusActive || hosted.TenantID != named.TenantID {
		return named
	}
	return hosted
}
