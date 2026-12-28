/**
 * The identity app's one boot sequence (UIX-110), the same shape as the
 * console's: tenant resolution, then the session, then render.
 *
 * Both results are server state, so they live in the TanStack Query cache under
 * `bootKeys` and nowhere else. AppBootstrap runs the two queries in that order;
 * `resolveBootState` is the only reader that turns them into what the app
 * shows.
 */
import { queryOptions, type QueryClient } from '@tanstack/react-query'
import type { NavigateFunction } from 'react-router-dom'
import { fetchTenantBootstrap, validateAuthentication } from '@/services'
import { setLimitRedirectHandler } from '@/services/api/client'
import type { AccountEntity } from '@/services/api/auth/types'
import type { TenantBootstrap } from '@/services/api/tenants/types'
import { setTenantBootstrapContext } from '@/utils/clientContext'
import { needsSession, type RouteHandle } from '@/utils/postAuthRoute'

export type BootState = { phase: 'loading' } | { phase: 'service-unavailable' } | { phase: 'unknown-address' } | { phase: 'ready' }

/**
 * Where the session stands.
 *
 *  - `unknown`       boot has not resolved yet. NEVER treat as anonymous.
 *  - `authenticated` the backend confirmed a session.
 *  - `anonymous`     the backend said there is no session (401/403).
 *  - `error`         we could not reach the backend, so we do not know. Also
 *                    not anonymous: bouncing the user to sign-in here logs out
 *                    a good session over a transient blip.
 */
export type AuthStatus = 'unknown' | 'authenticated' | 'anonymous' | 'error'

export const bootKeys = {
  tenant: ['boot', 'tenant'] as const,
  session: ['boot', 'session'] as const,
}

// The host never changes for the page's life, so neither result goes stale on
// its own: a sign-in, a sign-out or a refresh writes the session explicitly.
const BOOT_QUERY = { staleTime: Infinity, gcTime: Infinity, retry: false } as const

/**
 * The host's tenant. The full window host is sent as `?domain=` and the backend
 * resolves the tenant; an explicit OAuth client_id only lets it pick a
 * client-attached theme. The resolved tenant slug and default identity client
 * are published to the client-context registry so the public API layer can
 * attach the right context to later calls. One key whatever the client_id, so
 * a re-resolve for a new client keeps showing the current tenant meanwhile.
 */
export function tenantQuery(clientId?: string) {
  return queryOptions({
    queryKey: bootKeys.tenant,
    queryFn: async (): Promise<TenantBootstrap> => {
      const bootstrap = await fetchTenantBootstrap(window.location.host, clientId)
      setTenantBootstrapContext({ tenantSlug: bootstrap.tenant.name, defaultClientId: bootstrap.client?.client_id })
      return bootstrap
    },
    ...BOOT_QUERY,
  })
}

export const sessionQuery = queryOptions({
  queryKey: bootKeys.session,
  queryFn: async (): Promise<AccountEntity | null> => (await validateAuthentication()) ?? null,
  ...BOOT_QUERY,
})

/** The four-state session verdict from the session query's state. */
export function authStatusOf(query: { status: 'pending' | 'error' | 'success'; data?: AccountEntity | null }): AuthStatus {
  if (query.status === 'pending') return 'unknown'
  if (query.status === 'error') return 'error'
  return query.data ? 'authenticated' : 'anonymous'
}

/**
 * Sign-out on this side: the session is gone and so is every per-user query.
 * The tenant stays: it belongs to the host, not the session.
 */
export function endSession(queryClient: QueryClient): void {
  queryClient.removeQueries({ predicate: (query) => query.queryKey[0] !== 'boot' })
  queryClient.setQueryData(bootKeys.session, null)
}

let checking: Promise<void> | null = null

/**
 * Asks the server whether the session this tab believes in still exists, once at
 * a time. It may have ended elsewhere: a sign-out in another tab, "sign out
 * everywhere", an administrator. Then the guard leads to the sign-in page instead
 * of leaving somebody's data on the screen (UIX-356).
 */
export function checkSession(queryClient: QueryClient): Promise<void> {
  const known = queryClient.getQueryData<AccountEntity | null>(bootKeys.session)
  if (!known) return Promise.resolve()
  checking ??= validateAuthentication()
    .then((fresh) => {
      // Somebody else signed in: nothing of the first person may stay.
      if (fresh?.user_id !== known.user_id) endSession(queryClient)
      if (fresh) queryClient.setQueryData(bootKeys.session, fresh)
    })
    // No verdict: an outage is not a sign-out.
    .catch(() => undefined)
    .finally(() => { checking = null })
  return checking
}

/** What the status page is told: the tenant's maintenance notice, and where to go back to. */
export interface ServiceUnavailableState {
  maintenance: { message?: string; until?: number }
  from: string
}

/**
 * Routes the client's service-level redirects (maintenance, suspended tenant)
 * through the router: the module-level interceptor cannot navigate. A state
 * seen before registration is replayed on it. Returns the unregister.
 */
export function routeLimitRedirects(navigate: NavigateFunction): () => void {
  setLimitRedirectHandler((redirect) => {
    if (redirect.kind === 'tenant_unavailable') {
      navigate('/tenant-unavailable', { replace: true })
      return
    }
    const { pathname, search } = window.location
    // A second refusal of the same page load must not make the status page its own way back.
    if (pathname === '/service-unavailable') return
    navigate('/service-unavailable', {
      replace: true,
      state: { maintenance: { message: redirect.message, until: redirect.until }, from: pathname + search } satisfies ServiceUnavailableState,
    })
  })
  return () => setLimitRedirectHandler(null)
}

interface BootInput {
  /** The matched route's handle: its access, and whether it renders without a tenant. */
  route: Required<RouteHandle>
  tenant: { currentTenant: unknown; error: unknown }
  auth: { status: AuthStatus }
}

export function resolveBootState({ route, tenant, auth }: BootInput): BootState {
  if (auth.status === 'unknown') return { phase: 'loading' }
  // Sign-in and OAuth pages still work from an explicit client_id when the
  // domain lookup fails, so they render without a tenant.
  if (!tenant.currentTenant && tenant.error && !route.tenantOptional) {
    // The server answered that no tenant has this host: not an outage.
    const unknown = (tenant.error as { status?: number }).status === 404
    return { phase: unknown ? 'unknown-address' : 'service-unavailable' }
  }
  // An undetermined session (429/5xx on /account) is not "signed out": flow
  // pages render and the guard holds them in place, but an account page has
  // nothing to show, so it says the service is unreachable and offers a retry.
  if (auth.status === 'error' && needsSession(route.access)) return { phase: 'service-unavailable' }
  return { phase: 'ready' }
}
