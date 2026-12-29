/**
 * The console's one boot sequence (UIX-011, UIX-110): tenant resolution (or,
 * on a fresh install, the first-run wizard), then the session, then render.
 *
 * Both results are server state, so they live in the TanStack Query cache under
 * `bootKeys` and nowhere else. AppBootstrap runs the two queries in that order;
 * `resolveBootState` is the only reader that turns them into what the app
 * shows.
 */
import { useEffect } from 'react'
import { queryOptions, type QueryClient } from '@tanstack/react-query'
import i18n from '@/i18n'
import { validateAuthentication } from '@/services'
import { setBootstrapSettled } from '@/services/api/client'
import { errorKind } from '@/services/api/errors'
import { getSetupStatus } from '@/services/api/setup'
import { fetchTenantBootstrap } from '@/services/api/tenants'
import type { BrandingPublic, TenantBootstrapClient, TenantEntity } from '@/services/api/tenants/types'
import type { AccountEntity } from '@/services/api/auth/types'

export type BootState =
  | { phase: 'loading' }
  | { phase: 'setup-required'; route: string }
  | { phase: 'tenant-unavailable'; code: string }
  | { phase: 'service-unavailable' }
  | { phase: 'misconfigured' }
  | { phase: 'unknown-address' }
  | { phase: 'anonymous' }
  | { phase: 'ready' }

/**
 * Where the session stands.
 *
 *  - `unknown`       boot has not resolved yet. NEVER treat as anonymous.
 *  - `authenticated` the backend confirmed a session.
 *  - `anonymous`     the backend said there is no session (401/403).
 *  - `error`         we could not reach the backend, so we do not know. Also
 *                    not anonymous: bouncing the user to SSO here logs out a
 *                    good session over a transient blip.
 */
export type AuthStatus = 'unknown' | 'authenticated' | 'anonymous' | 'error'

export type TenantSurface = 'identity' | 'console'

/** What the host resolved to. Exactly one of tenant / setup / outage is set. */
export interface TenantBoot {
  /** Tenant resolved from the host by the backend bootstrap endpoint. */
  currentTenant: TenantEntity | null
  /** Which surface this host serves (`console` for the admin console host). */
  surface: TenantSurface | null
  /** Per-tenant hosted-identity origin, the real source for OAuth authorize. */
  identityUrl: string | null
  /** Per-tenant console origin. */
  consoleUrl: string | null
  /** What an application sets up its OIDC library with. */
  issuer: string | null
  /** Tenant's console OAuth client, used to start the login flow. */
  consoleClient: TenantBootstrapClient | null
  error: string | null
  /** The server answered: no tenant has this host. */
  unknownHost: boolean
  /** First-run wizard step to open, set when boot finds setup unfinished. */
  setupRoute: string | null
  /** `tenant_unavailable` or `maintenance_mode`, from any response (UIX-005). */
  unavailableCode: string | null
}

const NO_TENANT: TenantBoot = {
  currentTenant: null,
  surface: null,
  identityUrl: null,
  consoleUrl: null,
  issuer: null,
  consoleClient: null,
  error: null,
  unknownHost: false,
  setupRoute: null,
  unavailableCode: null,
}

export const bootKeys = {
  tenant: ['boot', 'tenant'] as const,
  session: ['boot', 'session'] as const,
  unfinishedSetup: ['boot', 'unfinished-setup'] as const,
}

// A fresh install has no tenant, and its first-run wizard is where the visitor
// belongs. Null when setup is complete
// (the tenant lookup simply failed) or the status cannot be read (an outage).
async function detectSetupRoute(): Promise<string | null> {
  try {
    const status = (await getSetupStatus()).data
    // With an admin the wizard has nothing left to ask and sends its visitor back
    // here: answering its address again would go round in a circle.
    if (!status || status.is_setup_complete || (status.is_tenant_setup && status.is_admin_setup)) return null
    return status.is_tenant_setup ? '/setup/admin' : '/setup/tenant'
  } catch {
    return null
  }
}

// The backend resolves the tenant from the FULL host; the console never parses
// a slug itself. Never rejects: every outcome is a boot state.
async function resolveTenant(): Promise<TenantBoot> {
  try {
    const data = await fetchTenantBootstrap(window.location.host)
    const t = data.tenant
    return {
      ...NO_TENANT,
      currentTenant: {
        tenant_id: t.tenant_id,
        name: t.name,
        display_name: t.display_name,
        description: t.description,
        status: t.status,
        is_system: t.is_system,
        created_at: '',
        updated_at: '',
        branding: data.branding,
        password_config: data.password_config,
        registration_config: data.registration_config,
      },
      surface: data.surface,
      identityUrl: data.identity_url,
      consoleUrl: data.console_url,
      issuer: data.issuer || null,
      consoleClient: data.client ?? null,
    }
  } catch (error) {
    // A suspended tenant answers the bootstrap itself with its code.
    if (errorKind(error) === 'tenant-unavailable') {
      return { ...NO_TENANT, unavailableCode: (error as { code: string }).code }
    }
    const message = error instanceof Error && error.message ? error.message : i18n.t('components.services.failed.bootstrapTenant')
    return { ...NO_TENANT, error: message, unknownHost: (error as { status?: number }).status === 404, setupRoute: await detectSetupRoute() }
  }
}

