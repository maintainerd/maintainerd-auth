package federation

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// ---------------------------------------------------------------------------
// Consumer interfaces
// ---------------------------------------------------------------------------

// ExchangeAuditEntry is the audit record written for every successful workload
// token exchange. The composition root adapts this to oauth.OAuthTokenExchange
// so the federation package never imports the oauth domain.
type ExchangeAuditEntry struct {
	TenantID           int64
	ActorClientID      int64
	SubjectTokenType   string
	RequestedTokenType string
	ExchangeType       string
	Scopes             []string
	IssuedJTI          *string
	IPAddress          *string
	CreatedAt          time.Time
}

// ClientReader reads the platform client a federation maps to. The client
// domain owns the table; client.ClientService satisfies it.
type ClientReader interface {
	// WorkloadClientByID returns the live client with this internal id, or nil.
	WorkloadClientByID(ctx context.Context, clientID int64) (*shared.WorkloadClientRef, error)
	// WorkloadClientByUUID returns tenantID's live client, or nil.
	WorkloadClientByUUID(ctx context.Context, tenantID int64, clientUUID uuid.UUID) (*shared.WorkloadClientRef, error)
	// ClientUUIDs maps each of tenantID's live clients among clientIDs to its
	// public UUID; a client that no longer resolves is absent.
	ClientUUIDs(ctx context.Context, tenantID int64, clientIDs []int64) (map[int64]uuid.UUID, error)
}

// ActorPermissionReader reads the permissions the acting admin holds, for the
// "cannot grant what you do not hold" rule on a federation's allowed scopes
// (IAM-044). user.ActorService satisfies it.
type ActorPermissionReader interface {
	EffectivePermissions(ctx context.Context, userID, tenantID int64) ([]shared.PermissionRef, error)
}

// ServiceNameReader reads the name of the service principal a client is bound
// to. iam.ServiceService satisfies it.
type ServiceNameReader interface {
	// ServiceNameInTenant is "" when tenantID has no live service serviceID.
	ServiceNameInTenant(ctx context.Context, serviceID, tenantID int64) (string, error)
}

// ClientAudienceVerifier is the single audience rule every credentialed grant
// applies (oauth.VerifyClientAudience): target must be an active API in tenantID,
// linked to clientID through client_apis. nil means allowed.
type ClientAudienceVerifier interface {
	VerifyClientAudience(ctx context.Context, tenantID, clientID int64, target string) error
}

// ClientPermissionResolver resolves a client's permissions for an audience — the
// resolver client_credentials uses (oauth.ClientPermissionResolver).
type ClientPermissionResolver interface {
	ResolvePermissions(ctx context.Context, clientID int64, audience string) ([]string, error)
}

// AccessTokenLifetime is the tenant's effective access-token lifetime in
// seconds for a client: the session policy's 1-60 minute bound, which a
// client's own access_token_ttl may only shorten (secpolicy).
type AccessTokenLifetime interface {
	AccessTokenTTLSeconds(ctx context.Context, tenantID int64, clientTTL *int) int
}

// AccessTokenMinter issues the workload access token. It owns `iss` and `aud`;
// wired in internal/app (ARC-022).
type AccessTokenMinter interface {
	MintAccessToken(ctx context.Context, req jwt.AccessTokenRequest) (string, error)
}

// ExchangeAuditor records workload token exchange events for audit
// (oauth_token_exchanges, section 3.20). Best-effort — a recording failure
// must never block a valid exchange.
type ExchangeAuditor interface {
	RecordExchange(ctx context.Context, entry ExchangeAuditEntry) error
}
