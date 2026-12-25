import { deleteRequest, get, post } from '@/services/api/client'
import { API_CONFIG, TOKEN_DELIVERY_HEADER } from '@/services/api/config'
import { assertSuccess, unwrap } from '@/services/api/_lib/unwrap'
import type { ApiResponse } from '@/services/api/types'
import type {
  OAuthAuthorizeResult,
  OAuthConnections,
  OAuthConsentChallenge,
  OAuthConsentDecisionResult,
  OAuthConsentGrant,
  OAuthEndSessionResult,
  OAuthPendingRequest,
} from './types'

const BASE = '/oauth'
const FORM_HEADERS = { 'Content-Type': 'application/x-www-form-urlencoded' } as const

function formBody(values: Record<string, string | undefined>): URLSearchParams {
  const body = new URLSearchParams()
  for (const [key, value] of Object.entries(values)) {
    if (value) body.set(key, value)
  }
  return body
}

export async function authorizeOAuth(queryString: string): Promise<OAuthAuthorizeResult> {
  const query = queryString.startsWith('?') ? queryString.slice(1) : queryString
  const endpoint = query ? `${BASE}/authorize?${query}` : `${BASE}/authorize`
  // After an in-place step-up the session cookie already holds the elevated
  // (acr=2, fresh auth_time) token (UIX-103, UIX-114).
  const response = await get<ApiResponse<OAuthAuthorizeResult>>(endpoint)
  return unwrap(response, 'components.api.failedTo.authorizeOAuthRequest')
}

/**
 * Exchange an authorization code for a session (authorization_code + PKCE).
 *
 * Closes the first-party federated login round trip started from the login page
 * (see utils/oauthFlow). `redirect_uri` must byte-for-byte match the one sent to
 * `/oauth/authorize` — the backend compares it against the value stored with the
 * code. `X-Token-Delivery: cookie` asks the backend to Set-Cookie the tokens as
 * httpOnly rather than hand them to JS, so nothing is ever persisted in
 * localStorage; the response body is deliberately ignored.
 */
export async function exchangeAuthorizationCode(params: {
  clientId: string
  code: string
  redirectUri: string
  codeVerifier: string
}): Promise<void> {
  await post<unknown>(
    `${BASE}/token`,
    formBody({
      grant_type: 'authorization_code',
      code: params.code,
      redirect_uri: params.redirectUri,
      code_verifier: params.codeVerifier,
      client_id: params.clientId,
    }),
    { headers: { ...FORM_HEADERS, ...TOKEN_DELIVERY_HEADER } },
  )
}

export async function fetchOAuthConnections(clientId: string): Promise<OAuthConnections> {
  const params = new URLSearchParams({ client_id: clientId })
  const response = await get<ApiResponse<OAuthConnections>>(`${BASE}/connections?${params.toString()}`)
  return unwrap(response, 'components.api.failedTo.fetchOAuthConnections')
}

/** A client's public name (GET /client), for copy that names the app (UIX-105). */
export async function fetchClientName(clientId: string): Promise<string> {
  const params = new URLSearchParams({ client_id: clientId })
  const response = await get<ApiResponse<{ name: string; display_name?: string }>>(`/client?${params.toString()}`)
  const client = unwrap(response, 'components.api.failedTo.fetchClient')
  return client.display_name || client.name
}

export async function fetchOAuthConsentChallenge(challengeId: string): Promise<OAuthConsentChallenge> {
  const response = await get<ApiResponse<OAuthConsentChallenge>>(`${BASE}/consent/${encodeURIComponent(challengeId)}`)
  return unwrap(response, 'components.api.failedTo.fetchOAuthConsentChallenge')
}

export async function submitOAuthConsent(challengeId: string, approved: boolean): Promise<OAuthConsentDecisionResult> {
  const response = await post<ApiResponse<OAuthConsentDecisionResult>>(`${BASE}/consent`, {
    challenge_id: challengeId,
    approved,
  })
  return unwrap(response, 'components.api.failedTo.submitOAuthConsent')
}