// The host never changes for the page's life, so neither result goes stale on
// its own; both report through the boot screens, never a toast.
const BOOT_QUERY = { staleTime: Infinity, gcTime: Infinity, retry: false, meta: { silent: true } } as const

export const tenantQuery = queryOptions({ queryKey: bootKeys.tenant, queryFn: resolveTenant, ...BOOT_QUERY })

export const sessionQuery = queryOptions({
  queryKey: bootKeys.session,
  queryFn: async (): Promise<AccountEntity | null> => (await validateAuthentication()) ?? null,
  ...BOOT_QUERY,
})

/**
 * The first-run step still to do on an instance that already has its tenant.
 * Asked for a visitor with no session on the system tenant's console: whoever
 * left the wizard before its last step would find a sign-in page and no account
 * to sign in with (UIX-333).
 */
export const unfinishedSetupQuery = queryOptions({ queryKey: bootKeys.unfinishedSetup, queryFn: detectSetupRoute, ...BOOT_QUERY })

/** The four-state session verdict from the session query's state. */
export function authStatusOf(query: { status: 'pending' | 'error' | 'success'; data?: AccountEntity | null }): AuthStatus {
  if (query.status === 'pending') return 'unknown'
  if (query.status === 'error') return 'error'
  return query.data ? 'authenticated' : 'anonymous'
}

/** Record a tenant-unavailable answer from any request (UIX-005). */
export function markTenantUnavailable(queryClient: QueryClient, code: string): void {
  queryClient.setQueryData<TenantBoot>(bootKeys.tenant, (tenant) => ({ ...(tenant ?? NO_TENANT), unavailableCode: code }))
}

/** Swap the tenant's live branding after an admin edits the active theme. */
export function setTenantBranding(queryClient: QueryClient, branding: BrandingPublic): void {
  queryClient.setQueryData<TenantBoot>(bootKeys.tenant, (tenant) =>
    tenant?.currentTenant ? { ...tenant, currentTenant: { ...tenant.currentTenant, branding } } : tenant,
  )
}

export const isSetupPath = (pathname: string) => pathname.startsWith('/setup')

interface BootInput {
  pathname: string
  /** Whether the matched route renders for a visitor with no session. */
  isPublic: boolean
  tenant: Pick<TenantBoot, 'currentTenant' | 'identityUrl' | 'setupRoute' | 'unavailableCode' | 'unknownHost'> | undefined
  auth: { status: AuthStatus }
  /** unfinishedSetupQuery's answer; undefined while it is asked. */
  unfinishedSetup?: string | null
  /** The deployment's identity origin, used when the tenant bootstrap names none. */
  identityFallback: string
}

export function resolveBootState({ pathname, isPublic, tenant, auth, unfinishedSetup = null, identityFallback }: BootInput): BootState {
  const signedIn = auth.status === 'authenticated'
  if (isSetupPath(pathname)) {
    if (auth.status === 'unknown') return { phase: 'loading' }
    return { phase: signedIn ? 'ready' : 'anonymous' }
  }
  if (!tenant) return { phase: 'loading' }
  // A suspended tenant or maintenance window is one screen, at boot or later.
  if (tenant.unavailableCode) return { phase: 'tenant-unavailable', code: tenant.unavailableCode }
  if (tenant.setupRoute) return { phase: 'setup-required', route: tenant.setupRoute }
  if (auth.status === 'unknown') return { phase: 'loading' }
  if (!tenant.currentTenant) return { phase: tenant.unknownHost ? 'unknown-address' : 'service-unavailable' }
  if (unfinishedSetup) return { phase: 'setup-required', route: unfinishedSetup }
  if (!tenant.identityUrl && !identityFallback) return { phase: 'misconfigured' }
  // An unknown session is not an anonymous one: signing the user out over a
  // blip is worse than saying the service is unreachable. Public pages still
  // render, so the sign-in page stays reachable.
  if (auth.status === 'error' && !isPublic) return { phase: 'service-unavailable' }
  return { phase: signedIn ? 'ready' : 'anonymous' }
}

/**
 * Tells the API client the boot verdict is in. Until then its interceptor must
 * not navigate on a 401: during boot that is the expected answer for a
 * signed-out visitor, and acting on it raced the boot gate into a reload loop.
 */
export function useReportBootVerdict(phase: BootState['phase']): void {
  const settled = phase === 'ready' || phase === 'anonymous'
  useEffect(() => {
    if (settled) setBootstrapSettled(phase === 'ready')
  }, [settled, phase])
}
