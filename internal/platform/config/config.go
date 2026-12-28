package config

import (
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/joho/godotenv"
	"github.com/maintainerd/maintainerd-auth/internal/platform/outbound"
	"github.com/maintainerd/maintainerd-auth/internal/platform/signedurl"
)

// MIGRATIONS_VALIDATE values.
const (
	// EnvProduction is the APP_ENV value for production, the secure default.
	EnvProduction = "production"
	// EnvDevelopment is the APP_ENV value of a development deployment.
	EnvDevelopment           = "development"
	MigrationsValidateStrict = "strict"
	// MigrationsValidateWarn starts on a schema the code may not match. It exists
	// to get a broken deployment up long enough to investigate, never as a default.
	MigrationsValidateWarn = "warn"
)

// Package-level configuration variables are populated exactly once by Init()
// at application startup and are read-only thereafter. Tests that need to
// override values should use t.Setenv before calling Init() or manipulate
// the exported vars directly via a test helper.
var (
	// APP
	AppEnv             string // EnvProduction (default when unset) or "development"; anything else fails Init
	AppVersion         string
	AppPublicHostname  string
	AppPrivateHostname string
	ManagementPort     string // MANAGEMENT_PORT; default ":8082"
	GRPCTLSCertFile    string
	GRPCTLSKeyFile     string
	GRPCClientCAFile   string
	// GRPCRequireMTLS is forced TRUE whenever ControlPlaneEnabled is set — see the
	// control-plane block in Init. GRPC_REQUIRE_MTLS is only consulted for the
	// non-control-plane listener.
	GRPCRequireMTLS bool

	// SetupBootstrapToken (SETUP_BOOTSTRAP_TOKEN) is the per-instance bootstrap
	// credential that gates the gRPC SetupService (system-tenant/admin/
	// control-service provisioning by core). Empty disables gRPC setup entirely —
	// standalone instances bootstrap via the REST setup wizard instead.
	//
	// Its spent/unspent state is NOT tracked separately. Whether this instance has
	// been bootstrapped is already recorded, durably and across replicas, by the
	// existence of an active system tenant — which ensureSetupOpen reads directly
	// and the single-system-tenant constraint settles under a race. A second copy
	// of that fact could only drift from it. The window is additionally bounded by
	// SetupWindowTTL. Never log this value.
	SetupBootstrapToken string

	// CaptchaSecret (CAPTCHA_SECRET) and RabbitMQURL (RABBITMQ_URL, which embeds
	// the broker password) are credentials, so Init loads them through the
	// secret provider like every other credential (PLT-025). SecretsLoaded
	// tells readers that ran without Init (tests, tools) to use the env.
	CaptchaSecret string
	RabbitMQURL   string
	SecretsLoaded bool

	// SetupWindowTTL (SETUP_WINDOW_TTL) bounds how long the orchestrator setup
	// surface stays reachable after this process starts.
	//
	// Orchestrated setup spans many calls, so the window cannot close on the first
	// write the way the REST wizard's does — which leaves it open across the whole
	// provisioning sequence. If the orchestrator dies halfway, that is a door onto
	// tenant, client and policy creation that never shuts. The TTL makes an
	// abandoned provision fail closed on its own; re-provisioning is a restart.
	SetupWindowTTL time.Duration

	// PDPPolicyCacheTTL (PDP_POLICY_CACHE_TTL) is how long the PDP may serve a
	// principal's resolved policy set from Redis. Invalidation retires a set at
	// once; the TTL is the backstop for a lost invalidation, so it is capped at
	// maxPDPPolicyCacheTTL (D3). 0 disables the cache.
	PDPPolicyCacheTTL time.Duration

	// RefreshTokenReuseWindow (REFRESH_TOKEN_REUSE_WINDOW) is how long a revoked
	// refresh token row is kept after revocation so a replay still revokes its
	// family (DAT-022). After it the cleanup runner deletes the row and a replay
	// is a plain invalid_grant.
	RefreshTokenReuseWindow time.Duration

	// Application Encryption Key (AES-256) and the retired keys. Read them with
	// AppEncryptionKey() / AppEncryptionPreviousKeys(): background goroutines
	// decrypt while a rotation or a test changes them, so access is locked.
	encKeyMu          sync.RWMutex
	appEncryptionKey  []byte
	appEncryptionPrev [][]byte

	// The previous keys are DECRYPT-ONLY keys retired by a rotation.
	// Ciphertext carries the id of the key that produced it, so during a rotation the
	// old key stays here until every row has been re-encrypted with the new one.
	// Without this, rotating APP_ENCRYPTION_KEY makes every stored secret
	// undecryptable. Set APP_ENCRYPTION_KEYS_PREVIOUS to a comma-separated list.

	// Logging
	LogLevel string // "debug", "info", "warn", "error"; defaults "info"

	// FRONTEND
	// These hold the SYSTEM-tenant frontend hosts (e.g. auth.maintainerd.local
	// and console.auth.maintainerd.local). Multi-tenancy is subdomain-based: the
	// tenant name is the DNS slug, so a regular tenant "acme" is served from
	// acme.auth.maintainerd.local / acme.console.auth.maintainerd.local while the
	// system tenant uses the bare host. Per-tenant URLs are derived via
	// shared.FrontendURL, which normalizes any scheme to https; do not build
	// tenant hosts by string-concatenating these values directly.
	AppFrontendIdentityHostname string
	AppFrontendConsoleHostname  string

	// AppConsolePort / AppIdentityPort (APP_CONSOLE_PORT, APP_IDENTITY_PORT) are
	// the embedded web UI listeners; empty means the server's default.
	AppConsolePort  string
	AppIdentityPort string

	// InviteTTLHours (INVITE_TTL_HOURS) is the invitation link lifetime; a
	// non-positive value means the invite service's default.
	InviteTTLHours int

	// JWT Configuration
	JWTPrivateKey              []byte
	JWTPublicKey               []byte
	SecretRefreshPeriodSeconds int

	// SMSGlobalDailyLimit caps SMS sends per UTC day across every tenant, on top
	// of each sms_config daily_send_limit (PLT-003). 0 disables it.
	SMSGlobalDailyLimit int

	// ManagementTenantRateLimitPerMinute is the platform ceiling on one tenant's
	// requests to each management route pattern, per minute (MTN-019). Tenants
	// cannot raise or disable it. 0 disables it.
	ManagementTenantRateLimitPerMinute int

	// GRPCRateLimitPerMinute is one machine principal's gRPC calls per minute,
	// counted in Redis so every replica shares it (IAM-030). PDPRateLimitPerMinute,
	// when > 0, gives the decision point (Authorize, the policy bundle and
	// introspection, over gRPC and REST) a budget of its own; 0 charges it to the
	// gRPC budget. GRPCMaxConcurrentStreams caps the streams one connection may
	// have open at once; more are queued by the client.
	GRPCRateLimitPerMinute   int
	PDPRateLimitPerMinute    int
	GRPCMaxConcurrentStreams int

	// OAuthTokenClientRatePerMinute is the successful token or introspection
	// responses one client may receive per minute; OAuthTokenFailRatePerMinute is
	// the failed requests one IP may send per minute (OAU-040).
	OAuthTokenClientRatePerMinute int
	OAuthTokenFailRatePerMinute   int

	// PublicRatePerMinute is every request one address may send to the public
	// API per minute. AuthFailRatePerMinute is the failed sign-ins and session
	// renewals per address and route. AuthRatePerMinute counts all requests to
	// the routes that create an account or send a message (PLT-064).
	PublicRatePerMinute   int
	AuthFailRatePerMinute int
	AuthRatePerMinute     int

	// WebUIImgSrcOrigins lists extra https origins, space separated, that the
	// console and identity SPA CSP img-src allows (PLT-040).
	WebUIImgSrcOrigins string

	// ShutdownDelaySeconds is how long SIGTERM keeps the listeners open after
	// readiness turns 503, so load balancers stop routing first (PLT-021).
	ShutdownDelaySeconds int

	// HMAC Secret for signed URLs
	HMACSecretKey []byte

	// Secret Management
	SecretProvider string // "env", "aws_ssm", "aws_secrets", "vault", "azure_kv"
	SecretPrefix   string // Prefix for secret names in external providers

	// DB Config
	DBHost     string
	DBPort     string
	DBUser     string
	DBPassword string
	DBName     string
	DBSSLMode  string

	// DB Pool Config
	DBMaxOpenConns       int // DB_MAX_OPEN_CONNS; default 25
	DBMaxIdleConns       int // DB_MAX_IDLE_CONNS; default 10
	DBConnMaxLifetimeSec int // DB_CONN_MAX_LIFETIME_SEC; default 300

	// DB Statement Timeout
	DBStatementTimeoutMs int // DB_STATEMENT_TIMEOUT_MS; default 30000

	// MigrationsValidate (MIGRATIONS_VALIDATE) is what the migration runner does
	// when schema_migrations disagrees with the code: MigrationsValidateStrict
	// (default) refuses to start, MigrationsValidateWarn logs and starts.
	MigrationsValidate string

	// MigrateOnBoot (MIGRATE_ON_BOOT, default true) applies pending migrations
	// when the server starts. Ecosystem deployments set false and run
	// `auth migrate` once before a rollout, so replicas never queue on the
	// migration lock and the old release keeps serving (PLT-037).
	MigrateOnBoot bool

	// SigningKeyRotationDays (SIGNING_KEY_ROTATION_DAYS, default 0 = off) is
	// the scheduled signing-key rotation period (PLT-039).
	SigningKeyRotationDays int

	// Cookie Config
	CookieSecure   bool   // defaults true; set COOKIE_SECURE=false for local dev
	CookieSameSite string // "strict", "lax", or "none"; defaults "lax"
	// CookieDomain scopes auth cookies to a shared parent domain so every
	// FIRST-PARTY surface under it (identity, console, and any app the operator
	// hosts there) shares one session — sign in once, sign out once. Empty means
	// host-only, which keeps each surface's session independent.
	//
	// Setting this trades the __Host- prefix for __Secure-: __Host- forbids a
	// Domain attribute by definition. Only set it for a domain whose subdomains
	// you control, since any of them could then set a cookie for the parent.
	// External relying parties live on other domains and are unaffected either
	// way — they hold their own sessions and are logged out via OIDC, not cookies.
	CookieDomain string
)

