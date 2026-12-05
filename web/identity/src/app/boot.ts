/**
 * The identity app's one boot sequence (UIX-110), the same shape as the
 * console's: tenant resolution, then the session, then render.
 *
 * `bootAsync` runs the requests in that order and records the results in the
 * `tenant` and `auth` slices; `resolveBootState` is the only reader that turns
 * them into what the app shows. AppBootstrap renders by its answer.
 */
import { createAsyncThunk } from '@reduxjs/toolkit'
import { initializeAuthAsync } from '@/store/auth/actions'
import type { AuthState } from '@/store/auth/types'
import { initializeTenantAsync } from '@/store/tenant/actions'
import type { TenantState } from '@/store/tenant/types'
import { isOAuthInteractionRoute } from '@/utils/oauthRedirect'
import { ACCOUNT_DELETION_CANCEL_ROUTE, ACCOUNT_DELETION_SCHEDULED_ROUTE, LOGIN_ROUTE, LOGIN_SUCCESS_ROUTE, MAGIC_LINK_ROUTE, REGISTER_PROFILE_ROUTE, SERVICE_UNAVAILABLE_ROUTE } from '@/utils/postAuthRoute'

export type BootState = { phase: 'loading' } | { phase: 'service-unavailable' } | { phase: 'ready' }

export const bootAsync = createAsyncThunk('app/boot', async (clientId: string | undefined, { dispatch }) => {
  // The tenant first: it publishes the client context the session probe uses.
  await dispatch(initializeTenantAsync({ clientId }))
  // Last, so a settled session verdict means the whole sequence has finished.
  await dispatch(initializeAuthAsync())
})

// Sign-in and OAuth pages still work from an explicit client_id when the
// domain lookup fails, so they render without a tenant.
function rendersWithoutTenant(pathname: string): boolean {
  return (
    pathname === SERVICE_UNAVAILABLE_ROUTE ||
    pathname === LOGIN_ROUTE ||
    pathname === MAGIC_LINK_ROUTE ||
    pathname === '/reset-password' ||
    pathname.startsWith('/register') ||
    isOAuthInteractionRoute(pathname)
  )
}

// Pages that show the signed-in account and are meaningless without it.
function needsSession(pathname: string): boolean {
  return (
    pathname === '/account' ||
    (pathname.startsWith('/account/') &&
      pathname !== ACCOUNT_DELETION_SCHEDULED_ROUTE &&
      pathname !== ACCOUNT_DELETION_CANCEL_ROUTE) ||
    pathname === LOGIN_SUCCESS_ROUTE ||
    pathname === REGISTER_PROFILE_ROUTE
  )
}

interface BootInput {
  pathname: string
  tenant: Pick<TenantState, 'currentTenant' | 'error'>
  auth: Pick<AuthState, 'status'>
}

export function resolveBootState({ pathname, tenant, auth }: BootInput): BootState {
  if (auth.status === 'unknown') return { phase: 'loading' }
  if (!tenant.currentTenant && tenant.error && !rendersWithoutTenant(pathname)) return { phase: 'service-unavailable' }
  // An undetermined session (429/5xx on /account) is not "signed out": flow
  // pages render and the guard holds them in place, but an account page has
  // nothing to show, so it says the service is unreachable and offers a retry.
  if (auth.status === 'error' && needsSession(pathname)) return { phase: 'service-unavailable' }
  return { phase: 'ready' }
}
