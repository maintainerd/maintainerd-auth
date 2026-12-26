package server

import (
	"context"
	"crypto/subtle"
	"errors"
	"log/slog"
	"net"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/iam"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/grpcutil"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/telemetry"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/maintainerd/maintainerd-auth/internal/user"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

const (
	defaultGRPCTimeout   = 60 * time.Second
	defaultGRPCRateLimit = 600
	defaultGRPCWindow    = time.Minute
	// defaultGRPCMaxConcurrentStreams stands in when config was never loaded.
	defaultGRPCMaxConcurrentStreams = 100
	grpcRequestIDKey                = "x-request-id"
	// grpcAppServicePrefix is the RPC path prefix for the application proto package.
	// Any method under it that is not explicitly classified is denied (fail closed);
	// infrastructure services (health, reflection) fall outside it and pass through.
	grpcAppServicePrefix = "/maintainerd.auth.v1."
	// grpcSetupTokenKey carries the SETUP_BOOTSTRAP_TOKEN on bootstrap RPCs.
	grpcSetupTokenKey = "x-setup-token"
	// grpcActClaim is the RFC 8693 §4.1 delegation claim (IAM-019). A token
	// minted by token exchange with the user's token as subject_token and the
	// service's own token as actor_token carries sub = the user's UUID and
	// act = {"sub": <actor client>}. Both are INSIDE the signed token, so a
	// caller can only act for a user who handed it their token — unlike the
	// request-body actor field and the custom on_behalf_of claim this replaces.
	// A gRPC metadata header was rejected for the same reason: the caller
	// controls it end to end.
	grpcActClaim = "act"
)

// grpcActorPreloads are the associations a delegating user needs: identities
// (for the tenant-boundary check and the tenant itself), roles/permissions so the
// AuthContext matches what the REST path builds, and the profile for attribution.
var grpcActorPreloads = []string{
	"UserIdentities.Tenant",
	"UserRoles.Role.RolePermissions.Permission",
	"Profile",
}

type grpcRequestIDContextKey struct{}

// grpcLimiter meters calls in a fixed window. With Redis the count is shared by
// every replica, through the REST limiter's script (IAM-030); without Redis, or
// while Redis is failing, each replica falls back to its own in-memory window,
// so an outage degrades to per-replica limits rather than to none or to a
// refusal of every call. One instance serves the unary and stream chains.
// Expired local buckets are swept once per window, so memory is bounded by the
// keys seen in one window.
type grpcLimiter struct {
	rdb *redis.Client
	// limit is each principal's budget for every call; pdpLimit, when > 0, is a
	// separate budget for the decision point (grpcPDPMethods).
	limit     int
	pdpLimit  int
	window    time.Duration
	mu        sync.Mutex
	buckets   map[string]grpcLimitBucket
	lastSweep time.Time
}

type grpcLimitBucket struct {
	start time.Time
	count int
}

// newGRPCLimiter is a limiter of limit calls per window, in memory only. A
// limit below 1 would refuse every call, so it takes the default.
func newGRPCLimiter(limit int, window time.Duration) *grpcLimiter {
	if limit < 1 {
		limit = defaultGRPCRateLimit
	}
	return &grpcLimiter{limit: limit, window: window, buckets: make(map[string]grpcLimitBucket)}
}

// newSharedGRPCLimiter is the serving limiter: the configured budgets, counted
// in Redis so a principal has one budget however many replicas run.
func newSharedGRPCLimiter(rdb *redis.Client) *grpcLimiter {
	l := newGRPCLimiter(config.GRPCRateLimitPerMinute, middleware.PrincipalRateWindow)
	l.rdb, l.pdpLimit = rdb, config.PDPRateLimitPerMinute
	return l
}

// principalBudget is the key and limit a principal's call to method charges.
// The decision point shares the key prefix and limit of the REST PDP, so a
// caller cannot double its budget by switching transport.
func (l *grpcLimiter) principalBudget(method string, claims *middleware.JWTClaims) (string, int) {
	prefix, limit := middleware.GRPCRateKeyPrefix, l.limit
	if _, pdp := grpcPDPMethods[method]; pdp {
		prefix, limit = middleware.PDPRateBudget(l.limit, l.pdpLimit)
	}
	return prefix + middleware.PrincipalRateKey(claims), limit
}

// take charges one call to key. When the budget is spent it returns false and
// the time left in the window.
func (l *grpcLimiter) take(ctx context.Context, key string, limit int) (bool, time.Duration) {
	if l.rdb != nil {
		if allowed, retryAfter, ok := middleware.PrincipalRateLimitHit(ctx, l.rdb, key, limit, l.window); ok {
			return allowed, retryAfter
		}
	}
	return l.takeLocal(key, limit, time.Now())
}

// spent reports whether key has used its budget, without charging it.
func (l *grpcLimiter) spent(ctx context.Context, key string, limit int) bool {
	if l.rdb != nil {
		if spent, ok := middleware.PrincipalRateLimitSpent(ctx, l.rdb, key, limit); ok {
			return spent
		}
	}
	return l.spentLocal(key, limit, time.Now())
}

func (l *grpcLimiter) takeLocal(key string, limit int, now time.Time) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if now.Sub(l.lastSweep) >= l.window {
		for k, b := range l.buckets {
			if now.Sub(b.start) >= l.window {
				delete(l.buckets, k)
			}
		}
		l.lastSweep = now
	}

	bucket := l.buckets[key]
	if bucket.start.IsZero() || now.Sub(bucket.start) >= l.window {
		l.buckets[key] = grpcLimitBucket{start: now, count: 1}
		return true, 0
	}
	if bucket.count >= limit {
		return false, bucket.start.Add(l.window).Sub(now)
	}
	bucket.count++
	l.buckets[key] = bucket
	return true, 0
}