// Init loads all configuration from environment variables (and an optional .env file).
// It returns an error for any missing required variable so that main() can decide
// how to handle the failure — nothing in this package calls os.Exit.
func Init() error {
	// Load environment variables first (best-effort; not required in production)
	if err := godotenv.Load(); err != nil {
		slog.Warn("no .env file found, using system environment", "error", err)
	}

	// Secret management provider (optional with defaults)
	SecretProvider = GetEnvOrDefault("SECRET_PROVIDER", secretProviderEnv)
	SecretPrefix = GetEnvOrDefault("SECRET_PREFIX", "maintainerd/auth")

	if err := ValidateSecretProvider(); err != nil {
		return fmt.Errorf("secret provider validation failed: %w", err)
	}

	if err := initSecretManager(); err != nil {
		return fmt.Errorf("failed to initialize secret manager: %w", err)
	}

	// App Config
	// Secure by default: an unset APP_ENV resolves to "production", so a
	// production image can never silently run with development-grade security
	// (no HSTS, DB/gRPC TLS not enforced, plaintext secret stores, gRPC
	// reflection on). Local work opts into the relaxed posture with
	// APP_ENV=development, which the dev compose and quickstart .env already set.
	// Every check compares with "production", so an unknown value such as "prod"
	// would silently run the development posture: reject it (PLT-012).
	AppEnv = strings.ToLower(strings.TrimSpace(GetEnvOrDefault("APP_ENV", EnvProduction)))
	if AppEnv != EnvProduction && AppEnv != EnvDevelopment {
		return fmt.Errorf("APP_ENV=%q is not supported: use production or development", AppEnv)
	}
	if err := checkTrustAllProxies(AppEnv, GetEnvOrDefault("TRUST_ALL_PROXIES", "")); err != nil {
		return err
	}
	// One outbound policy for every server-side fetch (D4); a bad entry, or one
	// that would open a cloud metadata address, fails boot.
	if err := outbound.Configure(AppEnv, GetEnvOrDefault("OUTBOUND_ALLOWED_CIDRS", ""), GetEnvOrDefault("OUTBOUND_ALLOWED_HOSTS", "")); err != nil {
		return err
	}
	var err error
	// AppVersion may be injected at build time via -ldflags -X ...config.AppVersion.
	// Precedence: APP_VERSION env (operator override) > build-injected value > "dev".
	// It is intentionally NOT a required env var.
	if v, verr := GetEnv("APP_VERSION"); verr == nil && v != "" {
		AppVersion = v
	} else if AppVersion == "" {
		AppVersion = "dev"
	}
	if AppPublicHostname, err = GetEnv("APP_PUBLIC_HOSTNAME"); err != nil {
		return err
	}
	if AppPublicHostname, err = normalizeIssuer(AppPublicHostname, AppEnv); err != nil {
		return err
	}
	if AppPrivateHostname, err = GetEnv("APP_PRIVATE_HOSTNAME"); err != nil {
		return err
	}
	ManagementPort = normalizeListenAddr(GetEnvOrDefault("MANAGEMENT_PORT", "8082"))
	GRPCTLSCertFile = GetEnvOrDefault("GRPC_TLS_CERT_FILE", "")
	GRPCTLSKeyFile = GetEnvOrDefault("GRPC_TLS_KEY_FILE", "")
	GRPCClientCAFile = GetEnvOrDefault("GRPC_CLIENT_CA_FILE", "")
	GRPCRequireMTLS = strings.EqualFold(GetEnvOrDefault("GRPC_REQUIRE_MTLS", "false"), "true")

	// Control plane. Off by default: the default deployment is STANDALONE, and a
	// standalone IAM must not expose the machine surface an orchestrator drives.
	ControlPlaneEnabled = strings.EqualFold(GetEnvOrDefault("CONTROL_PLANE_ENABLED", "false"), "true")
	// The control plane needs a listener, so enabling it implies the listener.
	// Requiring both to be set would make "I enabled the control plane and nothing
	// listens" a supported state, which is only ever a misconfiguration.
	GRPCEnabled = ControlPlaneEnabled || strings.EqualFold(GetEnvOrDefault("GRPC_ENABLED", "false"), "true")
	if SetupWindowTTL, err = time.ParseDuration(GetEnvOrDefault("SETUP_WINDOW_TTL", "30m")); err != nil {
		return fmt.Errorf("SETUP_WINDOW_TTL is not a valid duration: %w", err)
	}
	if SetupWindowTTL <= 0 {
		// A non-positive TTL reads as "no limit", which is the state this setting
		// exists to prevent. Disabling it has to be a deliberate, documented value,
		// not a typo that silently removes the bound.
		return fmt.Errorf("SETUP_WINDOW_TTL must be positive (got %s)", SetupWindowTTL)
	}
	if PDPPolicyCacheTTL, err = parsePDPPolicyCacheTTL(GetEnvOrDefault("PDP_POLICY_CACHE_TTL", "60s")); err != nil {
		return err
	}
	if RefreshTokenReuseWindow, err = parseRefreshTokenReuseWindow(GetEnvOrDefault("REFRESH_TOKEN_REUSE_WINDOW", DefaultRefreshTokenReuseWindow.String())); err != nil {
		return err
	}
	if ControlPlaneEnabled {
		// Not an operator choice. The channel that can create tenants, services and
		// clients must PROVE its peer is core rather than accept a bearer token's
		// claim to be, so enabling the control plane enables mTLS with it — leaving
		// GRPC_REQUIRE_MTLS able to turn it back off would restore exactly the
		// posture this removes.
		GRPCRequireMTLS = true
	}
	if InstanceRole, err = resolveInstanceRole(GetEnvOrDefault("INSTANCE_ROLE", InstanceRoleSystem)); err != nil {
		return err
	}
	if err := validateControlPlaneTLS(); err != nil {
		return fmt.Errorf("control plane TLS configuration is invalid: %w", err)
	}

	// Credentials go through the configured secret provider, not os.Getenv, so
	// an operator running SECRET_PROVIDER=vault/aws_secrets actually keeps them
	// in that store. With the default SECRET_PROVIDER=env this is byte-identical
	// to reading the environment variable, so the mixed model still works:
	// non-sensitive config stays in plain env vars, credentials follow the
	// provider.
	if SetupBootstrapToken, err = LoadSecretStringOptional("SETUP_BOOTSTRAP_TOKEN"); err != nil {
		return fmt.Errorf("failed to load setup bootstrap token: %w", err)
	}
	if CaptchaSecret, err = LoadSecretStringOptional("CAPTCHA_SECRET"); err != nil {
		return fmt.Errorf("failed to load captcha secret: %w", err)
	}
	if RabbitMQURL, err = LoadSecretStringOptional("RABBITMQ_URL"); err != nil {
		return fmt.Errorf("failed to load RabbitMQ URL: %w", err)
	}
	SecretsLoaded = true

	// Frontend Config
	if AppFrontendIdentityHostname, err = GetEnv("APP_FRONTEND_IDENTITY_HOSTNAME"); err != nil {
		return err
	}
	if AppFrontendConsoleHostname, err = GetEnv("APP_FRONTEND_CONSOLE_HOSTNAME"); err != nil {
		return err
	}

	// JWT Config — loaded via the configured secret provider
	slog.Info("Loading JWT keys from secret provider")
	if JWTPrivateKey, err = loadSecret("JWT_PRIVATE_KEY"); err != nil {
		return fmt.Errorf("failed to load JWT private key: %w", err)
	}
	if JWTPublicKey, err = loadSecret("JWT_PUBLIC_KEY"); err != nil {
		return fmt.Errorf("failed to load JWT public key: %w", err)
	}
	slog.Info("JWT keys loaded successfully")
	SecretRefreshPeriodSeconds = parseIntDefault(GetEnvOrDefault("SECRET_REFRESH_PERIOD_SECONDS", "300"), 300)
	SMSGlobalDailyLimit = parseIntDefault(GetEnvOrDefault("SMS_GLOBAL_DAILY_LIMIT", "10000"), 10000)
	ManagementTenantRateLimitPerMinute = parseIntDefault(GetEnvOrDefault("MANAGEMENT_TENANT_RATE_LIMIT_PER_MINUTE", "600"), 600)
	// A core-facing system service is never unthrottled: a gRPC limit below 1 is
	// a typo, not a request to disable it, so it falls back to the default.
	GRPCRateLimitPerMinute = parseIntAtLeast("GRPC_RATE_LIMIT_PER_MINUTE", 1, 600)
	PDPRateLimitPerMinute = parseIntAtLeast("PDP_RATE_LIMIT_PER_MINUTE", 0, 0)
	GRPCMaxConcurrentStreams = parseIntAtLeast("GRPC_MAX_CONCURRENT_STREAMS", 1, 100)
	OAuthTokenClientRatePerMinute = parseIntDefault(GetEnvOrDefault("OAUTH_TOKEN_CLIENT_RATE_PER_MINUTE", "600"), 600)
	OAuthTokenFailRatePerMinute = parseIntDefault(GetEnvOrDefault("OAUTH_TOKEN_FAIL_RATE_PER_MINUTE", "10"), 10)
	PublicRatePerMinute = parseIntAtLeast("PUBLIC_RATE_PER_MINUTE", 1, 600)
	AuthFailRatePerMinute = parseIntAtLeast("AUTH_FAIL_RATE_PER_MINUTE", 1, 20)
	AuthRatePerMinute = parseIntAtLeast("AUTH_RATE_PER_MINUTE", 1, 10)
	// A budget below 1 would answer 429 to every request, so it is never valid.
	if OAuthTokenClientRatePerMinute < 1 {
		OAuthTokenClientRatePerMinute = 600
	}
	if OAuthTokenFailRatePerMinute < 1 {
		OAuthTokenFailRatePerMinute = 10
	}
	WebUIImgSrcOrigins = GetEnvOrDefault("WEBUI_IMG_SRC_ORIGINS", "https:")
	ShutdownDelaySeconds = parseIntDefault(GetEnvOrDefault("SHUTDOWN_DELAY_SECONDS", "0"), 0)
	InviteTTLHours = parseIntDefault(GetEnvOrDefault("INVITE_TTL_HOURS", "0"), 0)
	AppConsolePort = GetEnvOrDefault("APP_CONSOLE_PORT", "")
	AppIdentityPort = GetEnvOrDefault("APP_IDENTITY_PORT", "")

	// Application encryption key — loaded via the configured secret provider.
	slog.Info("Loading application encryption key from secret provider")
	encKey, encErr := loadSecret("APP_ENCRYPTION_KEY")
	if encErr != nil {
		return fmt.Errorf("failed to load APP_ENCRYPTION_KEY: %w", encErr)
	}
	if len(encKey) != 32 {
		return fmt.Errorf("APP_ENCRYPTION_KEY must be 32 bytes (AES-256), got %d", len(encKey))
	}
	if err := checkEncryptionKeyMaterial(AppEnv, encKey); err != nil {
		return err
	}
	ReplaceAppEncryptionKey(encKey)

	// Retired keys, kept only so data written before a rotation still decrypts.
	var prevKeys [][]byte
	ReplaceAppEncryptionPreviousKeys(nil)
	previous, prevErr := LoadSecretStringOptional("APP_ENCRYPTION_KEYS_PREVIOUS")
	if prevErr != nil {
		return fmt.Errorf("failed to load previous encryption keys: %w", prevErr)
	}
	if previous != "" {
		for _, entry := range strings.Split(previous, ",") {
			// Same "base64:" form as APP_ENCRYPTION_KEY, so a rotated-out key can be
			// moved here verbatim.
			key, decErr := normalizeSecret("APP_ENCRYPTION_KEYS_PREVIOUS", []byte(entry))
			if decErr != nil {
				return decErr
			}
			if len(key) == 0 {
				continue
			}
			if len(key) != 32 {
				return fmt.Errorf("each APP_ENCRYPTION_KEYS_PREVIOUS entry must be 32 bytes (AES-256), got %d", len(key))
			}
			prevKeys = append(prevKeys, key)
			ReplaceAppEncryptionPreviousKeys(prevKeys)
		}
		slog.Info("Retired application encryption keys loaded", "count", len(prevKeys))
	}
	slog.Info("Application encryption key loaded successfully")

	// HMAC secret key for signed URLs — loaded via the configured secret provider.
	slog.Info("Loading HMAC secret key from secret provider")
	if HMACSecretKey, err = loadSecret("HMAC_SECRET_KEY"); err != nil {
		return fmt.Errorf("failed to load HMAC_SECRET_KEY: %w", err)
	}
	// A short key makes every signed link forgeable by brute force (PLT-028).
	if len(HMACSecretKey) < 32 {
		return fmt.Errorf("HMAC_SECRET_KEY must be at least 32 bytes (got %d); generate one with: openssl rand -base64 32, set as base64:<value>", len(HMACSecretKey))
	}
	if err := signedurl.Configure(HMACSecretKey); err != nil {
		return fmt.Errorf("failed to configure signed URL signer: %w", err)
	}
	slog.Info("HMAC secret key loaded successfully")

	// DB Config
	if DBHost, err = GetEnv("DB_HOST"); err != nil {
		return err
	}
	if DBPort, err = GetEnv("DB_PORT"); err != nil {
		return err
	}
	if DBUser, err = GetEnv("DB_USER"); err != nil {
		return err
	}
	if DBPassword, err = LoadSecretString("DB_PASSWORD"); err != nil {
		return fmt.Errorf("failed to load database password: %w", err)
	}
	if DBName, err = GetEnv("DB_NAME"); err != nil {
		return err
	}
	DBSSLMode = GetEnvOrDefault("DB_SSLMODE", "disable")
	DBMaxOpenConns = parseIntDefault(GetEnvOrDefault("DB_MAX_OPEN_CONNS", "25"), 25)
	DBMaxIdleConns = parseIntDefault(GetEnvOrDefault("DB_MAX_IDLE_CONNS", "10"), 10)
	DBConnMaxLifetimeSec = parseIntDefault(GetEnvOrDefault("DB_CONN_MAX_LIFETIME_SEC", "300"), 300)
	DBStatementTimeoutMs = parseIntDefault(GetEnvOrDefault("DB_STATEMENT_TIMEOUT_MS", "30000"), 30000)
	MigrationsValidate = strings.ToLower(strings.TrimSpace(GetEnvOrDefault("MIGRATIONS_VALIDATE", MigrationsValidateStrict)))
	switch MigrationsValidate {
	case MigrationsValidateStrict, MigrationsValidateWarn:
	default:
		// A typo must not quietly become warn and start on a drifted schema.
		return fmt.Errorf("MIGRATIONS_VALIDATE=%q is not supported: use strict or warn", MigrationsValidate)
	}
	// A typo in either must fail rather than silently pick a default.
	if MigrateOnBoot, err = parseBoolEnv("MIGRATE_ON_BOOT", true); err != nil {
		return err
	}
	if SigningKeyRotationDays, err = parseNonNegativeIntEnv("SIGNING_KEY_ROTATION_DAYS", 0); err != nil {
		return err
	}

	// Cookie Config
	CookieSecure = GetEnvOrDefault("COOKIE_SECURE", "true") != "false"
	if !CookieSecure && AppEnv == EnvProduction {
		return fmt.Errorf("COOKIE_SECURE=false is not allowed in production")
	}
	CookieSameSite = strings.ToLower(strings.TrimSpace(GetEnvOrDefault("COOKIE_SAMESITE", "lax")))
	switch CookieSameSite {
	case "strict", "lax", "none":
	default:
		// A typo used to become Strict silently and break cross-site OAuth returns.
		return fmt.Errorf("COOKIE_SAMESITE=%q is not supported: use strict, lax or none", CookieSameSite)
	}
	CookieDomain = strings.TrimSpace(GetEnvOrDefault("COOKIE_DOMAIN", ""))

	// Logging
	LogLevel = GetEnvOrDefault("LOG_LEVEL", "info")

	return nil
}

