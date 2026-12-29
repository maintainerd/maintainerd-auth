package oauth

import (
	"net/http"

	"go.opentelemetry.io/otel"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/pagination"
)

type BaseRepository[T any] = database.BaseRepository[T]
type BaseRepositoryMethods[T any] = database.BaseRepositoryMethods[T]
type PaginationResult[T any] = database.PaginationResult[T]

type PaginationRequestDTO = pagination.PaginationRequestDTO
type PaginatedResponseDTO[T any] = pagination.PaginatedResponseDTO[T]
type SuccessResponseDTO = pagination.SuccessResponseDTO

const (
	SortOrderAsc  = pagination.SortOrderAsc
	SortOrderDesc = pagination.SortOrderDesc
)

// ---------------------------------------------------------------------------
// Type aliases — cache auth types stored in authctx.AuthContext
// ---------------------------------------------------------------------------

// User and Profile are aliases for the cache auth types so that handlers can
// inject rich user data into the auth context and read it back.
type User = authctx.AuthUser
type Profile = authctx.AuthProfile

// ---------------------------------------------------------------------------
// OAuth constants (defined locally to avoid importing the client package)
// ---------------------------------------------------------------------------

const (
	GrantTypeAuthorizationCode = "authorization_code"
	GrantTypeClientCredentials = "client_credentials"
	GrantTypeRefreshToken      = "refresh_token"

	GrantTypeDeviceCode    = "urn:ietf:params:oauth:grant-type:device_code"
	GrantTypeTokenExchange = "urn:ietf:params:oauth:grant-type:token-exchange" // #nosec G101 -- a protocol identifier or name, not a credential
	GrantTypeCIBA          = "urn:openid:params:grant-type:ciba"               // CIBA Core §10.1; what the clients CHECK, discovery and the token route use

	TokenAuthMethodSecretBasic = "client_secret_basic"
	TokenAuthMethodSecretPost  = "client_secret_post"
	TokenAuthMethodNone        = "none"

	TokenAuthMethodPrivateKeyJWT   = "private_key_jwt" // #nosec G101 -- a protocol identifier or name, not a credential
	TokenAuthMethodClientSecretJWT = "client_secret_jwt"
	// Accepted by the client registry and its CHECK constraint, but there is no
	// certificate-binding implementation behind them yet.
	TokenAuthMethodTLSClientAuth           = "tls_client_auth"             // #nosec G101 -- a protocol identifier or name, not a credential
	TokenAuthMethodSelfSignedTLSClientAuth = "self_signed_tls_client_auth" // #nosec G101 -- a protocol identifier or name, not a credential

	ResponseTypeCode = "code"
)

// Subject-type labels (the `sub_type` claim) for tokens with no browser session
// behind them: a machine's own, and the grants that produce such a user token.
// Session validation uses them to tell "legitimately sessionless" apart from
// "unbound, and therefore unrevokable" — see middleware.sessionlessSubjectTypes.
const (
	subjectTypeClient   = "client"   // a client itself (client_credentials)
	subjectTypeService  = "service"  // a client that runs a service, itself
	subjectTypeDevice   = "device"   // RFC 8628 device authorization grant
	subjectTypeCIBA     = "ciba"     // OIDC CIBA
	subjectTypeExchange = "exchange" // RFC 8693 token exchange
)

// writeOAuthValidationError answers a parameter failure on a protocol endpoint
// in the RFC 6749 §5.2 shape OAuth libraries parse, not the app envelope.
func writeOAuthValidationError(w http.ResponseWriter, err error) {
	apperror.NewOAuthInvalidRequest(err.Error()).WriteJSON(w)
}

// tracer names this package's spans after the package (R13), so a trace
// shows which domain a span came from.
var tracer = otel.Tracer("github.com/maintainerd/maintainerd-auth/internal/oauth")