func (l *grpcLimiter) spentLocal(key string, limit int, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	b, ok := l.buckets[key]
	return ok && now.Sub(b.start) < l.window && b.count >= limit
}

// grpcRateLimited is ResourceExhausted with google.rpc.RetryInfo, the gRPC
// Retry-After, so the caller backs off for the rest of the window.
func grpcRateLimited(ctx context.Context, retryAfter time.Duration) error {
	telemetry.RecordSecurityDenial(ctx, telemetry.DenialRateLimit)
	return apperror.ToGRPCError(apperror.NewTooManyRequestsAfter("rate limit exceeded", retryAfter))
}

func grpcUnaryInterceptors(application *Application, limiter *grpcLimiter) []grpc.UnaryServerInterceptor {
	return []grpc.UnaryServerInterceptor{
		grpcRecoveryUnaryInterceptor(),
		grpcLoggingUnaryInterceptor(),
		grpcTimeoutUnaryInterceptor(defaultGRPCTimeout),
		grpcAuthUnaryInterceptor(application, limiter),
		// After auth, so only an authorized create is remembered and the replay
		// is keyed by the verified principal (ECO-037).
		grpcIdempotencyUnaryInterceptor(grpcRedis(application)),
		// After auth so the claims are in context, and outermost of the business
		// handlers so it sees the final outcome.
		grpcAuditUnaryInterceptor(application),
		grpcutil.IncludeTotalUnaryInterceptor,
	}
}

// grpcRedis is the shared store, or nil on an instance without one.
func grpcRedis(application *Application) *redis.Client {
	if application == nil {
		return nil
	}
	return application.RedisClient
}

func grpcStreamInterceptors(application *Application, limiter *grpcLimiter) []grpc.StreamServerInterceptor {
	return []grpc.StreamServerInterceptor{
		grpcRecoveryStreamInterceptor(),
		grpcLoggingStreamInterceptor(),
		grpcTimeoutStreamInterceptor(defaultGRPCTimeout),
		grpcAuthStreamInterceptor(application, limiter),
	}
}

func grpcRecoveryUnaryInterceptor() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp any, err error) {
		defer func() {
			if recovered := recover(); recovered != nil {
				slog.ErrorContext(ctx, "gRPC panic recovered", "method", info.FullMethod, "panic", recovered, "stack", string(debug.Stack()))
				err = status.Error(codes.Internal, "internal server error")
			}
		}()
		resp, err = handler(ctx, req)
		return resp, apperror.ToGRPCError(err)
	}
}

func grpcRecoveryStreamInterceptor() grpc.StreamServerInterceptor {
	return func(srv any, stream grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) (err error) {
		defer func() {
			if recovered := recover(); recovered != nil {
				slog.ErrorContext(stream.Context(), "gRPC panic recovered", "method", info.FullMethod, "panic", recovered, "stack", string(debug.Stack()))
				err = status.Error(codes.Internal, "internal server error")
			}
		}()
		return apperror.ToGRPCError(handler(srv, stream))
	}
}

func grpcLoggingUnaryInterceptor() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		start := time.Now()
		ctx, requestID := grpcContextWithRequestID(ctx)
		resp, err := handler(ctx, req)
		_ = grpc.SetTrailer(ctx, metadata.Pairs(grpcRequestIDKey, requestID))
		logGRPC(ctx, info.FullMethod, start, err)
		return resp, err
	}
}