type Config struct {
	AppEnv              string
	AppVersion          string
	AppPublicHostname   string
	AppPrivateHostname  string
	ManagementPort      string
	GRPCTLSCertFile     string
	GRPCTLSKeyFile      string
	GRPCClientCAFile    string
	GRPCRequireMTLS     bool
	ControlPlaneEnabled bool
	InstanceRole        string
	// SetupBootstrapToken is the raw credential; it is carried here only because
	// GetConfig is a snapshot of the package vars. Do not log a Config value.
	SetupBootstrapToken string
	AppEncryptionKey    []byte

	LogLevel string

	AppFrontendIdentityHostname string
	AppFrontendConsoleHostname  string

	JWTPrivateKey              []byte
	JWTPublicKey               []byte
	SecretRefreshPeriodSeconds int
	HMACSecretKey              []byte

	SecretProvider string
	SecretPrefix   string

	DBHost     string
	DBPort     string
	DBUser     string
	DBPassword string
	DBName     string
	DBSSLMode  string

	DBMaxOpenConns       int
	DBMaxIdleConns       int
	DBConnMaxLifetimeSec int
	DBStatementTimeoutMs int

	CookieSecure   bool
	CookieSameSite string
}

func GetConfig() Config {
	return Config{
		AppEnv:                      AppEnv,
		AppVersion:                  AppVersion,
		AppPublicHostname:           AppPublicHostname,
		AppPrivateHostname:          AppPrivateHostname,
		ManagementPort:              ManagementPort,
		GRPCTLSCertFile:             GRPCTLSCertFile,
		GRPCTLSKeyFile:              GRPCTLSKeyFile,
		GRPCClientCAFile:            GRPCClientCAFile,
		GRPCRequireMTLS:             GRPCRequireMTLS,
		ControlPlaneEnabled:         ControlPlaneEnabled,
		InstanceRole:                InstanceRole,
		SetupBootstrapToken:         SetupBootstrapToken,
		AppEncryptionKey:            AppEncryptionKey(),
		LogLevel:                    LogLevel,
		AppFrontendIdentityHostname: AppFrontendIdentityHostname,
		AppFrontendConsoleHostname:  AppFrontendConsoleHostname,
		JWTPrivateKey:               JWTPrivateKey,
		JWTPublicKey:                JWTPublicKey,
		SecretRefreshPeriodSeconds:  SecretRefreshPeriodSeconds,
		HMACSecretKey:               HMACSecretKey,
		SecretProvider:              SecretProvider,
		SecretPrefix:                SecretPrefix,
		DBHost:                      DBHost,
		DBPort:                      DBPort,
		DBUser:                      DBUser,
		DBPassword:                  DBPassword,
		DBName:                      DBName,
		DBSSLMode:                   DBSSLMode,
		DBMaxOpenConns:              DBMaxOpenConns,
		DBMaxIdleConns:              DBMaxIdleConns,
		DBConnMaxLifetimeSec:        DBConnMaxLifetimeSec,
		DBStatementTimeoutMs:        DBStatementTimeoutMs,
		CookieSecure:                CookieSecure,
		CookieSameSite:              CookieSameSite,
	}
}

