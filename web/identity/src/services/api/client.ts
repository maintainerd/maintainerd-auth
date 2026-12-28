/**
 * API Client
 * Base HTTP client with common functionality like error handling, timeouts, etc.
 */

import axios, { type AxiosError, type AxiosRequestConfig, type InternalAxiosRequestConfig } from 'axios'
import { API_CONFIG, API_ENDPOINTS, TOKEN_DELIVERY_HEADER } from './config'
import { requestStepUp } from './stepUp'
import { errorCopy } from './errorCopy'
import { currentPublicAuthContext } from '@/utils/clientContext'
import i18n from '@/i18n'
import { sentencesOfDetails } from '@maintainerd/auth-platform/form/fieldWords'
import { ApiError } from '@maintainerd/auth-platform/api/ApiError'

// Debug utilities are development-only. Dynamically importing them behind the
// DEV flag keeps the debug helper out of the production bundle entirely.
if (import.meta.env.DEV) {
  void import('@maintainerd/auth-platform/api/debug').then(({ installApiDebug }) => installApiDebug(API_CONFIG))
}

// One class for both apps (ARC-017); re-exported for callers that import it from the client.
export { ApiError }

// Parse the HTTP `Retry-After` header, which may be either a number of seconds
// or an HTTP-date. Returns the delay in whole seconds, or undefined when absent
// or unparseable.
function parseRetryAfter(headerValue: unknown): number | undefined {
  if (typeof headerValue !== 'string' || headerValue.trim() === '') return undefined
  const asSeconds = Number(headerValue)
  if (Number.isFinite(asSeconds)) return Math.max(0, Math.round(asSeconds))
  const asDate = Date.parse(headerValue)
  if (Number.isNaN(asDate)) return undefined
  return Math.max(0, Math.round((asDate - Date.now()) / 1000))
}

// Create axios instance with default configuration
// Exported for the interceptor tests only; call sites use get/post/put/patch below.
export const axiosInstance = axios.create({
  baseURL: API_CONFIG.BASE_URL,
  timeout: API_CONFIG.TIMEOUT,
  headers: API_CONFIG.HEADERS,
  withCredentials: true, // Include cookies for authentication
})

// CSRF (double-submit cookie). The backend protects cookie-auth state-changing
// routes (profile, account, user-settings, mfa, federation) with CSRFMiddleware:
// it issues a JS-readable `__Host-csrf` cookie on safe requests and requires the
// same value echoed in the `X-CSRF-Token` header on unsafe ones. axios' built-in
// XSRF support uses different cookie/header names, so we wire it explicitly.
const CSRF_COOKIE_NAME = '__Host-csrf'
const CSRF_HEADER_NAME = 'X-CSRF-Token'
const CSRF_SAFE_METHODS = new Set(['get', 'head', 'options', 'trace'])

function readCsrfToken(): string | null {
  const cookies = document.cookie ? document.cookie.split('; ') : []
  for (const cookie of cookies) {
    const eq = cookie.indexOf('=')
    if (eq !== -1 && cookie.slice(0, eq) === CSRF_COOKIE_NAME) {
      return decodeURIComponent(cookie.slice(eq + 1))
    }
  }
  return null
}

// The __Host- cookie is host-only: it pairs only with requests to this page's
// host (any port, as cookies ignore ports). Sending it to another host leaks it.
function isSameHost(config: InternalAxiosRequestConfig): boolean {
  return new URL(axiosInstance.getUri(config), window.location.href).hostname === window.location.hostname
}

axiosInstance.interceptors.request.use((config) => {
  if (CSRF_SAFE_METHODS.has((config.method ?? 'get').toLowerCase()) || !isSameHost(config)) return config
  const token = readCsrfToken()
  if (token) config.headers.set(CSRF_HEADER_NAME, token)
  return config
})

// Endpoints where a 401 means a genuine credential failure (not an expired
// session), so we must NOT attempt a token refresh — including the refresh
// endpoint itself, to avoid an infinite loop.
const NO_REFRESH_ENDPOINTS = [
  API_ENDPOINTS.AUTH.LOGIN,
  API_ENDPOINTS.AUTH.REGISTER,
  API_ENDPOINTS.AUTH.LOGOUT,
  API_ENDPOINTS.AUTH.REFRESH,
  API_ENDPOINTS.AUTH.MAGIC_LINK_SEND,
  API_ENDPOINTS.AUTH.MAGIC_LINK_VERIFY,
  API_ENDPOINTS.AUTH.FORGOT_PASSWORD,
  API_ENDPOINTS.AUTH.RESET_PASSWORD,
]