func grpcLoggingStreamInterceptor() grpc.StreamServerInterceptor {
	return func(srv any, stream grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
		start := time.Now()
		ctx, requestID := grpcContextWithRequestID(stream.Context())
		wrapped := &grpcContextServerStream{ServerStream: stream, ctx: ctx}
		err := handler(srv, wrapped)
		_ = grpc.SetTrailer(ctx, metadata.Pairs(grpcRequestIDKey, requestID))
		logGRPC(ctx, info.FullMethod, start, err)
		return err
	}
}

func grpcTimeoutUnaryInterceptor(timeout time.Duration) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		timeoutCtx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		return handler(timeoutCtx, req)
	}
}

func grpcTimeoutStreamInterceptor(timeout time.Duration) grpc.StreamServerInterceptor {
	return func(srv any, stream grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
		timeoutCtx, cancel := context.WithTimeout(stream.Context(), timeout)
		defer cancel()
		return handler(srv, &grpcContextServerStream{ServerStream: stream, ctx: timeoutCtx})
	}
}

func grpcAuthUnaryInterceptor(application *Application, limiter *grpcLimiter) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		authCtx, err := authenticateAndAuthorizeGRPC(ctx, application, limiter, info.FullMethod)
		if err != nil {
			return nil, err
		}
		return handler(authCtx, req)
	}
}

func grpcAuthStreamInterceptor(application *Application, limiter *grpcLimiter) grpc.StreamServerInterceptor {
	return func(srv any, stream grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
		authCtx, err := authenticateAndAuthorizeGRPC(stream.Context(), application, limiter, info.FullMethod)
		if err != nil {
			return err
		}
		return handler(srv, &grpcContextServerStream{ServerStream: stream, ctx: authCtx})
	}
}

