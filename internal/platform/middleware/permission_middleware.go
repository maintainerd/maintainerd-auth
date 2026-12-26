package middleware

import (
	"context"
	"net/http"

	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
	"github.com/maintainerd/maintainerd-auth/internal/platform/telemetry"
)

// AccessDenied is one authenticated request refused for want of a permission.
type AccessDenied struct {
	TenantID, ActorUserID int64
	IP                    string
	RequiredPermissions   []string
}

type accessDeniedKey struct{}

// AccessDeniedMiddleware puts record on every request; PermissionMiddleware
// calls it when it refuses one, so a durable AUTHZ/failure event exists for
// each denial. The routers mount it at their root (ARC-003).
func AccessDeniedMiddleware(record func(ctx context.Context, d AccessDenied)) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), accessDeniedKey{}, record)))
		})
	}
}

// PermissionMiddleware ensures the user has at least one of the required permissions
func PermissionMiddleware(requiredPermissions []string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			auth := AuthFromRequest(r)
			if auth.User == nil {
				resp.UserNotInContext(w)
				return
			}

			// Check user permission
			if !hasAnyPermission(auth.User, requiredPermissions) {
				// Failed authorization is a security-relevant event (NIST AU-2 /
				// PCI 10.2.4): meter it for alerting on privilege probing, and record
				// a durable AUTHZ/failure auth event with the actor + required perms.
				telemetry.RecordSecurityDenial(r.Context(), telemetry.DenialPermission)
				if record, _ := r.Context().Value(accessDeniedKey{}).(func(context.Context, AccessDenied)); record != nil {
					denied := AccessDenied{ActorUserID: auth.User.UserID, IP: ClientIPFromContext(r.Context()), RequiredPermissions: requiredPermissions}
					if auth.Tenant != nil {
						denied.TenantID = auth.Tenant.TenantID
					}
					record(r.Context(), denied)
				}
				resp.Error(w, http.StatusForbidden, "Insufficient permissions")
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// UserHasPermission reports whether the resolved principal holds a permission.
//
// Exported for handlers that authorize per-RESOURCE rather than per-route: a
// route permission is all-or-nothing, but "your own profile, or anyone's if you
// administer users" cannot be expressed as a route gate.
func UserHasPermission(user *authctx.AuthUser, permission string) bool {
	return hasAnyPermission(user, []string{permission})
}

// hasAnyPermission checks if the user has at least one of the required permissions
func hasAnyPermission(user *authctx.AuthUser, required []string) bool {
	userPerms := make(map[string]bool)

	// Collect user permissions
	for _, role := range user.Roles {
		for _, perm := range role.Permissions {
			userPerms[perm.Name] = true
		}
	}

	// Check if any required permission is present
	for _, rp := range required {
		if userPerms[rp] {
			return true
		}
	}

	return false
}