// normalizeIssuer validates APP_PUBLIC_HOSTNAME and returns its one canonical
// form. It is the OIDC issuer: discovery, every token's iss and every endpoint
// URL derive from it, and relying parties compare it byte for byte (OIDC
// Discovery §3, §4.3), so a stray trailing slash or a missing scheme must fail
// startup rather than produce an issuer that differs between token kinds.
func normalizeIssuer(raw, appEnv string) (string, error) {
	issuer := strings.TrimRight(strings.TrimSpace(raw), "/")
	u, err := url.Parse(issuer)
	if err != nil || u.Host == "" || u.User != nil || strings.ContainsAny(issuer, "?#") {
		return "", fmt.Errorf("APP_PUBLIC_HOSTNAME must be an absolute URL with no query, fragment or credentials (it is the OIDC issuer), got %q", raw)
	}
	host := u.Hostname()
	loopback := host == "localhost" || strings.HasSuffix(host, ".localhost") || net.ParseIP(host).IsLoopback()
	if u.Scheme != "https" && (u.Scheme != "http" || appEnv != EnvDevelopment || !loopback) {
		return "", fmt.Errorf("APP_PUBLIC_HOSTNAME must use https (http only for localhost with APP_ENV=development), got %q", raw)
	}
	return issuer, nil
}