// Single-flight refresh: concurrent 401s share one refresh request instead of
// stampeding the refresh endpoint.
let refreshPromise: Promise<void> | null = null

function refreshSession(): Promise<void> {
  if (!refreshPromise) {
    // withCredentials sends the httpOnly refresh-token cookie; the
    // `X-Token-Delivery: cookie` header tells the backend to rotate and
    // Set-Cookie the new access/refresh tokens (cookie-based session).
    // `/refresh-token` is NOT in the middleware's form-encoded exempt list, so
    // it requires `Content-Type: application/json`. Send `{}` (not null) so axios
    // keeps that header — the actual refresh token rides in the httpOnly cookie.
    // The client the sign-in is for goes along: during maintenance only a sign-in
    // to the console passes, and without the name this first request of the page
    // locked the operators out (TEN-033).
    const { clientId } = currentPublicAuthContext()
    refreshPromise = axiosInstance
      .post(API_ENDPOINTS.AUTH.REFRESH, {}, {
        headers: { ...TOKEN_DELIVERY_HEADER },
        params: clientId ? { client_id: clientId } : undefined,
      })
      .then(() => undefined)
      .finally(() => {
        refreshPromise = null
      })
  }
  return refreshPromise
}

// Service-level states only: the tenant's maintenance window and a suspended
// or inactive tenant. The interceptor lives outside the React tree, so
// AppBootstrap registers the navigation. Request-level throttles (429) and
// lockouts are NOT here: they reject with a code and the form on screen shows
// them inline with a countdown, so a resend in the MFA step no longer throws
// the step away (UIX-107).
export type LimitRedirect =
  | { kind: 'tenant_unavailable' }
  /** The tenant's own message, and when the window ends if that is scheduled. */
  | { kind: 'maintenance'; message?: string; until?: number }
type LimitRedirectHandler = (redirect: LimitRedirect) => void
let limitRedirectHandler: LimitRedirectHandler | null = null
// A state seen before the handler was registered (during boot) is replayed on
// registration, so an existing session of a suspended tenant lands on the page.
let pendingLimitRedirect: LimitRedirect | null = null

export function setLimitRedirectHandler(handler: LimitRedirectHandler | null): void {
  limitRedirectHandler = handler
  if (handler && pendingLimitRedirect) {
    const redirect = pendingLimitRedirect
    pendingLimitRedirect = null
    handler(redirect)
  }
}

function limitRedirect(redirect: LimitRedirect): void {
  if (limitRedirectHandler) limitRedirectHandler(redirect)
  else pendingLimitRedirect = redirect
}

type RetriableRequestConfig = InternalAxiosRequestConfig & { _retry?: boolean; _stepUpRetry?: boolean }

// User-facing fallback messages by HTTP status. Used only when the backend does
// not supply its own `error` message, so we never surface a raw `HTTP <status>`
// string to end users.
function defaultMessageForStatus(status: number): string {
  switch (status) {
    case 400:
      return i18n.t('errors.status.badRequest')
    case 401:
      return i18n.t('errors.status.unauthorized')
    case 403:
      return i18n.t('errors.status.forbidden')
    case 404:
      return i18n.t('errors.status.notFound')
    case 409:
      return i18n.t('errors.status.conflict')
    case 422:
      return i18n.t('errors.status.unprocessable')
    default:
      return status >= 500 ? i18n.t('errors.status.server') : i18n.t('errors.status.other')
  }
}