func authenticateAndAuthorizeGRPC(ctx context.Context, application *Application, limiter *grpcLimiter, method string) (context.Context, error) {
	// Claim parsing and every handler resolve tenant uuids through this (ARC-003).
	ctx = shared.WithTenantRefs(ctx, application.TenantRefs)
	// The instance's declared ROLE is checked before anything else: it is a
	// property of the deployment that no credential can change, so a method this
	// instance does not serve at all should not cost a signature verification —
	// and refusing here means no handler on an ordinary instance can be reached
	// through a gap in the permission map.
	if err := authorizeInstanceRole(method); err != nil {
		return ctx, err
	}

	// A write method on a mixed service. Its service is registered because the
	// same service carries reads a peer needs; the method itself is orchestration
	// and belongs to the control plane.
	if _, administrative := grpcAdministrativeMethods[method]; administrative && !config.ControlPlaneEnabled {
		return ctx, status.Errorf(codes.FailedPrecondition,
			"%s modifies users and belongs to the control plane, which is disabled on this instance (CONTROL_PLANE_ENABLED is not true); gRPC here serves runtime calls only — authorization, introspection and reads. Administer users through the console/REST surface",
			method)
	}

	// Bootstrap/setup RPCs authenticate with a pre-shared token rather than a JWT:
	// at first boot no accounts or service principals exist yet. Core presents
	// SETUP_BOOTSTRAP_TOKEN to provision a system auth (system tenant + admin +
	// control service). The setup service layer additionally locks these once the
	// system tenant is active (ensureSetupOpen).
	if _, isBootstrap := grpcBootstrapMethods[method]; isBootstrap {
		return authorizeSetupBootstrap(ctx, application, limiter)
	}

	permission, protected := grpcServicePermissions[method]
	if !protected {
		// Default-deny for the application RPC surface: any maintainerd.auth.v1
		// method not explicitly classified is rejected (fail closed). Infrastructure
		// services (health, reflection) are not in the app package and pass through.
		if strings.HasPrefix(method, grpcAppServicePrefix) {
			return ctx, status.Error(codes.PermissionDenied, "method not permitted")
		}
		return ctx, nil
	}

	// Failed authentication is budgeted per peer BEFORE the signature check, so
	// a flood of forged tokens cannot buy unlimited verifications (IAM-024).
	failKey := "rl:grpc:authfail:" + grpcPeerKey(ctx)
	if limiter.spent(ctx, failKey, limiter.limit) {
		return ctx, grpcRateLimited(ctx, limiter.window)
	}
	caller, err := grpcVerifiedCaller(ctx)
	if err != nil {
		limiter.take(ctx, failKey, limiter.limit)
		return ctx, err
	}
	claims := caller.claims
	// Certificate-bound access tokens (RFC 8705 §3).
	//
	// DPoP cannot sender-constrain a gRPC call — its proof covers an HTTP method
	// and URL — so on this transport the binding is the client certificate, which
	// mTLS has already verified for every connection here. Without this check a
	// control-plane token is a plain bearer token: anyone who obtains it AND holds
	// any certificate signed by this deployment's CA could present it and inherit
	// the orchestrator's permissions. Binding it to ONE certificate means a
	// legitimate cert belonging to a different workload is not enough.
	//
	// Checked before the rate limiter so a token presented with the wrong
	// certificate cannot consume another principal's budget.
	//
	// Clients with no registered thumbprint are unaffected, so this is opt-in per
	// client and cannot break an existing caller.
	if err := enforceGRPCCertBinding(ctx, application, claims.ClientID); err != nil {
		return ctx, err
	}

	if claims.Service == "" && claims.SubjectType != "service" {
		return ctx, status.Error(codes.PermissionDenied, "service account token required")
	}
	// Service tokens carry no session, so revoking a suspended tenant's sessions
	// did not reach them (MTN-003). The tenant is the caller's own: root IT acting
	// on a suspended tenant is judged on the root tenant, which is always active.
	if !middleware.TokenTenantActive(ctx, application.TenantStatusReader, claims.TenantID) {
		return ctx, status.Error(codes.PermissionDenied, "tenant_unavailable: this token's tenant is not active")
	}
	// After the svc check, so user tokens (refused above) never create buckets.
	budgetKey, budget := limiter.principalBudget(method, claims)
	if allowed, retryAfter := limiter.take(ctx, budgetKey, budget); !allowed {
		return ctx, grpcRateLimited(ctx, retryAfter)
	}
	if grpcRequiresStepUp(method, caller.delegatedUser != "") && (claims.ACR != jwt.ACRLevel2 || !middleware.StepUpIsFresh(claims, middleware.DefaultStepUpTTLSeconds, time.Now())) {
		return ctx, status.Error(codes.PermissionDenied, "step-up authentication required")
	}
	if permission != "" {
		// A missing PDP used to SKIP the decision and let the call through, so a
		// mis-wired instance served its entire permission-gated gRPC surface
		// unauthenticated-by-policy. Every other outcome on this path denies.
		if application.AuthorizationService == nil {
			return ctx, status.Error(codes.Internal, "authorization service unavailable; refusing to serve a permission-gated method")
		}
		// TenantID must be carried: without it the policy lookup resolves the
		// principal by name across all tenants and returns the lowest service_id,
		// which is the system tenant's service — collapsing every service principal
		// onto the platform's own policies.
		if claims.TenantID == 0 {
			return ctx, status.Error(codes.PermissionDenied, "service token is not bound to a tenant")
		}
		decision := application.AuthorizationService.Authorize(ctx, iam.AuthzRequest{
			Principal: claims.Service,
			Action:    permission,
			Resource:  method,
			TenantID:  claims.TenantID,
		})
		if decision.Unavailable {
			return ctx, status.Error(codes.Unavailable, "authorization decision could not be evaluated")
		}
		if !decision.Allowed {
			return ctx, status.Error(codes.PermissionDenied, decision.Reason)
		}
	}

	auth, err := grpcAuthContext(ctx, application.UserRepo, caller)
	if err != nil {
		return ctx, err
	}
	// A delegated token never exceeds its delegator (RFC 8693): the PDP above
	// decided what the actor service may do, and the user must hold the same
	// permission themselves.
	if auth.User != nil && permission != "" && !middleware.UserHasPermission(auth.User, permission) {
		return ctx, status.Errorf(codes.PermissionDenied,
			"the delegating user does not hold %q, so the actor may not use it on their behalf", permission)
	}
	if _, requiresActor := grpcActorRequiredMethods[method]; requiresActor && auth.User == nil {
		return ctx, status.Errorf(codes.PermissionDenied,
			"%s changes state on behalf of a user, but this access token carries no %q (delegation) claim, so the change has no actor to attribute it to or to check the tenant/escalation guards against; obtain a delegated token through RFC 8693 token exchange with the user's token as subject_token and this service's token as actor_token",
			method, grpcActClaim)
	}

	ctx = middleware.WithAuthContextValue(middleware.ContextWithJWTClaims(ctx, claims), auth)
	ctx = middleware.WithCrossTenantPolicy(ctx, application.CrossTenantPolicy, grpcMutating(method))
	if permission != "" {
		ctx = middleware.WithGRPCCallAuthorizer(ctx, grpcCallAuthorizer(application, claims, permission))
	}
	return ctx, nil
}