func normalizeListenAddr(port string) string {
	port = strings.TrimSpace(port)
	if port == "" {
		return ""
	}
	if strings.Contains(port, ":") {
		return port
	}
	return ":" + port
}

// checkTrustAllProxies refuses TRUST_ALL_PROXIES=true in production: it lets any
// caller pick its own client IP, which defeats every per-IP rate limit and IP
// restriction (PLT-005). Name the proxies in TRUSTED_PROXY_CIDRS instead.
// checkEncryptionKeyMaterial refuses, in production, an APP_ENCRYPTION_KEY made
// only of printable ASCII: that is a typed passphrase, not 32 random bytes, and
// it holds far less than 256 bits of entropy (PLT-018). Generate one with
// `openssl rand -base64 32` and set it as base64:<value>. Development keeps
// accepting the sample keys.
func checkEncryptionKeyMaterial(appEnv string, key []byte) error {
	if appEnv != EnvProduction {
		return nil
	}
	for _, b := range key {
		if b < 0x20 || b > 0x7e {
			return nil
		}
	}
	return fmt.Errorf("APP_ENCRYPTION_KEY is printable text, not random key material; generate one with: openssl rand -base64 32, set as base64:<value>")
}

// maxPDPPolicyCacheTTL caps how long a lost invalidation can keep a revoked
// grant alive in the PDP cache (D3: no longer than 60 seconds).
const maxPDPPolicyCacheTTL = 60 * time.Second