// Response interceptor for error handling
axiosInstance.interceptors.response.use(
  (response) => response,
  async (error: AxiosError) => {
    // On an expired access token (401), transparently refresh once and retry the
    // original request. Skipped for auth endpoints and already-retried requests.
    const original = error.config as RetriableRequestConfig | undefined
    const requestUrl = original?.url || ''
    const isAuthEndpoint = NO_REFRESH_ENDPOINTS.some((endpoint) => requestUrl.includes(endpoint))

    // Another code than invalid_token is about what was sent, such as a wrong
    // current password: a retry would count as a second wrong try (AUN-031).
    const code = (error.response?.data as { code?: string } | undefined)?.code
    const sessionProblem = !code || code === 'invalid_token'

    if (error.response?.status === 401 && sessionProblem && original && !original._retry && !isAuthEndpoint) {
      original._retry = true
      try {
        await refreshSession()
        return axiosInstance(original)
      } catch {
        // Refresh failed — fall through to normal error handling below.
      }
    }

    // Step-up elevation. Sensitive actions (assign role, delete user, revoke
    // sessions, admin MFA reset, …) require an acr=2 token. When the backend
    // signals `step_up_required`, prompt for a second factor once, then retry
    // the original request: the elevated token is now the session cookie, so
    // page script never holds it (UIX-114). The ceremony is single-flighted in
    // requestStepUp(), so concurrent gated calls share it.
    const stepUpCode = (error.response?.data as { code?: string } | undefined)?.code
    if (error.response?.status === 403 && stepUpCode === 'step_up_required' && original && !original._stepUpRetry) {
      original._stepUpRetry = true
      try {
        await requestStepUp()
        return axiosInstance(original)
      } catch {
        // User cancelled or step-up unavailable — fall through to error handling.
      }
    }

    if (error.response) {
      if (error.response.status === 429) {
        const retryAfter = parseRetryAfter(error.response.headers?.['retry-after'])
        // A lockout is a 429 that names itself: the page offers the reset and
        // backup-code ways around it, which a plain throttle must not (AUN-025).
        if ((error.response.data as { code?: string } | undefined)?.code === 'account_locked') {
          return Promise.reject(new ApiError({
            message: i18n.t('errors.api.accountLocked'),
            status: 429,
            code: 'account_locked',
            retryAfter,
          }))
        }
        return Promise.reject(new ApiError({
          message: retryAfter !== undefined
            ? i18n.t('errors.api.tooManyAttemptsRetry', { seconds: retryAfter })
            : i18n.t('errors.api.tooManyAttempts'),
          status: 429,
          code: 'rate_limited',
          retryAfter,
        }))
      }

      if (error.response.status === 423) {
        return Promise.reject(new ApiError({
          message: i18n.t('errors.api.accountLocked'),
          status: 423,
          code: 'account_locked',
          retryAfter: parseRetryAfter(error.response.headers?.['retry-after']),
        }))
      }

      // Tenant maintenance window: the backend returns 503 with code
      // "maintenance_mode" (e.g. on login when the tenant is in maintenance).
      // Route to the service-unavailable page rather than surfacing a raw error.
      if (error.response.status === 503) {
        const body = error.response.data as { code?: string; error?: string; message?: string } | undefined
        if (body?.code === 'maintenance_mode') {
          const seconds = parseRetryAfter(error.response.headers?.['retry-after'])
          limitRedirect({ kind: 'maintenance', message: body.error ?? body.message, until: seconds ? Date.now() + seconds * 1000 : undefined })
          return Promise.reject(new ApiError({
            message: body.error ?? body.message ?? i18n.t('errors.api.maintenance'),
            status: 503,
            code: 'maintenance_mode',
          }))
        }
      }

      // Server responded with error status. Two shapes: the app envelope
      // {success:false, error:<sentence>, code?} and the RFC 6749 protocol error
      // {error:<code>, error_description?} (no `success`). The code is what
      // callers branch on; the message is always a sentence a person can read,
      // never a bare code (UIX-104).
      const data = error.response.data as {
        error?: string
        error_description?: string
        details?: string | object
        success?: boolean
        code?: string
        request_id?: string
        ui_locales?: string
      } | undefined
      const isProtocolError = data?.success === undefined && typeof data?.error === 'string'
      const code = isProtocolError ? data?.error : data?.code
      const errorDetails = data?.details || undefined
      // "Validation failed" says nothing; the details name the field and the rule.
      const failedFields = error.response.status === 400 ? sentencesOfDetails(errorDetails) : undefined
      const errorMessage = (isProtocolError ? data?.error_description || errorCopy(code) : failedFields || data?.error)
        || defaultMessageForStatus(error.response.status)

      if (error.response.status === 403 && code === 'tenant_unavailable') {
        limitRedirect({ kind: 'tenant_unavailable' })
      }

      const apiError = new ApiError({
        message: errorMessage,
        status: error.response.status,
        code,
        requestId: data?.request_id,
        uiLocales: data?.ui_locales,
      })

      // Attach the original response data for more detailed error handling
      apiError.responseData = {
        error: apiError.message,
        details: errorDetails,
        success: data?.success
      }

      throw apiError
    } else if (error.code === 'ECONNABORTED') {
      // Request timeout
      throw new ApiError({
        message: i18n.t('errors.api.timeout'),
        status: 408,
        code: 'TIMEOUT',
      })
    } else if (error.request) {
      // Request was made but no response received
      throw new ApiError({
        message: i18n.t('errors.api.network'),
        status: 0,
        code: 'NETWORK_ERROR',
      })
    } else {
      // Something else happened
      throw new ApiError({
        message: error.message || i18n.t('errors.api.unknown'),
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