// grpcCallAuthorizer re-asks the PDP about this call's action on a concrete
// target (IAM-013), such as a permission being wired. Another tenant is the
// cross-tenant rule's (middleware.AuthorizeCrossTenant). The coarse check above only asked
// about the RPC, so without this a system-tenant principal granted an action
// held it in every tenant. A policy resource of "*" still matches everything.
func grpcCallAuthorizer(application *Application, claims *middleware.JWTClaims, permission string) middleware.GRPCCallAuthorizer {
	actionOn := func(ctx context.Context, action, res string) error {
		d := application.AuthorizationService.Authorize(ctx, iam.AuthzRequest{
			Principal: claims.Service, Action: action, Resource: res, TenantID: claims.TenantID,
		})
		if d.Unavailable {
			return status.Error(codes.Unavailable, "authorization decision could not be evaluated")
		}
		if !d.Allowed {
			return status.Errorf(codes.PermissionDenied, "this principal's policy does not allow %q on %s", action, res)
		}
		// A delegated call never exceeds its user (RFC 8693), as for the call's own action.
		if auth := middleware.AuthFromContext(ctx); auth != nil && auth.User != nil && !middleware.UserHasPermission(auth.User, action) {
			return status.Errorf(codes.PermissionDenied, "the delegating user does not hold %q", action)
		}
		return nil
	}
	return middleware.GRPCCallAuthorizer{
		Action:   permission,
		Resource: func(ctx context.Context, res string) error { return actionOn(ctx, permission, res) },
		ActionOn: actionOn,
	}
}

// grpcActorResolver is the narrow slice of user.UserRepository needed to
// turn a delegating user into a full principal. Declared here rather than
// taking the repository interface so the resolution is testable without a
// database.
type grpcActorResolver interface {
	FindByUUID(ctx context.Context, uuid any, preloads ...string) (*user.User, error)
}

// grpcAuthContext builds the AuthContext downstream handlers read through
// middleware.AuthFromContext. Without it that lookup returned an empty context,
// so every handler that resolves its actor from the token (role mutations,
// AssignUserRoles, tenant member management) saw a nil User and denied.
//
// Tenant always comes from the verified tenant_id claim. User is populated ONLY
// from a delegated token (signed act claim, user UUID in sub), and only after the user is confirmed
// to live in the CALLER's own tenant: the actor is both the audit attribution and
// the subject of the handlers' membership/escalation guards, so a service token
// for tenant B naming a user in tenant A would otherwise borrow that user's
// standing — the cross-tenant takeover the request-body actor field allowed.
func grpcAuthContext(ctx context.Context, resolver grpcActorResolver, caller *grpcCaller) (*authctx.AuthContext, error) {
	auth := &authctx.AuthContext{}
	if caller.claims.TenantID != 0 {
		auth.Tenant = &authctx.AuthTenant{
			TenantID:   caller.claims.TenantID,
			TenantUUID: caller.claims.TenantUUID,
		}
	}
	if caller.delegatedUser == "" {
		return auth, nil
	}

	// The tenant boundary below is the whole protection; a token that names no
	// tenant has no boundary to enforce, so it may not name an actor either.
	if caller.claims.TenantID == 0 {
		return nil, status.Errorf(codes.PermissionDenied,
			"a delegated (%q) token must be tenant-bound, and this token carries no tenant_id claim", grpcActClaim)
	}
	actorUUID, err := uuid.Parse(caller.delegatedUser)
	if err != nil || actorUUID == uuid.Nil {
		return nil, status.Errorf(codes.PermissionDenied,
			"a delegated (%q) token must name the delegating user by UUID in sub", grpcActClaim)
	}
	if resolver == nil {
		// Fail closed: the alternative is running the mutation with no actor, which
		// is exactly the unattributable state this mechanism exists to prevent.
		return nil, status.Error(codes.Internal,
			"cannot resolve the delegating user on this instance")
	}
	actor, err := resolver.FindByUUID(ctx, actorUUID, grpcActorPreloads...)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to resolve the delegating user")
	}
	if actor == nil {
		return nil, status.Error(codes.PermissionDenied, "the delegating user does not exist")
	}
	// Tenant boundary. ValidateTenantAccess is the user package's own rule and
	// grants no system-tenant override, so a control-plane token still may not
	// impersonate a user it does not share a tenant with.
	if err := user.ValidateTenantAccess(actor, &user.Tenant{TenantID: caller.claims.TenantID}); err != nil {
		return nil, status.Error(codes.PermissionDenied,
			"the delegating user does not belong to this token's tenant")
	}
	// A deactivated or suspended account is a revoked one. Without this, a token
	// minted while an admin was active would keep acting as them after removal.
	if actor.Status != shared.StatusActive {
		return nil, status.Error(codes.PermissionDenied,
			"the delegating user is not active")
	}

	resolved := toUserContextByTenant(actor, caller.claims.TenantID)
	auth.User = resolved.User
	// Prefer the identity's tenant record — it carries the name/display name the
	// claim-derived one cannot. Keep the claim-derived tenant when the identity
	// row was not preloaded, so TenantUUID is never dropped.
	if resolved.Tenant != nil && resolved.Tenant.TenantUUID != uuid.Nil {
		auth.Tenant = resolved.Tenant
	}
	return auth, nil
}

