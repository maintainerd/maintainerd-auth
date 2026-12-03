/**
 * API Client
 * Base HTTP client with common functionality like error handling, timeouts, etc.
 */

import axios, { type AxiosError, type AxiosRequestConfig, type InternalAxiosRequestConfig } from 'axios'
import { API_CONFIG, API_ENDPOINTS } from './config'
import { clearOAuthSession } from './oauth-session'
import { clearElevatedToken, getElevatedToken, requestStepUp, StepUpCancelledError } from './stepUp'
import { errorKind, REQUEST_BODY_LIMIT, reportTenantUnavailable } from './errors'

// Debug helpers are development-only — never ship them in a production bundle.
if (import.meta.env.DEV) {
  void import('./debug')
}

// Custom error class
export class ApiError extends Error {
  public status: number
  public code?: string
  public retryAfter?: number
  public responseData?: {
    error: string | object
    details?: string | object
    success?: boolean
  }

  constructor({ message, status, code, retryAfter }: { message: string; status: number; code?: string; retryAfter?: number }) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
    this.retryAfter = retryAfter
  }
}

// Error code for a step-up the user cancelled. Nothing was changed and the
// user knows why, so no toast is shown for it.
export const STEP_UP_CANCELLED = 'step_up_cancelled'

/**
 * True for errors that need no toast: a step-up the user cancelled, and an
 * unavailable tenant, which the boot layer shows as one screen instead.
 */
export function isSilentError(error: unknown): boolean {
  return (error as { code?: string } | null | undefined)?.code === STEP_UP_CANCELLED || errorKind(error) === 'tenant-unavailable'
}

// Maps an HTTP status to a distinct, user-facing message. Never surface the raw
// `HTTP <status>` string to users — it leaks nothing useful and reads like a bug.
function friendlyMessageForStatus(status: number): string {
  switch (status) {
    case 400:
      return 'The request was invalid. Please check your input and try again.'
    case 401:
      return 'Your session has expired. Please sign in again.'
    case 403:
      return 'You do not have permission to perform this action.'
    case 404:
      return 'The requested resource could not be found.'
    case 409:
      return 'This action conflicts with the current state. Please refresh and try again.'
    case 413:
      return `The request is too large. The limit is ${REQUEST_BODY_LIMIT}.`
    case 422:
      return 'Some of the information provided was invalid. Please review and try again.'
    case 429:
      return 'Too many requests. Please wait a moment and try again.'
    default:
      if (status >= 500) return 'The server ran into a problem. Please try again in a moment.'
      return 'Something went wrong. Please try again.'
  }
}

// Parses a `Retry-After` header (delta-seconds or an HTTP date) into seconds.
function parseRetryAfter(value: unknown): number | undefined {
  if (typeof value !== 'string' || value.trim() === '') return undefined
  const seconds = Number(value)
  if (Number.isFinite(seconds) && seconds >= 0) return Math.ceil(seconds)
  const dateMs = Date.parse(value)
  if (!Number.isNaN(dateMs)) {
    const delta = Math.ceil((dateMs - Date.now()) / 1000)
    return delta > 0 ? delta : 0
  }
  return undefined
}

// Create axios instance with default configuration
const axiosInstance = axios.create({
  baseURL: API_CONFIG.BASE_URL,
  timeout: API_CONFIG.TIMEOUT,
  headers: API_CONFIG.HEADERS,
  withCredentials: true, // Include cookies for authentication
})

// CSRF double-submit. The backend's CSRFMiddleware issues a JS-readable
// `__Host-csrf` cookie on safe requests and, on cookie-authenticated unsafe
// ones (/logout, /refresh-token, the self-service routes), requires the same
// value in `X-CSRF-Token`. Both planes are same-origin, so the one cookie
// covers every request this client sends.
const CSRF_COOKIE_NAME = '__Host-csrf'
const CSRF_HEADER_NAME = 'X-CSRF-Token'
const CSRF_SAFE_METHODS = new Set(['get', 'head', 'options', 'trace'])

export function readCsrfToken(): string | null {
  for (const cookie of document.cookie ? document.cookie.split('; ') : []) {
    const eq = cookie.indexOf('=')
    if (eq !== -1 && cookie.slice(0, eq) === CSRF_COOKIE_NAME) return decodeURIComponent(cookie.slice(eq + 1))
  }
  return null
}