export async function listOAuthConsentGrants(): Promise<OAuthConsentGrant[]> {
  const response = await get<ApiResponse<OAuthConsentGrant[]>>(`${BASE}/consent/grants`)
  return unwrap(response, 'components.api.failedTo.listOAuthConsentGrants')
}

export async function revokeOAuthConsentGrant(grantId: string): Promise<void> {
  const response = await deleteRequest<ApiResponse<void>>(`${BASE}/consent/grants/${encodeURIComponent(grantId)}`)
  assertSuccess(response, 'components.api.failedTo.revokeOAuthConsentGrant')
}

/** What a pending device code would authorize, before Approve (UIX-108). */
export async function lookupOAuthDevice(userCode: string): Promise<OAuthPendingRequest> {
  const response = await get<ApiResponse<OAuthPendingRequest>>(`${BASE}/device/lookup?${new URLSearchParams({ user_code: userCode })}`)
  return unwrap(response, 'components.api.failedTo.lookUpOAuthDeviceRequest')
}

/** A pending CIBA request with the server's binding message (UIX-108). */
export async function lookupOAuthCIBA(authReqId: string): Promise<OAuthPendingRequest> {
  const response = await get<ApiResponse<OAuthPendingRequest>>(`${BASE}/ciba/lookup?${new URLSearchParams({ auth_req_id: authReqId })}`)
  return unwrap(response, 'components.api.failedTo.lookUpOAuthCIBARequest')
}

export async function approveOAuthDevice(userCode: string): Promise<void> {
  const response = await post<ApiResponse<void>>(
    `${BASE}/device`,
    formBody({ user_code: userCode }),
    { headers: FORM_HEADERS },
  )
  assertSuccess(response, 'components.api.failedTo.approveOAuthDeviceRequest')
}

export async function denyOAuthDevice(userCode: string): Promise<void> {
  const response = await post<ApiResponse<void>>(
    `${BASE}/device/deny`,
    formBody({ user_code: userCode }),
    { headers: FORM_HEADERS },
  )
  assertSuccess(response, 'components.api.failedTo.denyOAuthDeviceRequest')
}

export async function approveOAuthCIBA(authReqId: string): Promise<void> {
  const response = await post<ApiResponse<void>>(
    `${BASE}/ciba/approve`,
    formBody({ auth_req_id: authReqId }),
    { headers: FORM_HEADERS },
  )
  assertSuccess(response, 'components.api.failedTo.approveOAuthCIBARequest')
}

export async function denyOAuthCIBA(authReqId: string): Promise<void> {
  const response = await post<ApiResponse<void>>(
    `${BASE}/ciba/deny`,
    formBody({ auth_req_id: authReqId }),
    { headers: FORM_HEADERS },
  )
  assertSuccess(response, 'components.api.failedTo.denyOAuthCIBARequest')
}

function endSessionPath(queryString: string): string {
  if (!queryString) return `${BASE}/end_session`
  return `${BASE}/end_session${queryString.startsWith('?') ? queryString : `?${queryString}`}`
}

export function oauthEndSessionURL(queryString: string): string {
  return `${API_CONFIG.BASE_URL}${endSessionPath(queryString)}`
}

/** Ends the session; the server answers where the browser goes next (UIX-252). */
export async function endOAuthSession(queryString: string): Promise<OAuthEndSessionResult> {
  const response = await get<ApiResponse<OAuthEndSessionResult>>(endSessionPath(queryString))
  return unwrap(response, 'components.api.failedTo.endOAuthSession')
}

export async function continueOAuth(requestId: string): Promise<OAuthAuthorizeResult> {
  const response = await post<ApiResponse<OAuthAuthorizeResult>>(`${BASE}/authorize/continue`, {
    request_id: requestId,
  })
  return unwrap(response, 'components.api.failedTo.continueOAuthAuthorize')
}
