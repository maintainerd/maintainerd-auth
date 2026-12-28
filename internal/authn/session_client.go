package authn

import (
	"context"

	"github.com/maintainerd/maintainerd-auth/internal/platform/cookie"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// hostedSessionClient is the client a hosted sign-in's session is issued to:
// the tenant's hosted login (auth-identity) when named is anything else, named
// itself when it already is that one or the hosted client cannot be found.
func hostedSessionClient(ctx context.Context, clients ClientRepository, named *Client) *Client {
	if named == nil || (named.IsSystem && named.Name == shared.SystemClientNameAuthIdentity) || named.Tenant == nil || named.Tenant.Name == "" {
		return named
	}
	hosted, err := clients.FindSystemByTenantIdentifierAndName(ctx, named.Tenant.Name, shared.SystemClientNameAuthIdentity)
	if err != nil || hosted == nil || hosted.Status != shared.StatusActive || hosted.TenantID != named.TenantID {
		return named
	}
	return hosted
}

// browserSession returns the client a completed sign-in's session is issued to,
// and the user's subject for it (OAU-047).
//
// An app sends its user to the hosted login with its own client_id, which
// decides the checks, the providers and the branding. The session the browser
// keeps afterwards is the hosted login's: it is what signs the user in to every
// app, and the app gets its own tokens from the code exchange. Issued to the
// app, it cannot read the account when the app is on another domain
// (RequireFirstPartyClient), and the user is sent back to the sign-in page.
//
// Tokens returned in the body belong to the client the caller named, and the
// console, a system client, keeps the session it asked for.
func browserSession(ctx context.Context, clients ClientRepository, identities UserIdentityRepository, user *User, named *Client, sub string) (*Client, string, error) {
	if !cookie.DeliveryFromContext(ctx) || named == nil || named.IsSystem {
		return named, sub, nil
	}
	hosted := hostedSessionClient(ctx, clients, named)
	if hosted == named {
		return named, sub, nil
	}
	identity, err := ensureUserIdentityForClient(ctx, identities, user, hosted)
	if err != nil {
		return nil, "", err
	}
	return hosted, identity.Sub, nil
}