axiosInstance.interceptors.request.use((config) => {
  if (CSRF_SAFE_METHODS.has((config.method ?? 'get').toLowerCase())) return config
  const token = readCsrfToken()
  if (token) config.headers.set(CSRF_HEADER_NAME, token)
  // Reuse a fresh step-up elevation for management writes, so a save inside
  // the step-up window does not prompt again (UIX-002).
  const elevated = getElevatedToken()
  if (elevated && config.baseURL === API_CONFIG.BASE_URL && !config.headers.has('Authorization')) {
    config.headers.set('Authorization', `Bearer ${elevated}`)
  }
  return config
})

/**
 * Makes sure the `__Host-csrf` cookie exists before an unsafe public-plane
 * call. The console otherwise never touches a CSRF-protected GET, so on a
 * fresh page the cookie is absent. Any GET behind the middleware issues it;
 * the outcome of the probe itself does not matter.
 */
export async function ensureCsrfToken(config?: AxiosRequestConfig): Promise<void> {
  if (readCsrfToken()) return
  await axiosInstance
    .get(API_ENDPOINTS.AUTH.ACCOUNT, { ...config, baseURL: API_CONFIG.PUBLIC_BASE_URL })
    .catch(() => undefined)
}

// Authentication now rides entirely on httpOnly cookies (withCredentials above).
// The access / refresh / id tokens are delivered as cookies via
// `X-Token-Delivery: cookie` on the token-exchange and refresh requests, so
// there is no Authorization header to attach from JS on normal requests — the
// only exception is the step-up retry below, which attaches a short-lived
// elevated (acr=2) access token returned in the step-up response body.

// Endpoints where a 401 is a genuine credential failure rather than an expired
// session, so it must not trigger re-authentication.
const NO_REAUTH_ENDPOINTS = [
  // The session probe. A 401 here is the NORMAL answer for a logged-out
  // visitor, not a dead session — bootstrap calls it precisely to find out
  // which. Treating it as an expired session made every cold visit to a public
  // page try to recover from a session that never existed.
  API_ENDPOINTS.AUTH.ACCOUNT,
  API_ENDPOINTS.AUTH.PROFILE,
  API_ENDPOINTS.AUTH.LOGIN,
  API_ENDPOINTS.AUTH.REGISTER,
  API_ENDPOINTS.AUTH.LOGOUT,
  API_ENDPOINTS.AUTH.REFRESH,
  API_ENDPOINTS.AUTH.FORGOT_PASSWORD,
  API_ENDPOINTS.AUTH.RESET_PASSWORD,
]

// Routes that are allowed to see a 401 without being bounced. These pages exist
// precisely because there is no session yet — reloading them would either be a
// no-op or, on the OAuth callback, abort the very exchange that is establishing
// the session.
const UNAUTHENTICATED_ROUTES = ['/login', '/logout', '/auth/callback', '/setup/', '/no-access', '/service-unavailable']

// The landing route is matched EXACTLY. It cannot go in the list above, where
// membership is tested with startsWith — '/' prefixes every path, so including
// it there would exempt the entire app and silently disable re-authentication.
const LANDING_ROUTE = '/'

function isUnauthenticatedRoute(path: string): boolean {
  if (path === LANDING_ROUTE) return true
  return UNAUTHENTICATED_ROUTES.some((route) => path === route || path.startsWith(route))
}

// Survives the reload below, so a page that 401s again immediately after
// re-authenticating falls through to the login page instead of reload-looping.
const REAUTH_ATTEMPT_KEY = 'maintainerd.console.reauth-attempted'

// Fire once per page. A dashboard fans out and several requests 401 together;
// without this each would trigger its own navigation and they would race.
let reauthStarted = false

// AppBootstrap owns routing until the session verdict is in. Until then this
// module must not navigate at all.
//
// Without this gate the interceptor raced the bootstrap it was supposed to be
// downstream of: the tenant lookup returned 200 while the session probe
// returned 401, and depending on which landed first the reload guard was wiped
// and the page reloaded again — the URL flickering between / and /login a
// dozen-plus times before it happened to settle. Redirecting on a state that is
// still being determined is the bug; this makes that structurally impossible.
let bootstrapSettled = false

/**
 * Called by AppBootstrap once auth AND tenant have settled. `authenticated`
 * reports the verdict: a successful authenticated boot retires the reload guard,
 * which is the only thing that should ever clear it.
 */
export function setBootstrapSettled(authenticated: boolean): void {
  bootstrapSettled = true
  if (authenticated) {
    window.sessionStorage.removeItem(REAUTH_ATTEMPT_KEY)
  }
}