// authorizeInstanceRole refuses core-provisioning RPCs on any instance that is
// not the ecosystem's system IAM.
//
// Core provisions many auth instances: one SYSTEM instance the whole maintainerd
// ecosystem is built on, plus ordinary instances a developer spins up for their
// own application and throws away. Only the first is core's to drive. Without
// this check every instance answered the orchestrator's provisioning surface, so
// anyone who could reach an ordinary instance's control-plane port — a tenant
// admin, say — was holding an API that was only ever meant for core.
//
// Both conditions FAIL CLOSED. config.IsSystemInstance reports false for the
// unset and for any unrecognised role, and the control-plane switch is re-checked
// here even though StartGRPCServer will not bind a listener without it, because
// "the listener could not exist" is an assumption about another function rather
// than a guarantee at this call site.
func authorizeInstanceRole(method string) error {
	if !grpcRequiresSystemInstance(method) {
		return nil
	}
	if !config.ControlPlaneEnabled {
		return status.Errorf(codes.FailedPrecondition,
			"%s belongs to the maintainerd control plane, which is disabled on this instance (CONTROL_PLANE_ENABLED is not true); it is a standalone deployment and serves no orchestrator surface",
			method)
	}
	if !config.IsSystemInstance() {
		return status.Errorf(codes.FailedPrecondition,
			"%s is an orchestrator-provisioning RPC and is served only by an instance declared as its ecosystem's SYSTEM auth instance; this instance declares INSTANCE_ROLE=%q (an unset or unrecognised role is treated as %q). Direct this call at the instance provisioned with INSTANCE_ROLE=%q, or administer this instance through its console/REST surface",
			method, config.InstanceRole, config.InstanceRoleRegular, config.InstanceRoleSystem)
	}
	return nil
}

// authorizeSetupBootstrap gates the gRPC SetupService with the per-instance
// bootstrap credential. When no credential is configured the whole gRPC setup
// surface is disabled (standalone instances bootstrap via the REST wizard).
//
// This only answers "is this the right secret" (a constant-time compare).
// Single use is the setup service's: ensureSetupOpen refuses every mutating
// call once the system tenant is active or SETUP_WINDOW_TTL has passed.
//
// The rate limit still applies before the credential is examined, so a guessing
// attack is throttled whatever the store says.
func authorizeSetupBootstrap(ctx context.Context, application *Application, limiter *grpcLimiter) (context.Context, error) {
	if config.SetupBootstrapToken == "" {
		return ctx, status.Error(codes.PermissionDenied, "gRPC setup is disabled")
	}
	md, _ := metadata.FromIncomingContext(ctx)
	provided := ""
	if values := md.Get(grpcSetupTokenKey); len(values) > 0 {
		provided = strings.TrimSpace(values[0])
	}
	if provided == "" {
		return ctx, status.Error(codes.Unauthenticated, "invalid setup bootstrap token")
	}
	// Per peer, so a guesser cannot spend a legitimate caller's budget.
	if allowed, retryAfter := limiter.take(ctx, "rl:grpc:setup-bootstrap:"+grpcPeerKey(ctx), limiter.limit); !allowed {
		return ctx, grpcRateLimited(ctx, retryAfter)
	}

	if subtle.ConstantTimeCompare([]byte(provided), []byte(config.SetupBootstrapToken)) != 1 {
		return ctx, status.Error(codes.Unauthenticated, "invalid setup bootstrap token")
	}

	// There is no "already spent" check here, and deliberately no ledger to hold
	// one. Whether this instance has been bootstrapped is already recorded by the
	// existence of the system tenant: the setup service reads it in
	// ensureSetupOpen and refuses every mutating call once it is there, and the
	// single-system-tenant constraint settles the case where two replicas race on
	// a genuinely fresh instance. A separate table storing that same boolean could
	// only drift from the fact it was copying.
	//
	// Who may present the credential at all is settled a layer up: with the
	// control plane on, R2 makes mTLS mandatory, so the caller has already proven
	// a client certificate signed by this deployment's CA before reaching here.

	slog.InfoContext(ctx, "gRPC bootstrap call authorized", "peer", grpcBootstrapCaller(ctx))

	return ctx, nil
}

