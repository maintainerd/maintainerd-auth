/**
 * Post-authentication routing
 *
 * Single source of truth for console routing after a hosted identity OAuth
 * login. Registration, email verification, and profile completion now belong
 * to the public identity surface, so console users land on their tenant
 * dashboard once an account session is available.
 *
 * The tenant is identified by the host subdomain (resolved by the backend
 * tenant-bootstrap endpoint into `currentTenant`), never by a URL path segment —
 * so console routes are flat (`/dashboard`, `/users`, …) and the same path means
 * "this tenant's page" on every tenant subdomain.
 */

import type { AccountEntity } from '@/services/api/auth/types'
import type { TenantEntity } from '@/services/api/tenants/types'

export const LOGIN_ROUTE = '/login'
const NO_ACCESS_ROUTE = '/no-access'
export const DASHBOARD_ROUTE = '/dashboard'

/**
 * Who may open a route, declared on the route itself (`handle.access` in
 * app/routes.tsx) rather than kept in path lists here (UIX-110):
 *
 *  - `open`      never gated: the setup wizard, no-access, service-unavailable,
 *                and the OAuth callback, which routes itself after the exchange.
 *  - `guest`     the landing / login page: shows a Sign in button to a
 *                visitor, sends a signed-in user home.
 *  - `public`    renders for a visitor without starting the hosted sign-in
 *                (the post-logout landing); a session still gets the tenant check.
 *  - `protected` the default: a visitor starts the hosted-identity OAuth flow.
 *
 * Public routes let logout land on the login page instead of looping through SSO.
 */
export type RouteAccess = 'open' | 'guest' | 'public' | 'protected'

export interface RouteHandle {
  access?: RouteAccess
}

/** The deepest access a matched route declares; undeclared routes are protected. */
export function accessOf(matches: readonly { handle?: unknown }[]): RouteAccess {
  for (let i = matches.length - 1; i >= 0; i--) {
    const access = (matches[i].handle as RouteHandle | undefined)?.access
    if (access) return access
  }
  return 'protected'
}

export function isPublicAccess(access: RouteAccess): boolean {
  return access !== 'protected'
}

export function dashboardRoute(): string {
  return DASHBOARD_ROUTE
}

export function resolvePostAuthRoute(): string {
  // The tenant is fixed by the host subdomain, so every tenant's post-auth home
  // is simply the (flat) dashboard route on the current host.
  return dashboardRoute()
}

export interface GuardContext {
  access: RouteAccess
  isAuthenticated: boolean
  account: AccountEntity | null | undefined
  tenant: TenantEntity | null | undefined
}

/**
 * The single source of truth for "should this URL be allowed to render, and if
 * not, where should we send the user?" — given the current path and session.
 *
 * Returns a path to redirect to, or `null` to render the requested route.
 * Used by the app bootstrap gate on first load/reload and by the runtime route
 * guard, so login and dashboard gating lives here instead of being scattered
 * across pages. (Registration, email verification, and profile completion
 * belong to the hosted identity surface and no longer render here.)
 *
 * Callers must only invoke this once auth+tenant initialization has completed
 * (otherwise account/tenant are not yet known).
 */
export function resolveGuardRedirect(ctx: GuardContext): string | null {
  const { access, isAuthenticated, account, tenant } = ctx

  // First-run setup, the status pages and the OAuth callback are never gated.
  // The callback owns its own routing: it exchanges the code, refreshes the
  // account, then navigates to the caller's return_to; the tenant-isolation
  // rule here mid-exchange preempted that with /no-access.
  if (access === 'open') return null

  // The landing / login page is off-limits to authenticated users: send them
  // home. Unauthenticated visitors rest there.
  if (access === 'guest') return isAuthenticated ? resolvePostAuthRoute() : null

  // Unauthenticated visits to protected pages are RouteGuard's: it starts the
  // hosted identity OAuth flow.
  if (!isAuthenticated) return null

  // Tenant isolation (defense-in-depth): the host's resolved tenant must match
  // the signed-in user's tenant. Both are keyed by the tenant `name`. The host's
  // tenant is the one the backend resolved into `currentTenant`; when it is
  // unknown, we do not block.
  const hostTenant = tenant?.name
  const ownTenant = account?.tenant?.name
  if (hostTenant && ownTenant && hostTenant !== ownTenant) return NO_ACCESS_ROUTE

  return null
}