// The console deliberately holds NO refresh token.
//
// It is an administrative surface, so it must not carry a long-lived credential
// — its authorize request omits `offline_access` and the token endpoint issues
// no refresh token. Session continuity comes from the hosted-identity SSO
// session instead: the route guard (ConsoleOAuthRedirect) re-authorizes with
// `prompt=none` in a hidden iframe, which is silent while identity is still
// signed in and falls back to a visible login when it is not.
//
// This used to POST /refresh-token on every 401. There has never been a refresh
// cookie to send, so that call could only ever fail — a guaranteed-wasted round
// trip before the user got bounced anyway.
//
// Reloading (rather than jumping straight to /login) is what makes both cases
// behave correctly: an access token that merely expired re-authorizes silently
// and the user notices nothing, while a session that was ended from identity in
// this same browser fails `prompt=none` and lands on the login page — which is
// exactly the cross-app sign-out behaviour we want.
function reauthenticate(): void {
  // Bootstrap has not decided yet — it, not this interceptor, decides where an
  // undetermined session belongs.
  if (!bootstrapSettled) return
  if (reauthStarted) return
  const path = window.location.pathname
  if (isUnauthenticatedRoute(path)) return
  reauthStarted = true
  clearOAuthSession()

  if (window.sessionStorage.getItem(REAUTH_ATTEMPT_KEY) === path) {
    // Already re-authenticated for this page and still unauthorized: the SSO
    // session is gone too, so stop and let the user sign in explicitly.
    window.sessionStorage.removeItem(REAUTH_ATTEMPT_KEY)
    window.location.replace('/login')
    return
  }
  window.sessionStorage.setItem(REAUTH_ATTEMPT_KEY, path)
  window.location.reload()
}

type RetriableRequestConfig = InternalAxiosRequestConfig & { _retry?: boolean; _stepUpRetry?: boolean }

// Response interceptor for error handling
axiosInstance.interceptors.response.use(
  // Deliberately does NOT clear the reload guard. Any successful response used
  // to retire it, which meant a parallel 200 (the tenant lookup) could wipe the
  // guard set moments earlier by a 401 (the session probe) — and the page
  // reloaded forever. Only a completed, authenticated bootstrap clears it now,
  // via setBootstrapSettled.
  (response) => response,
  async (error: AxiosError) => {
    // On a 401 the access token is gone or expired. The console has no refresh
    // token by design, so recovery is a hosted-identity re-authorization rather
    // than a token refresh — see reauthenticate().
    const original = error.config as RetriableRequestConfig | undefined
    const requestUrl = original?.url || ''
    const isAuthEndpoint = NO_REAUTH_ENDPOINTS.some((endpoint) => requestUrl.includes(endpoint))

    if (error.response?.status === 401) clearElevatedToken()
    if (error.response?.status === 401 && original && !original._retry && !isAuthEndpoint) {
      original._retry = true
      // Nothing acted on this before: the request 401'd, the (always-doomed)
      // refresh 401'd, and the console sat on a fully-rendered admin page
      // showing stale data, still believing it was signed in until the user
      // happened to reload. The most common cause is a sign-out in the OTHER
      // surface of this same browser, since console and identity share one
      // session.
      reauthenticate()
    }

    // Step-up elevation. Sensitive actions (assign role, delete user, revoke
    // sessions, admin MFA reset, …) require an acr=2 token. When the backend
    // signals `step_up_required`, prompt for a second factor once, then retry
    // the original request with the elevated Bearer token. The ceremony is
    // single-flighted in requestStepUp(), so concurrent gated calls share it.
    const stepUpCode = (error.response?.data as { code?: string } | undefined)?.code
    if (error.response?.status === 403 && stepUpCode === 'step_up_required' && original && !original._stepUpRetry) {
      original._stepUpRetry = true
      // A reused elevation the server no longer accepts (its window is over):
      // forget it and prompt once.
      clearElevatedToken()
      try {
        const elevatedToken = await requestStepUp()
        original.headers = original.headers ?? {}
        original.headers.Authorization = `Bearer ${elevatedToken}`
        return axiosInstance(original)
      } catch (err) {
        // The user chose to cancel: fail quietly, the error layer shows nothing.
        if (err instanceof StepUpCancelledError) {
          throw new ApiError({ message: 'Verification was cancelled. Nothing was changed.', status: 403, code: STEP_UP_CANCELLED })
        }
        // Step-up unavailable — fall through to error handling.
      }
    }

    if (error.response) {
      // Server responded with error status
      const status = error.response.status
      const data = error.response.data as {
        error?: string
        error_description?: string
        details?: string | object
        success?: boolean
        code?: string
      } | undefined
      // RFC 6749 bodies (protocol endpoints) carry the code in `error` and the
      // sentence in `error_description`.
      const oauthBody = typeof data?.error_description === 'string'
      const code = data?.code ?? (oauthBody ? data?.error : undefined)

      const retryAfter = status === 429
        ? parseRetryAfter(error.response.headers?.['retry-after'])
        : undefined

      // Prefer a meaningful message from the backend; otherwise fall back to a
      // distinct per-status message. Never expose the raw `HTTP <status>` text.
      const backendSentence = oauthBody ? data?.error_description : data?.error
      const backendMessage = typeof backendSentence === 'string' && backendSentence.trim() !== '' ? backendSentence : undefined
      let errorMessage = backendMessage || friendlyMessageForStatus(status)
      if (status === 429 && !backendMessage && retryAfter && retryAfter > 0) {
        errorMessage = `Too many requests. Please try again in ${retryAfter} second${retryAfter === 1 ? '' : 's'}.`
      }
      const errorDetails = data?.details || undefined

      const apiError = new ApiError({
        message: errorMessage,
        status,
        code,
        retryAfter,
      })
      if (errorKind(apiError) === 'tenant-unavailable' && code) reportTenantUnavailable(code)

      // Attach the original response data for more detailed error handling
      apiError.responseData = {
        error: errorMessage,
        details: errorDetails,
        success: data?.success
      }

      throw apiError
    } else if (error.code === 'ECONNABORTED') {
      // Request timeout
      throw new ApiError({
        message: 'Request timeout',
        status: 408,
        code: 'TIMEOUT',
      })
    } else if (error.request) {
      // Request was made but no response received
      throw new ApiError({
        message: error.message || 'Network error',
        status: 0,
        code: 'NETWORK_ERROR',
      })
    } else {
      // Something else happened
      throw new ApiError({
        message: error.message || 'Unknown error occurred',
        status: 0,
        code: 'UNKNOWN_ERROR',
      })
    }
  }
)

