package middleware

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// CrossTenantPolicy is what the cross-tenant authorizer needs from the
// platform. internal/app implements it over the tenant service and the PDP.
type CrossTenantPolicy interface {
	// RootTenantID is the root (system) tenant's id, from the database or its
	// cache, never from the request.
	RootTenantID(ctx context.Context) (int64, error)
	// AllowOnTenant asks the PDP whether principal may perform action on the
	// target tenant (resource mrn:auth:<slug>::tenant/<uuid>).
	AllowOnTenant(ctx context.Context, principal CrossTenantPrincipal, action string, targetTenantID int64) error
}

// CrossTenantPrincipal is the PDP principal of the verified credential: its
// service (a service token, or the actor of a delegated token), else its user.
type CrossTenantPrincipal struct {
	Service  string
	UserUUID uuid.UUID
	TenantID int64 // the principal's own tenant
}

type crossTenantKey struct{}

type crossTenantInstall struct {
	policy   CrossTenantPolicy
	mutating bool
}

// WithCrossTenantPolicy installs the cross-tenant policy for one request.
// mutating says whether the call changes state, which decides step-up. The
// REST router and the gRPC interceptor install it from the one instance the
// composition root builds.
func WithCrossTenantPolicy(ctx context.Context, p CrossTenantPolicy, mutating bool) context.Context {
	return context.WithValue(ctx, crossTenantKey{}, crossTenantInstall{policy: p, mutating: mutating})
}

// CrossTenantPolicyMiddleware installs p on every REST request. A request is
// mutating unless it is a GET, HEAD or OPTIONS.
func CrossTenantPolicyMiddleware(p CrossTenantPolicy) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mutating := r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions
			next.ServeHTTP(w, r.WithContext(WithCrossTenantPolicy(r.Context(), p, mutating)))
		})
	}
}

func crossTenantDenied(msg string) error { return apperror.NewForbidden(msg) }

// IsRootActor reports whether the caller's own tenant is the root tenant. It
// is the only place a caller's tenant is compared with the root tenant
// (MTN-004); create-tenant and the tenant listing use it, since they have no
// target tenant to authorize against.
func IsRootActor(ctx context.Context) (bool, error) {
	in, _ := ctx.Value(crossTenantKey{}).(crossTenantInstall)
	scope := tenancy.FromContext(ctx)
	if in.policy == nil || scope == nil || scope.ActorTenant == 0 {
		return false, crossTenantDenied("cross-tenant access cannot be verified")
	}
	root, err := in.policy.RootTenantID(ctx)
	if err != nil || root == 0 {
		return false, crossTenantDenied("cross-tenant access cannot be verified")
	}
	return scope.ActorTenant == root, nil
}

// AuthorizeCrossTenant is the one rule (R2 in
// tickets/13-multi-tenancy/TARGET-MODEL.md) that lets a caller act on a tenant
// other than its own, for REST and gRPC alike:
//
//  1. The caller's own tenant may always be named; same-tenant rules apply.
//  2. Otherwise the caller's own tenant must be the root tenant.
//  3. A user must hold action (the route or RPC permission) themselves.
//  4. The PDP must allow action on the target tenant's MRN, so root IT can be
//     granted some tenants and not others. Membership rows play no part.
//  5. A human changing state needs a fresh step-up.
//
// On success the returned context carries the target's scope, marked
// CrossTenant when it is another tenant. Every failure fails closed (no policy
// installed, no root tenant, no credential, zero ids) and is a 403, except a
// non-root caller naming another tenant: that gets the 404 of a missing one.
func AuthorizeCrossTenant(ctx context.Context, action string, targetTenantID int64) (context.Context, error) {
	scope := tenancy.FromContext(ctx)
	if scope == nil || scope.ActorTenant == 0 || targetTenantID == 0 {
		return ctx, crossTenantDenied("this caller is not bound to a tenant")
	}
	if targetTenantID == scope.ActorTenant {
		return ctx, nil
	}
	root, err := IsRootActor(ctx)
	if err != nil {
		return ctx, err
	}
	if !root {
		// A regular tenant must not learn that another tenant exists: answer
		// exactly like a missing tenant (R3, TST-013).
		return ctx, apperror.NewNotFound("tenant not found")
	}
	auth := AuthFromContext(ctx)
	claims := JWTClaimsFromContext(ctx)
	principal := CrossTenantPrincipal{TenantID: scope.ActorTenant}
	if claims != nil {
		principal.Service = claims.Service
	}
	if auth.User != nil {
		principal.UserUUID = auth.User.UserUUID
		if action == "" || !UserHasPermission(auth.User, action) {
			return ctx, crossTenantDenied("you do not hold the permission for this action")
		}
	}
	if principal.Service == "" && principal.UserUUID == uuid.Nil {
		return ctx, crossTenantDenied("this credential names no principal")
	}
	in, _ := ctx.Value(crossTenantKey{}).(crossTenantInstall)
	if err := in.policy.AllowOnTenant(ctx, principal, action, targetTenantID); err != nil {
		return ctx, err
	}
	if auth.User != nil && in.mutating && (claims == nil || claims.ACR != jwt.ACRLevel2 || !StepUpIsFresh(claims, DefaultStepUpTTLSeconds)) {
		return ctx, apperror.NewForbidden("step-up authentication required")
	}
	AuditTrailFromContext(ctx).SetTarget(targetTenantID)
	return tenancy.With(ctx, &tenancy.Scope{
		TenantID:    targetTenantID,
		TenantUUID:  shared.TenantUUIDByID(ctx, targetTenantID),
		ActorTenant: scope.ActorTenant,
		CrossTenant: true,
	}), nil
}

