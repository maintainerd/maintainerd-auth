package middleware

import (
	"net/http"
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
// endpoint, skipped it (TEN-001). The operator path — the tenant's console
// client or console host — is not gated, so operators can still reach the
// console for the tenant they need to un-suspend. An identity that names no
// tenant is passed through (the handler rejects an unknown client), but a
// resolver error fails CLOSED, because "we could not read the tenant's status"
// must not silently mean "active".
func AuthEndpointTenantStatusMiddleware(resolver TenantGateResolver) func(http.Handler) http.Handler {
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
				if !t.Console && !strings.EqualFold(strings.TrimSpace(t.Status), shared.StatusActive) {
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
