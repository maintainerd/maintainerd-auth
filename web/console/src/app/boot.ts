/**
 * The console's one boot sequence (UIX-011): tenant resolution (or, on a fresh
 * install, the first-run wizard), then the session, then render.
 *
 * `bootAsync` runs the requests in that order and records the results in the
 * `tenant` and `auth` slices; `resolveBootState` is the only reader that turns
 * them into what the app shows. AppBootstrap renders by its answer.
 */
import { createAsyncThunk } from '@reduxjs/toolkit'
import { initializeAuthAsync } from '@/store/auth/actions'
import type { AuthState } from '@/store/auth/types'
import { bootstrapTenantAsync, detectSetupAsync } from '@/store/tenant/actions'
import type { TenantState } from '@/store/tenant/types'
import { isPublicConsoleRoute } from '@/utils/postAuthRoute'

export type BootState =
  | { phase: 'loading' }
  | { phase: 'setup-required'; route: string }
  | { phase: 'tenant-unavailable'; code: string }
  | { phase: 'service-unavailable' }
  | { phase: 'misconfigured' }
  | { phase: 'anonymous' }
  | { phase: 'ready' }

const isSetupPath = (pathname: string) => pathname.startsWith('/setup')

export const bootAsync = createAsyncThunk('app/boot', async (pathname: string, { dispatch }) => {
  // The wizard runs before any tenant exists.
  if (!isSetupPath(pathname)) {
    const tenant = await dispatch(bootstrapTenantAsync(window.location.host))
    if (bootstrapTenantAsync.rejected.match(tenant)) await dispatch(detectSetupAsync())
  }
  // Last, so a settled session verdict means the whole sequence has finished.
  await dispatch(initializeAuthAsync())
})

interface BootInput {
  pathname: string
  tenant: Pick<TenantState, 'currentTenant' | 'identityUrl' | 'setupRoute' | 'unavailableCode'>
  auth: Pick<AuthState, 'status'>
  /** The deployment's identity origin, used when the tenant bootstrap names none. */
  identityFallback: string
}

export function resolveBootState({ pathname, tenant, auth, identityFallback }: BootInput): BootState {
  const signedIn = auth.status === 'authenticated'
  if (isSetupPath(pathname)) {
    if (auth.status === 'unknown') return { phase: 'loading' }
    return { phase: signedIn ? 'ready' : 'anonymous' }
  }
  // A suspended tenant or maintenance window is one screen, at boot or later.
  if (tenant.unavailableCode) return { phase: 'tenant-unavailable', code: tenant.unavailableCode }
  if (tenant.setupRoute) return { phase: 'setup-required', route: tenant.setupRoute }
  if (auth.status === 'unknown') return { phase: 'loading' }
  if (!tenant.currentTenant) return { phase: 'service-unavailable' }
  if (!tenant.identityUrl && !identityFallback) return { phase: 'misconfigured' }
  // An unknown session is not an anonymous one: signing the user out over a
  // blip is worse than saying the service is unreachable. Public pages still
  // render, so the sign-in page stays reachable.
  if (auth.status === 'error' && !isPublicConsoleRoute(pathname)) return { phase: 'service-unavailable' }
  return { phase: signedIn ? 'ready' : 'anonymous' }
}