// RootITOn reports whether ctx is root IT acting on tenantID: a granted
// cross-tenant scope on it, or a root-tenant caller on the root tenant itself.
// Services use it for the platform-only parts of the member rules (adding
// members, assigning an owner); it never grants access by itself.
func RootITOn(ctx context.Context, tenantID int64) bool {
	scope := tenancy.FromContext(ctx)
	if scope == nil || scope.TenantID != tenantID {
		return false
	}
	if scope.CrossTenant {
		return true
	}
	root, err := IsRootActor(ctx)
	return err == nil && root
}

// FixedCrossTenantPolicy is a CrossTenantPolicy with a fixed root tenant whose
// PDP answers Deny (nil allows). It is intended for tests.
type FixedCrossTenantPolicy struct {
	RootID int64
	Deny   error
}

func (p FixedCrossTenantPolicy) RootTenantID(context.Context) (int64, error) { return p.RootID, nil }

func (p FixedCrossTenantPolicy) AllowOnTenant(context.Context, CrossTenantPrincipal, string, int64) error {
	return p.Deny
}

// RequireRootTenant refuses a REST caller whose own tenant is not the root
// tenant, for deployment-global surfaces such as the signing keys. The route
// permission is seeded only in the root tenant; this is the defence in depth.
func RequireRootTenant(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if root, err := IsRootActor(r.Context()); err != nil || !root {
			resp.Error(w, http.StatusForbidden, "This operation is reserved to the root tenant")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// CrossTenantRoute scopes a REST subtree to the tenant named by its
// {tenant_uuid} path parameter, through AuthorizeCrossTenant (MTN-004,
// Keycloak master-realm style): root IT administers another tenant's users,
// clients and IAM with the same handlers, which read the rewritten scope. It
// asks tenant:read for reads and tenant:update for changes (with the cross-
// tenant step-up); each inner route still checks its own permission. It must
// run after the principal is resolved. resolve maps the UUID to the tenant id,
// or 0 when no live tenant has it.
func CrossTenantRoute(resolve func(ctx context.Context, tenantUUID uuid.UUID) (int64, error)) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tenantUUID, err := uuid.Parse(chi.URLParam(r, "tenant_uuid"))
			if err != nil {
				resp.Error(w, http.StatusBadRequest, "Invalid tenant UUID")
				return
			}
			target, err := resolve(r.Context(), tenantUUID)
			if err != nil || target == 0 {
				resp.Error(w, http.StatusNotFound, "Tenant not found")
				return
			}
			action := "tenant:update"
			if r.Method == http.MethodGet || r.Method == http.MethodHead {
				action = "tenant:read"
			}
			ctx, err := AuthorizeCrossTenant(r.Context(), action, target)
			if err != nil {
				// Only root IT may learn that another tenant exists: anyone else
				// gets the answer a missing tenant gets (no existence oracle).
				if root, rerr := IsRootActor(r.Context()); rerr != nil || !root {
					resp.Error(w, http.StatusNotFound, "Tenant not found")
					return
				}
				resp.HandleServiceError(w, r, "Access denied", err)
				return
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