func parsePDPPolicyCacheTTL(raw string) (time.Duration, error) {
	ttl, err := time.ParseDuration(strings.TrimSpace(raw))
	if err != nil {
		return 0, fmt.Errorf("PDP_POLICY_CACHE_TTL is not a valid duration: %w", err)
	}
	if ttl < 0 || ttl > maxPDPPolicyCacheTTL {
		return 0, fmt.Errorf("PDP_POLICY_CACHE_TTL must be between 0 (cache off) and %s (got %s)", maxPDPPolicyCacheTTL, ttl)
	}
	return ttl, nil
}

// DefaultRefreshTokenReuseWindow is REFRESH_TOKEN_REUSE_WINDOW when unset.
const DefaultRefreshTokenReuseWindow = 24 * time.Hour

// minRefreshTokenReuseWindow keeps the window above any per-client grace
// interval, so the row a grace check reads is never already gone.
const minRefreshTokenReuseWindow = time.Hour

func parseRefreshTokenReuseWindow(raw string) (time.Duration, error) {
	d, err := time.ParseDuration(strings.TrimSpace(raw))
	if err != nil {
		return 0, fmt.Errorf("REFRESH_TOKEN_REUSE_WINDOW is not a valid duration: %w", err)
	}
	if d < minRefreshTokenReuseWindow {
		return 0, fmt.Errorf("REFRESH_TOKEN_REUSE_WINDOW must be at least %s (got %s)", minRefreshTokenReuseWindow, d)
	}
	return d, nil
}