/**
 * HTTP GET request
 */
export async function get<T>(endpoint: string, config?: AxiosRequestConfig): Promise<T> {
  const response = await axiosInstance.get<T>(endpoint, config)
  return response.data || ({ success: true, message: 'Request completed successfully' } as T)
}

/**
 * HTTP POST request
 *
 * Defaults the body to `{}` so axios keeps the `Content-Type: application/json`
 * header (axios strips it when there is no body). The backend middleware
 * requires that header on every POST/PUT/PATCH, so bodyless admin actions still
 * send a truthful JSON content type. Callers passing form data (URLSearchParams)
 * are unaffected — their body is already defined.
 */
export async function post<T>(endpoint: string, data?: unknown, config?: AxiosRequestConfig): Promise<T> {
  const response = await axiosInstance.post<T>(endpoint, data ?? {}, config)
  return response.data || ({ success: true, message: 'Request completed successfully' } as T)
}

/**
 * HTTP PUT request
 *
 * Defaults the body to `{}` — see `post` for why (Content-Type compliance).
 */
export async function put<T>(endpoint: string, data?: unknown, config?: AxiosRequestConfig): Promise<T> {
  const response = await axiosInstance.put<T>(endpoint, data ?? {}, config)
  return response.data || ({ success: true, message: 'Request completed successfully' } as T)
}

/**
 * HTTP DELETE request
 */
export async function deleteRequest<T>(endpoint: string, config?: AxiosRequestConfig): Promise<T> {
  const response = await axiosInstance.delete<T>(endpoint, config)
  return response.data || ({ success: true, message: 'Request completed successfully' } as T)
}

/**
 * HTTP PATCH request
 *
 * Defaults the body to `{}` — see `post` for why (Content-Type compliance).
 * This covers the bodyless admin actions (verify-email / verify-phone /
 * complete-account) without each call site needing to pass `{}`.
 */
export async function patch<T>(endpoint: string, data?: unknown, config?: AxiosRequestConfig): Promise<T> {
  const response = await axiosInstance.patch<T>(endpoint, data ?? {}, config)
  return response.data || ({ success: true, message: 'Request completed successfully' } as T)
}
