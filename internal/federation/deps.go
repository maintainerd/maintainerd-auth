package federation

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"gorm.io/gorm"
)

// ---------------------------------------------------------------------------
// Upstream-domain projections
//
// These structs are local projections of types owned by other domains. They
// carry no json tags because they never touch the wire; the federation package
// declares them so it does not import those domains directly.
// ---------------------------------------------------------------------------

// Client projects the columns of the clients table needed to mint a workload
// token for the platform client a federation maps to.
type Client struct {
	ClientID       int64     `gorm:"column:client_id;primaryKey"`
	ClientUUID     uuid.UUID `gorm:"column:client_uuid"`
	TenantID       int64     `gorm:"column:tenant_id"`
	Name           string    `gorm:"column:name"`
	Identifier     *string   `gorm:"column:identifier"`
	Status         string    `gorm:"column:status"`
	AccessTokenTTL *int      `gorm:"column:access_token_ttl"`
	// AllowedScopes is the client's own scope allow-list, the one /oauth/token
	// enforces. The exchange intersects it with the federation's so a keyless WIF
	// token cannot carry scopes the same client would be refused directly.
	AllowedScopes pq.StringArray `gorm:"column:allowed_scopes;type:text[]"`
	// ServiceID is the service principal the client is bound to, stamped as `svc`.
	ServiceID *int64         `gorm:"column:service_id"`
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at;index"`
}

// TableName returns the clients table name.
func (Client) TableName() string { return "clients" }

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