func checkTrustAllProxies(appEnv, value string) error {
	if appEnv == EnvProduction && strings.EqualFold(strings.TrimSpace(value), "true") {
		return fmt.Errorf("TRUST_ALL_PROXIES=true is not allowed when APP_ENV=production; set TRUSTED_PROXY_CIDRS to your proxy CIDRs")
	}
	return nil
}

// AppEncryptionKey returns the current at-rest key.
func AppEncryptionKey() []byte {
	encKeyMu.RLock()
	defer encKeyMu.RUnlock()
	return appEncryptionKey
}

// AppEncryptionPreviousKeys returns the retired decrypt-only keys.
func AppEncryptionPreviousKeys() [][]byte {
	encKeyMu.RLock()
	defer encKeyMu.RUnlock()
	return appEncryptionPrev
}

// ReplaceAppEncryptionKey replaces the current at-rest key.
func ReplaceAppEncryptionKey(k []byte) {
	encKeyMu.Lock()
	defer encKeyMu.Unlock()
	appEncryptionKey = k
}

// ReplaceAppEncryptionPreviousKeys replaces the retired decrypt-only keys.
func ReplaceAppEncryptionPreviousKeys(p [][]byte) {
	encKeyMu.Lock()
	defer encKeyMu.Unlock()
	appEncryptionPrev = p
}
