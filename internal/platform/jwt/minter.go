package jwt

import (
	"context"
	"fmt"
	"strings"

	"github.com/maintainerd/maintainerd-auth/internal/platform/clock"
)

// AccessTokenRequest is what a flow decides about an access token. The minter
// decides the rest — `iss` and `aud` — so no flow computes them itself (ARC-022).
type AccessTokenRequest struct {
	Subject string
	Scope   string
	// ClientID is the client identifier: the client_id claim, and `aud` when
	// Audience is empty.
	ClientID string
	// ClientDomain is the legacy issuer fallback; see TokenIssuer.
	ClientDomain *string
	// Audience is an API audience the caller has already verified for this
	// client. Empty means the token is addressed to the client itself.
	Audience string
	// Realm is the provider_id claim. User tokens use TokenRealm; a re-issued
	// token keeps the realm of the token it replaces.
	Realm string
	// TenantUUID is the tenant the token is issued for (its external uuid). The
	// minter stamps it as `tenant_id` on every access token, whatever the flow
	// or the tenant's additional-claims policy, and it beats Options.TenantUUID.
	TenantUUID string
	Options    *AccessTokenOptions
}

// Minter is the one component that issues access tokens. Domains consume it
// through an AccessTokenMinter interface in their deps.go.
// Clock stamps iat/nbf/exp; nil is the wall clock.
type Minter struct {
	Clock clock.Clock
}

// MintAccessToken applies the issuer and audience rules and signs the token.
func (m Minter) MintAccessToken(ctx context.Context, req AccessTokenRequest) (string, error) {
	aud := req.Audience
	if aud == "" {
		aud = req.ClientID
	}
	opts := AccessTokenOptions{}
	if req.Options != nil {
		opts = *req.Options
	}
	opts.TenantUUID = req.TenantUUID
	if opts.Clock == nil {
		opts.Clock = m.Clock
	}
	return GenerateAccessTokenWithOptionsContext(ctx, req.Subject, req.Scope, TokenIssuerPtr(req.ClientDomain), aud, req.ClientID, req.Realm, &opts)
}

// TokenRealm is the realm (provider_id claim) of a user token: the tenant
// name, never an identity provider, so every flow for one tenant carries the
// same realm and token exchange can bind a subject token to its tenant.
func TokenRealm(tenantName string, tenantID int64) string {
	if strings.TrimSpace(tenantName) != "" {
		return tenantName
	}
	return fmt.Sprintf("tenant:%d", tenantID)
}