// grpcPeerKey is the caller's network identity for rate limiting: the socket
// IP without its port (a port changes per connection).
func grpcPeerKey(ctx context.Context) string {
	p, ok := peer.FromContext(ctx)
	if !ok || p == nil || p.Addr == nil {
		return ""
	}
	if tcpAddr, ok := p.Addr.(*net.TCPAddr); ok {
		return tcpAddr.IP.String()
	}
	return p.Addr.String()
}

// grpcBootstrapCaller names the peer for the audit trail: the verified client
// certificate subject when mTLS is in play, otherwise the socket address.
func grpcBootstrapCaller(ctx context.Context) string {
	p, ok := peer.FromContext(ctx)
	if !ok || p == nil {
		return ""
	}
	if tlsInfo, ok := p.AuthInfo.(credentials.TLSInfo); ok {
		for _, chain := range tlsInfo.State.VerifiedChains {
			if len(chain) > 0 && chain[0].Subject.CommonName != "" {
				return "mtls:" + chain[0].Subject.CommonName
			}
		}
	}
	if p.Addr != nil {
		return "peer:" + p.Addr.String()
	}
	return ""
}

// grpcCaller is the verified principal behind a gRPC call: the shared JWT claims
// plus, on a delegated token, the delegating user's UUID (the token's sub).
type grpcCaller struct {
	claims        *middleware.JWTClaims
	delegatedUser string
}

func grpcVerifiedCaller(ctx context.Context) (*grpcCaller, error) {
	md, _ := metadata.FromIncomingContext(ctx)
	values := md.Get("authorization")
	if len(values) == 0 {
		return nil, status.Error(codes.Unauthenticated, "authorization metadata required")
	}
	parts := strings.SplitN(values[0], " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "bearer") || strings.TrimSpace(parts[1]) == "" {
		return nil, status.Error(codes.Unauthenticated, "bearer token required")
	}

	// Access tokens only: ValidateTokenWithContext is permissive about token_type,
	// so an ID token — routinely handed to relying parties — would otherwise
	// authenticate here as a service credential.
	rawClaims, err := jwt.ValidateAccessTokenWithContext(ctx, parts[1])
	if errors.Is(err, jwt.ErrRevocationUnknown) {
		return nil, status.Error(codes.Unavailable, "the access token could not be verified, try again later")
	}
	if err != nil {
		return nil, status.Error(codes.Unauthenticated, "invalid or expired token")
	}

	// DPoP binds a proof to an HTTP method and URL (RFC 9449 §4.2), so a
	// sender-constrained token cannot be proven over gRPC. Accepting it as a bearer
	// token here would leave a bypass for the one token type that is supposed to be
	// theft-resistant, so it is refused outright.
	if middleware.IsSenderConstrainedToken(rawClaims) {
		return nil, status.Error(codes.Unauthenticated,
			"this access token is bound to a DPoP key and cannot be used over gRPC")
	}

	// Audience (RFC 9068 §4, RFC 8725 §3.9). A token addressed to a downstream
	// API (RFC 8707 audience=storage-api, say) is that API's credential: the API
	// receives it and could replay it here as the caller. Auth accepts only a
	// token the client asked for itself, aud == client_id — the audience a
	// client_credentials grant mints when no other API is requested, which is what
	// core's control path uses, and the same rule the REST management surface
	// applies (RequireManagementClient).
	if aud, clientID := middleware.StringClaim(rawClaims, "aud"), middleware.StringClaim(rawClaims, "client_id"); aud == "" || aud != clientID {
		return nil, status.Error(codes.Unauthenticated, "this access token was issued for another audience")
	}

	sub, _ := rawClaims["sub"].(string)
	userUUID, _ := uuid.Parse(sub)
	authTime, _ := rawClaims["auth_time"].(float64)
	tenantUUIDStr := middleware.StringClaim(rawClaims, "tenant_id")
	tenantUUID, _ := uuid.Parse(tenantUUIDStr)
	claims := &middleware.JWTClaims{
		Sub:         sub,
		UserUUID:    userUUID,
		Service:     middleware.StringClaim(rawClaims, "svc"),
		SubjectType: middleware.StringClaim(rawClaims, "sub_type"),
		Scope:       middleware.StringClaim(rawClaims, "scope"),
		Audience:    middleware.StringClaim(rawClaims, "aud"),
		Issuer:      middleware.StringClaim(rawClaims, "iss"),
		JTI:         middleware.StringClaim(rawClaims, "jti"),
		ClientID:    middleware.StringClaim(rawClaims, "client_id"),
		ProviderID:  middleware.StringClaim(rawClaims, "provider_id"),
		SessionID:   middleware.StringClaim(rawClaims, "sid"),
		ACR:         middleware.StringClaim(rawClaims, "acr"),
		AuthTime:    int64(authTime),
		AMR:         middleware.StringSliceClaim(rawClaims["amr"]),
		// This path builds JWTClaims by hand rather than through
		// middleware.buildJWTClaims, so every claim it needs must be mapped here.
		// The tenant_id claim VALUE is the tenant's opaque UUID; keep it and resolve
		// it back to the internal PK for TenantID (mirrors buildJWTClaims).
		TenantUUID: tenantUUID,
		TenantID:   shared.TenantIDByUUIDString(ctx, tenantUUIDStr),
	}
	caller := &grpcCaller{claims: claims}
	// Delegation is read straight off the VERIFIED claim set: the signature is
	// what makes the delegating user unforgeable by the caller. The actor named
	// in act must be the client presenting the token, or the token was minted
	// for someone else's delegation (a WIF act names an external subject).
	if raw, present := rawClaims[grpcActClaim]; present {
		act, _ := raw.(map[string]any)
		actor, _ := act["sub"].(string)
		if actor == "" || actor != claims.ClientID {
			return nil, status.Error(codes.Unauthenticated, "the act claim does not name the client presenting this token")
		}
		claims.Actor = actor
		caller.delegatedUser = strings.TrimSpace(sub)
	}
	return caller, nil
}

