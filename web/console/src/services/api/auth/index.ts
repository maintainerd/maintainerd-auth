/**
 * Authentication Service
 * Handles authentication API calls and storage operations
 */

import { post, get, ensureCsrfToken } from '../client'
import { API_CONFIG, API_ENDPOINTS } from '../config'
import { clearOAuthSession, getStoredOAuthSession } from '../oauth-session'
import { clearElevatedToken } from '../stepUp'
import { errorKind } from '../errors'
import type { ApiResponse } from '../types'
import type { ProfileEntity, AccountEntity, CreateProfileRequest, CreateProfileResponse, ProfileResponse } from './types'

type AccountResponse = ApiResponse<AccountEntity>

/**
 * Local-only logout: clears the console's stored OAuth session marker and performs a
 * full-document navigation to `to` (defaults to the public `/login` page).
 *
 * This does NOT end the hosted-identity SSO session — use it for flows that want
 * to re-authenticate immediately (e.g. switching tenants). For a real "sign me
 * out" use `logout()`.
 *
 * The hard navigation is deliberate: a React Router `navigate` would flip
 * `isAuthenticated` to false while still on a protected route, and the route
 * guard would momentarily see "unauthenticated on a protected route" and fire
 * the hosted-identity OAuth redirect — bouncing the user straight back in.
 */
export function logoutAndRedirect(to: string = '/login'): void {
  clearOAuthSession()
  window.location.replace(to)
}

// Set when the console's own session could not be ended, so the post-logout
// landing can say so instead of pretending the sign-out worked (UIX-001).
export const LOGOUT_INCOMPLETE_KEY = 'maintainerd.console.logout-incomplete'

/**
 * The console's "Log out": ends the console session AND the hosted-identity
 * SSO session, so neither this browser nor any other app on the tenant stays
 * signed in.
 *
 *   1. POST the public `/logout` (with the CSRF double-submit header, which the
 *      endpoint requires on a cookie session) → revokes and clears the
 *      console's `__Host-*` cookies.
 *   2. Hard-navigate through identity's RP-initiated logout
 *      (`<identityUrl>/oauth/end_session`) with `client_id` and the registered
 *      `post_logout_redirect_uri=<origin>/logout`, which lands on `/login`.
 *      There is no `id_token_hint` (cookie-mode token responses never expose
 *      the ID token), so identity may ask the user to confirm.
 *
 * A failed POST is not swallowed: it is recorded for the `/logout` landing,
 * and the end-session redirect still runs so the SSO session ends regardless.
 */
export async function logout(identityUrl?: string | null): Promise<void> {
  const session = getStoredOAuthSession()
  try {
    await ensureCsrfToken()
    await post(API_ENDPOINTS.AUTH.LOGOUT, {}, { baseURL: API_CONFIG.PUBLIC_BASE_URL })
    window.sessionStorage.removeItem(LOGOUT_INCOMPLETE_KEY)
  } catch {
    window.sessionStorage.setItem(LOGOUT_INCOMPLETE_KEY, '1')
  }
  clearOAuthSession()
  clearElevatedToken()

  const params = new URLSearchParams()
  if (session?.clientId) params.set('client_id', session.clientId)
  params.set('post_logout_redirect_uri', `${window.location.origin}/logout`)
  const base = (identityUrl || API_CONFIG.IDENTITY_BASE_URL).replace(/\/$/, '')
  window.location.replace(`${base}/oauth/end_session?${params.toString()}`)
}

/**
 * Fetch user profile from API
 * @returns Promise<ProfileEntity | null> - Returns null if profile doesn't exist (e.g., newly registered user)
 */
export async function fetchProfile(): Promise<ProfileEntity | null> {
  try {
    const response = await get<ProfileResponse>(API_ENDPOINTS.AUTH.PROFILE)

    if (response.success && response.data) {
      return response.data
    }

    return null
  } catch (err: unknown) {
    // A missing profile (404) is expected for newly registered users — return
    // null. Any other error (401/403/5xx) is a real failure and must propagate.
    const apiErr = err as { status?: number }
    if (apiErr?.status === 404) return null
    throw err
  }
}

/**
 * Create user profile for authenticated users (requires cookie token)
 * @param data - Profile creation data
 * @returns Promise<CreateProfileResponse>
 */
export async function createUserProfile(data: CreateProfileRequest): Promise<CreateProfileResponse> {
  const response = await post<CreateProfileResponse>(
    API_ENDPOINTS.AUTH.PROFILE,
    data
  )
  return response
}

/**
 * Create profile for registered users (dedicated register flow)
 * @param data - Profile creation data
 * @returns Promise<CreateProfileResponse>
 */
export async function createRegisterProfile(data: CreateProfileRequest): Promise<CreateProfileResponse> {
  const response = await post<CreateProfileResponse>(
    API_ENDPOINTS.AUTH.PROFILE,
    data
  )
  return response
}

/**
 * Validate if the user is still authenticated with the backend
 * This checks if the backend cookie is still valid by calling the profile endpoint
 * @returns Promise<ProfileEntity | null> - Returns profile if authenticated, null otherwise
 */
export async function validateAuthentication(): Promise<AccountEntity | null> {
  try {
    const response = await get<AccountResponse>(API_ENDPOINTS.AUTH.ACCOUNT)
    if (response.success && response.data) return response.data
    return null
  } catch (err: unknown) {
    const apiErr = err as { status?: number }
    // A suspended or inactive tenant (403 tenant_unavailable) is not "no
    // session": signing in again would only bounce through SSO. It propagates,
    // and the boot layer shows the tenant-unavailable screen (UIX-005).
    if (errorKind(err) === 'tenant-unavailable') throw err
    // 401/403 is the server's verdict: there is no session. Anything else — a
    // timeout, a 5xx, a network blip, a rate limit — means we do NOT know. It
    // must propagate so boot can record "unknown", not silently resolve to
    // "anonymous" and bounce an authenticated user through SSO.
    if (apiErr?.status === 401 || apiErr?.status === 403) return null
    throw err
  }
}

export async function fetchAccount(): Promise<AccountEntity | null> {
  try {
    const response = await get<AccountResponse>(API_ENDPOINTS.AUTH.ACCOUNT)
    if (response.success && response.data) return response.data
    return null
  } catch (err: unknown) {
    // Mirror validateAuthentication: a genuine auth failure (401/403) must
    // propagate so the caller can react (e.g. redirect to login); other errors
    // resolve to null.
    const apiErr = err as { status?: number }
    if (apiErr?.status === 401 || apiErr?.status === 403) throw err
    return null
  }
}
