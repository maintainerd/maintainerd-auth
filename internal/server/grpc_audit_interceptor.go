package server

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"google.golang.org/grpc"
)

// grpcAuditUnaryInterceptor is the gRPC backstop of the management audit log
// (R17, ARC-002): every MUTATING call leaves at least one row.
//
// The services record their own detailed row (resource, before/after), so a
// call whose service wrote one gets nothing more here. This floor row is for
// the rest: a refused or failed call, and any RPC whose service records
// nothing. It cannot see the resource, so it records WHO called WHAT and
// whether it succeeded. The caller is also put on the audit trail, so the
// service's own row names the service principal, which has no user id.
func grpcAuditUnaryInterceptor(application *Application) grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context,
		req any,
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (any, error) {
		// The trail learns the target tenant when the cross-tenant rule grants
		// the call on another tenant (MTN-013).
		ctx, trail := middleware.WithAuditTrail(ctx)
		action, resourceType, mutating := grpcAuditTarget(info.FullMethod)
		claims := middleware.JWTClaimsFromContext(ctx)
		principal, audited := grpcAuditCaller(ctx, claims, info.FullMethod)
		if mutating && audited {
			trail.SetCaller(middleware.AuditCaller{Transport: "grpc", Method: info.FullMethod, Principal: principal})
		}

		resp, err := handler(ctx, req)

		// Reads are not audited: they would swamp the log and the REST surface
		// does not audit them either.
		if application == nil || application.AuditLogger == nil || !mutating || !audited || trail.Written() {
			return resp, err
		}

		var tenantID, actorTenantID int64
		if claims != nil {
			tenantID, actorTenantID = claims.TenantID, claims.TenantID
			if target := trail.Target(); target != 0 {
				tenantID = target
			}
		}
		outcome := "success"
		if err != nil {
			outcome = "failure"
		}

		_ = application.AuditLogger.Log(ctx, auditlog.LogEntry{
			TenantID:      tenantID,
			ActorTenantID: actorTenantID,
			Action:        action,
			ResourceType:  resourceType,
			// The calling principal, as carried by the token (or the mTLS peer on
			// setup RPCs). The internal actor_client_id is not resolvable here
			// without a lookup per call, so the principal is recorded in the change
			// payload instead.
			ResourceID: "",
			Changes:    grpcAuditChanges(info.FullMethod, principal),
			Outcome:    outcome,
		})

		return resp, err
	}
}

// grpcAuditCaller names the principal of a call, and reports whether the call
// is audited at all. With claims it is the token's principal and the tenant is
// the token's (recorded by the caller).
//
// Without a JWT, the one legitimate way to reach a handler is the setup
// window: bootstrap RPCs authenticate by x-setup-token + mTLS (see
// authorizeSetupBootstrap), yet they perform the most security-relevant
// mutations of an install's life (system tenant, first admin, control
// service), so they are audited. The principal is the mTLS peer identity the
// setup interceptor already relies on; tenant stays 0 (recorded as NULL)
// because these mutations happen before any tenant exists. Every other
// claims-less call is not audited: it was rejected before reaching a handler.
func grpcAuditCaller(ctx context.Context, claims *middleware.JWTClaims, fullMethod string) (string, bool) {
	if claims != nil {
		return grpcAuditPrincipal(claims), true
	}
	if _, isBootstrap := grpcBootstrapMethods[fullMethod]; !isBootstrap {
		return "", false
	}
	if principal := grpcBootstrapCaller(ctx); principal != "" {
		return principal, true
	}
	// Never log a blank "who". The call was still authorized by the pre-shared
	// credential, so name the credential class.
	return "setup-token", true
}

// Audit actions that several RPC name verbs map onto.
const (
	auditActionCreate = "create"
	auditActionUpdate = "update"
)

// grpcAuditActions maps an RPC name's verb to its audit action. A verb missing
// here is taken for a read, which leaves no row and no caller on the service's
// own (ECO-043), so TestGRPCAuditTarget_CoversEveryMutatingRPC walks every RPC.
var grpcAuditActions = []struct{ verb, action string }{
	{"Create", auditActionCreate},
	{"Update", auditActionUpdate},
	{"Delete", "delete"},
	{"Set", auditActionUpdate},
	{"Add", "add"},
	{"Assign", "assign"},
	{"Remove", "remove"},
	{"Rotate", "rotate"},
	{"Register", auditActionCreate},
	// ForceUserPasswordChange, VerifyUserEmail and VerifyUserPhone flip a user's state.
	{"Force", auditActionUpdate},
	{"Verify", auditActionUpdate},
	// Ensure* is get-or-create (the SetupService convergence RPCs: EnsureRole,
	// EnsureControlClient, ...) and Complete* finalizes state (CompleteSetup
	// activates the system tenant; CompleteUserAccount flips account state).
	{"Ensure", auditActionCreate},
	{"Complete", auditActionUpdate},
	// Invite* sends an invitation that grants a role on acceptance (ECO-038).
	{"Invite", auditActionCreate},
}

// grpcAuditTarget maps a gRPC method to an (action, resourceType) pair, and reports
// whether the method mutates anything at all.
func grpcAuditTarget(fullMethod string) (action string, resourceType string, mutating bool) {
	idx := strings.LastIndex(fullMethod, "/")
	if idx < 0 || idx == len(fullMethod)-1 {
		return "", "", false
	}
	for _, a := range grpcAuditActions {
		if resource, ok := strings.CutPrefix(fullMethod[idx+1:], a.verb); ok {
			if resource == "" {
				resource = "unknown"
			}
			return a.action, strings.ToLower(resource), true
		}
	}
	// Get/List/Introspect/Authorize and anything else non-mutating.
	return "", "", false
}

// grpcAuditPrincipal names the calling principal as carried by the token: the
// service (`svc`) claim when present, the bare subject otherwise — never blank.
func grpcAuditPrincipal(claims *middleware.JWTClaims) string {
	if claims.Service != "" {
		return claims.Service
	}
	return claims.Sub
}

// grpcAuditChanges records the calling principal and the exact method, so a reviewer
// can tell which control-plane service (or, on setup RPCs, which mTLS peer) made
// the call. Marshalled rather than concatenated: the setup principal embeds a
// certificate CommonName, which the deployment's operator controls, and a quote
// in it would otherwise corrupt the JSON and make the logger DROP the row.
func grpcAuditChanges(fullMethod string, principal string) string {
	// A struct of strings always encodes.
	payload, _ := json.Marshal(middleware.AuditCaller{Transport: "grpc", Method: fullMethod, Principal: principal})
	return string(payload)
}