func logGRPC(ctx context.Context, method string, start time.Time, err error) {
	code := status.Code(err)
	addr := ""
	if p, ok := peer.FromContext(ctx); ok {
		if tcpAddr, ok := p.Addr.(*net.TCPAddr); ok {
			addr = tcpAddr.IP.String()
		} else if p.Addr != nil {
			addr = p.Addr.String()
		}
	}
	slog.InfoContext(ctx, "gRPC request", "method", method, "code", code.String(), "duration_ms", time.Since(start).Milliseconds(), "peer", addr, "request_id", grpcRequestIDFromContext(ctx))
}

func grpcContextWithRequestID(ctx context.Context) (context.Context, string) {
	requestID := grpcRequestIDFromMetadata(ctx)
	if requestID == "" {
		requestID = uuid.NewString()
	}
	return context.WithValue(ctx, grpcRequestIDContextKey{}, requestID), requestID
}

func grpcRequestIDFromContext(ctx context.Context) string {
	requestID, _ := ctx.Value(grpcRequestIDContextKey{}).(string)
	return requestID
}

func grpcRequestIDFromMetadata(ctx context.Context) string {
	md, _ := metadata.FromIncomingContext(ctx)
	for _, key := range []string{grpcRequestIDKey, "request-id", "x-correlation-id", "correlation-id"} {
		if values := md.Get(key); len(values) > 0 && strings.TrimSpace(values[0]) != "" {
			return strings.TrimSpace(values[0])
		}
	}
	return ""
}

type grpcContextServerStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (s *grpcContextServerStream) Context() context.Context {
	return s.ctx
}

// enforceGRPCCertBinding rejects a certificate-bound token presented by a peer
// whose certificate is not the one it was bound to.
func enforceGRPCCertBinding(ctx context.Context, application *Application, clientID string) error {
	if application == nil || application.ClientService == nil || clientID == "" {
		return nil
	}
	expected := application.ClientService.BoundCertThumbprint(ctx, clientID)
	if expected == "" {
		// Not certificate-bound; an ordinary bearer token for this transport.
		return nil
	}

	presented, ok := grpcutil.PeerCertThumbprint(ctx)
	if !ok {
		// The token says it may only be used with a certificate and this
		// connection presented none. Failing open here would make the binding
		// advisory, which is the same as not having it.
		slog.WarnContext(ctx, "certificate-bound token presented without a client certificate", "client_id", clientID)
		return status.Error(codes.Unauthenticated,
			"this access token is bound to a client certificate, which this connection did not present")
	}
	if subtle.ConstantTimeCompare([]byte(presented), []byte(expected)) != 1 {
		slog.WarnContext(ctx, "certificate-bound token presented with the wrong certificate", "client_id", clientID)
		return status.Error(codes.Unauthenticated,
			"this access token is bound to a different client certificate")
	}
	return nil
}
