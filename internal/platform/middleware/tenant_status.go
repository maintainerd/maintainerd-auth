package middleware

import (
	"context"
	"net/http"
	"slices"
	"strings"

	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// AuthEndpointTenantStatusMiddleware refuses end-user authentication for a
// tenant that is not active.
//
// Suspending or deactivating a tenant in the console previously changed nothing:
// no code path compared a tenant's status before authenticating, so login,
// registration and token issuance all kept working. This is the enforcement for
// that switch, and it sits pre-auth for the same reason the maintenance gate
// does — a suspended tenant must not be able to mint a session at all.
//
// The tenants checked are the ones the request authenticates against (every
// client it names) and its trusted request host (see gateTenants); keyed on the
// host alone, any caller off the tenant's subdomain, and the whole token
// endpoint, skipped it (TEN-001). The tenant's own console is gated too
// (MTN-003): a suspended or deactivated tenant admits no sign-in at all, its own
// admins included, as a disabled Keycloak realm does. Root IT lifts the state
// from the root tenant's console, which the root tenant's clients and host
// reach (the root tenant cannot be suspended). An identity that names no
// tenant is passed through (the handler rejects an unknown client), but a
// resolver error fails CLOSED, because "we could not read the tenant's status"
// must not silently mean "active".
//
// A pending tenant (created, no owner yet) is admitted only on
// pendingInvitePaths: the invite registration through which its first owner
// joins (MTN-006), with what its page asks on the way. Only an invite token root
// IT sent can register there.
func AuthEndpointTenantStatusMiddleware(resolver TenantGateResolver, pendingInvitePaths ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if resolver == nil {
				next.ServeHTTP(w, r)
				return
			}

			r, tenants, err := gateTenants(r, resolver)
			if err != nil {
				resp.ErrorWithCode(w, http.StatusForbidden, "tenant_unavailable", tenantUnavailableMessage)
				return
			}
			for _, t := range tenants {
				if strings.EqualFold(strings.TrimSpace(t.Status), shared.StatusPending) && slices.Contains(pendingInvitePaths, r.URL.Path) {
					continue
				}
				if !tenantStatusActive(t.Status) {
					resp.ErrorWithCode(w, http.StatusForbidden, "tenant_unavailable", tenantUnavailableMessage)
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// Deliberately does not distinguish suspended from inactive or unknown: the
// end user cannot act on the difference, and the distinction would disclose
// tenant lifecycle state to anonymous callers.
const tenantUnavailableMessage = "This organization is not available. Please contact your administrator."

func tenantStatusActive(status string) bool {
	return strings.EqualFold(strings.TrimSpace(status), shared.StatusActive)
}

// TenantStatusReader reads a tenant's lifecycle status by its internal id. ok is
// false when no live tenant has that id; err is a lookup failure.
type TenantStatusReader interface {
	TenantStatusByID(ctx context.Context, tenantID int64) (status string, ok bool, err error)
}

// TokenTenantActive reports whether a credential bound to tenantID may still be
// used. Session-less credentials (client_credentials, exchanged and delegated
// tokens) are never session-checked, so suspending a tenant did not reach them
// until they expired (MTN-003). A lookup failure or a missing tenant fails
// closed. tenantID 0 (an unbound token) and an unwired reader are left to the
// caller's other checks.
func TokenTenantActive(ctx context.Context, reader TenantStatusReader, tenantID int64) bool {
	if reader == nil || tenantID == 0 {
		return true
	}
	status, ok, err := reader.TenantStatusByID(ctx, tenantID)
	return err == nil && ok && tenantStatusActive(status)
}

// TokenTenantStatusMiddleware refuses a bearer token whose tenant is not active.
// It is for routes that take service credentials and do not run
// UserContextMiddleware, which checks the tenant of user principals itself.
func TokenTenantStatusMiddleware(reader TenantStatusReader) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if c := JWTClaimsFromRequest(r); c != nil && !TokenTenantActive(r.Context(), reader, c.TenantID) {
				resp.ErrorWithCode(w, http.StatusForbidden, "tenant_unavailable", tenantUnavailableMessage)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
