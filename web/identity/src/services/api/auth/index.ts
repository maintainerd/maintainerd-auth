/**
 * Authentication Service
 * Handles authentication API calls and storage operations
 */

import { post, get } from '../client'
import { API_ENDPOINTS, TOKEN_DELIVERY_HEADER } from '../config'
import type { ApiResponse } from '../types'
import { assertSuccess, unwrap } from '../_lib/unwrap'
import type { WebAuthnAssertionOptions } from '@/lib/webauthn'
import type { AccountEntity, LoginRequest, LoginResponse, MFALoginVerifyRequest, LogoutResponse, RegisterRequest, RegisterResponse, RegisterInviteRequest, RegisterInviteQueryParams, CreateProfileRequest, CreateProfileResponse, ForgotPasswordRequest, ForgotPasswordResponse, ResetPasswordRequest, ResetPasswordResponse, ResetPasswordQueryParams, RegistrationContext } from './types'
import { appendPublicAuthContext, appendSignedLinkContext, publicAuthQuery, type PublicAuthContext } from '@/utils/clientContext'

type AccountResponse = ApiResponse<AccountEntity>

/**
 * Login user with credentials
 * @param username - User's email/username
 * @param password - User's password
 * @param tenantId - Optional tenant identifier for tenant-scoped login
 * @returns Promise<LoginResponse>
 */
export async function login(data: LoginRequest): Promise<LoginResponse> {
	const endpoint = `${API_ENDPOINTS.AUTH.LOGIN}?${publicAuthQuery()}`
	const response = await post<LoginResponse>(
		endpoint,
		data,
		{
			headers: { ...TOKEN_DELIVERY_HEADER }
		}
	)
	return response
}

/**
 * Complete the login MFA second step. On success the backend Set-Cookies an
 * acr=2 session (with X-Token-Delivery: cookie), so no token handling is needed
 * client-side — callers just refresh the auth state afterwards.
 */
export async function verifyMFALogin(
  data: MFALoginVerifyRequest,
  tenantId?: string,
  clientId?: string,
): Promise<LoginResponse> {
  const endpoint = `${API_ENDPOINTS.AUTH.LOGIN_MFA_VERIFY}?${publicAuthQuery({ tenantId, clientId })}`
  return post<LoginResponse>(endpoint, data, {
    headers: { ...TOKEN_DELIVERY_HEADER },
  })
}

/** Send an SMS OTP for the in-flight login MFA challenge. */
export async function sendMFALoginSMS(challengeToken: string, context?: PublicAuthContext): Promise<void> {
  await post<ApiResponse<void>>(`${API_ENDPOINTS.AUTH.LOGIN_MFA_SEND_SMS}?${publicAuthQuery(context)}`, {
    mfa_challenge_token: challengeToken,
  })
}

/** Send an Email OTP for the in-flight login MFA challenge. */
export async function sendMFALoginEmailOtp(challengeToken: string, context?: PublicAuthContext): Promise<void> {
  await post<ApiResponse<void>>(`${API_ENDPOINTS.AUTH.LOGIN_MFA_SEND_EMAIL_OTP}?${publicAuthQuery(context)}`, {
    mfa_challenge_token: challengeToken,
  }, { headers: TOKEN_DELIVERY_HEADER })
}

export async function verifyMagicLink(queryString: string): Promise<LoginResponse> {
  return post<LoginResponse>(`${API_ENDPOINTS.AUTH.MAGIC_LINK_VERIFY}?${queryString}`, {}, {
    headers: TOKEN_DELIVERY_HEADER,
  })
}

export interface SendMagicLinkContext {
  clientId?: string
  tenantId?: string
}

export async function sendMagicLink(email: string, context: SendMagicLinkContext = {}): Promise<void> {
  const query = publicAuthQuery(context)
  const endpoint = `${API_ENDPOINTS.AUTH.MAGIC_LINK_SEND}${query ? `?${query}` : ''}`
  const response = await post<ApiResponse<unknown>>(endpoint, { email })
  assertSuccess(response, 'components.api.sendSignInLinkFailed')
}

/** Begin a passkey assertion ceremony for the in-flight login MFA challenge. */
export async function beginMFALoginWebAuthn(challengeToken: string, context?: PublicAuthContext): Promise<WebAuthnAssertionOptions> {
  const r = await post<ApiResponse<WebAuthnAssertionOptions>>(`${API_ENDPOINTS.AUTH.LOGIN_MFA_WEBAUTHN_BEGIN}?${publicAuthQuery(context)}`, {
    mfa_challenge_token: challengeToken,
  })
  return unwrap(r, 'components.api.failedTo.beginWebAuthnAuthentication')
}

// Extended register request with optional query parameters
export interface RegisterServiceRequest extends Omit<RegisterRequest, 'username'> {
  clientId?: string
  tenantId?: string
  registrationFlow?: string
}

/**
 * Fetch what the signup form must collect for this client and (optional) flow.
 *
 * Public and unauthenticated. Deliberately NOT part of /oauth/connections: login
 * options are a property of the client, and a registration flow must never be
 * able to change them.
 */
export async function fetchRegistrationContext(
  clientId: string,
  registrationFlow?: string,
): Promise<RegistrationContext> {
  const params = new URLSearchParams({ client_id: clientId })
  if (registrationFlow) params.set('registration_flow', registrationFlow)

  const response = await get<ApiResponse<RegistrationContext>>(
    `${API_ENDPOINTS.AUTH.REGISTRATION_CONTEXT}?${params.toString()}`,
  )
  return unwrap(response, 'components.api.loadRegistrationContextFailed')
}

/**
 * Register a new user
 * @param data - Registration data (email + password; the server derives the username from the email)
 * @returns Promise<RegisterResponse>
 */
export async function register(data: RegisterServiceRequest): Promise<RegisterResponse> {
  const registerData: RegisterRequest = {
    email: data.email,
    password: data.password
  }

  // Omit rather than send "" — an empty string only escapes format validation by
  // accident and is treated as missing anyway, so omission is unambiguous.
  if (data.fullname?.trim()) registerData.fullname = data.fullname.trim()
  if (data.phone?.trim()) registerData.phone = data.phone.trim()

  // Build endpoint URL with query parameters if provided
  let endpoint = API_ENDPOINTS.AUTH.REGISTER
  const queryParams = new URLSearchParams()

  appendPublicAuthContext(queryParams, { clientId: data.clientId, tenantId: data.tenantId })

  if (data.registrationFlow) {
    queryParams.set('registration_flow', data.registrationFlow)
  }

  if (queryParams.toString()) {
    endpoint += `?${queryParams.toString()}`
  }

  const response = await post<RegisterResponse>(
    endpoint,
    registerData,
    {
      headers: { ...TOKEN_DELIVERY_HEADER }
    }
  )
  return response
}

/**
 * Register a new user via invite token (signed URL flow).
 * The query params carry only the signed invite token, expiration, signature,
 * and public auth context. The backend resolves the invited email, optional
 * registration flow, roles, and callback from the signed/stored invite.
 */
export async function registerInvite(
  data: RegisterInviteRequest,
  queryParams: RegisterInviteQueryParams
): Promise<RegisterResponse> {
  const params = new URLSearchParams({
    invite_token: queryParams.invite_token,
    expires: queryParams.expires,
    sig: queryParams.sig,
  })
  // email and callback_url are part of the signed URL, so they must be forwarded
  // verbatim or the server-side signature check fails.
  if (queryParams.email) params.set('email', queryParams.email)
  if (queryParams.callback_url) params.set('callback_url', queryParams.callback_url)
  appendSignedLinkContext(params, {
    clientId: queryParams.client_id,
    tenantId: queryParams.tenant_id,
  })

  const url = `${API_ENDPOINTS.AUTH.REGISTER_INVITE}?${params.toString()}`

  return post<RegisterResponse>(
    url,
    {
      // Only a username the caller chose; the server derives one from the invite.
      ...(data.username ? { username: data.username } : {}),
      password: data.password,
    },
    {
      headers: { ...TOKEN_DELIVERY_HEADER }
    }
  )
}

/**
 * Logout user
 * @returns Promise<LogoutResponse>
 */
export async function logout(): Promise<LogoutResponse> {
  const response = await post<LogoutResponse>(API_ENDPOINTS.AUTH.LOGOUT, {})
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
  let response: AccountResponse
  try {
    response = await get<AccountResponse>(API_ENDPOINTS.AUTH.ACCOUNT)
  } catch (err: unknown) {
    const apiErr = err as { status?: number }
    // 401/403 is the server's verdict: there is no session. Anything else — a
    // timeout, a 5xx, a network blip, a rate limit — means we do NOT know. It
    // must propagate so boot can record "unknown", not silently resolve to
    // "anonymous" and bounce an authenticated user through SSO.
    if (apiErr?.status === 401 || apiErr?.status === 403) return null
    throw err
  }
  return accountOrNull(response)
}

export async function fetchAccount(): Promise<AccountEntity | null> {
  try {
    return accountOrNull(await get<AccountResponse>(API_ENDPOINTS.AUTH.ACCOUNT))
  } catch { return null }
}

// An answered /account without an account is no session, not a failure; the
// thrown copy is never shown.
function accountOrNull(response: AccountResponse): AccountEntity | null {
  try {
    return unwrap(response, 'errors.status.unauthorized')
  } catch {
    return null
  }
}

/**
 * Request password reset
 * @param data - Email address for password reset
 * @returns Promise<ForgotPasswordResponse>
 */
export async function forgotPassword(data: ForgotPasswordRequest): Promise<ForgotPasswordResponse> {
  const response = await post<ForgotPasswordResponse>(
    `${API_ENDPOINTS.AUTH.FORGOT_PASSWORD}?${publicAuthQuery()}`,
    data
  )
  return response
}

// The reset link's parameters, sent back as signed.
function resetLinkQuery(queryParams: ResetPasswordQueryParams): string {
  return appendSignedLinkContext(new URLSearchParams({
    expires: queryParams.expires,
    sig: queryParams.sig,
    token: queryParams.token,
    // Signed with the rest of the link, so it must go back verbatim.
    ...(queryParams.request_id ? { request_id: queryParams.request_id } : {}),
  }), {
    clientId: queryParams.client_id,
    tenantId: queryParams.tenant_id,
  }).toString()
}

/**
 * Reset password with token from query params
 * @param data - New password
 * @param queryParams - Query parameters from the reset link (client_id, expires, provider_id, sig, token)
 * @returns Promise<ResetPasswordResponse>
 */
export async function resetPassword(
  data: ResetPasswordRequest,
  queryParams: ResetPasswordQueryParams
): Promise<ResetPasswordResponse> {
  const url = `${API_ENDPOINTS.AUTH.RESET_PASSWORD}?${resetLinkQuery(queryParams)}`

  const response = await post<ResetPasswordResponse>(url, data)
  return response
}

export interface ResetPasswordContext {
  username: string
  email: string
}

/**
 * The account a reset link resets, so the form can fill its username field for
 * password managers and check the new password against it (UIX-113). The
 * server reads the token without spending it; a dead link answers 401.
 */
export async function fetchResetPasswordContext(queryParams: ResetPasswordQueryParams): Promise<ResetPasswordContext> {
  const response = await post<ApiResponse<ResetPasswordContext>>(`${API_ENDPOINTS.AUTH.RESET_PASSWORD_CONTEXT}?${resetLinkQuery(queryParams)}`, {})
  return unwrap(response, 'components.api.failedTo.resetPasswordContext')
}

/**
 * Finish a forced password change that login answered with
 * require_password_change, and sign in (UIX-101). The ticket records the
 * factors the login already proved, so MFA is not asked a second time; the
 * session arrives as httpOnly cookies.
 */
export async function completePasswordChangeLogin(
  data: ResetPasswordRequest,
  ticket: ResetPasswordQueryParams,
): Promise<LoginResponse> {
  // Every signed parameter goes back verbatim: the signature covers all of them.
  const params = new URLSearchParams(Object.entries(ticket).filter(([, v]) => v != null) as [string, string][])
  return post<LoginResponse>(`${API_ENDPOINTS.AUTH.LOGIN_PASSWORD_CHANGE}?${params.toString()}`, data, {
    headers: TOKEN_DELIVERY_HEADER,
  })
}

export interface PasswordCheckResult {
  valid: boolean
  message?: string
  strength_score: number
  min_strength_score: number
}

/**
 * The tenant's enforced password policy applied to a candidate, so the
 * checklist and the server agree (UIX-113). No breach lookup runs here.
 */
export async function checkPassword(data: { password: string; email?: string; username?: string }): Promise<PasswordCheckResult> {
  const response = await post<ApiResponse<PasswordCheckResult>>(`${API_ENDPOINTS.AUTH.PASSWORD_CHECK}?${publicAuthQuery()}`, data)
  return unwrap(response, 'components.api.failedTo.checkPassword')
}

export interface InviteContextResponse {
  invite_token: string
  email: string
  callback_url?: string | null
  expires_at?: string | null
  status: string
}

/**
 * Look up a pending invite by its token.
 *
 * Errors propagate. The backend answers 410 Gone for a revoked or expired
 * invite, and swallowing that meant the caller could never tell a dead link from
 * a live one — the user filled in the whole form and chose a password before the
 * failure surfaced, as a raw backend string, on submit.
 */
export async function fetchInviteContext(inviteToken: string): Promise<InviteContextResponse> {
  const response = await get<ApiResponse<InviteContextResponse>>(`/invite?invite_token=${encodeURIComponent(inviteToken)}`)
  return unwrap(response, 'components.api.failedTo.loadThisInvitation')
}

// Confirm a pending account link request. Requires an authenticated session as
// the existing account. Returns the confirmed provider name and status.
// The pending link's upstream identity. Only the browser that started the
// social sign-in can read it (broker binding cookie, IDP-003).
export async function fetchAccountLink(token: string): Promise<{ provider: string; provider_name?: string; email?: string; display_name?: string }> {
  const r = await get<ApiResponse<{ provider: string; provider_name?: string; email?: string; display_name?: string }>>(
    `/account-link/${encodeURIComponent(token)}`,
  )
  return unwrap(r, 'components.api.failedTo.readAccountLink')
}

export async function confirmAccountLink(token: string): Promise<{ provider: string; status: string }> {
  const r = await post<ApiResponse<{ provider: string; status: string }>>(
    `/account-link/${token}/confirm`,
    {},
  )
  return unwrap(r, 'components.api.failedTo.confirmAccountLink')
}

// Resume a brokered OAuth flow after a user has confirmed an account link.
// Returns the downstream redirect URL the browser should navigate to.
export async function resumeBrokerSession(data: {
  broker_session_id: string
  account_link_token: string
}): Promise<{ redirect_url: string; access_token?: string }> {
  const r = await post<ApiResponse<{ redirect_url: string; access_token?: string }>>(
    API_ENDPOINTS.AUTH.BROKER_RESUME,
    data,
  )
  return unwrap(r, 'components.api.failedTo.resumeBrokerSession')
}

/** Confirm the emailed sign-up code. */
export async function verifyEmail(email: string, otp: string, phone?: string): Promise<void> {
  await post<ApiResponse<unknown>>(`/email-verification/verify?${publicAuthQuery()}`, { email, otp, ...(phone && { phone }) })
}

/** Send a fresh sign-up verification code. */
export async function sendEmailVerification(email: string): Promise<void> {
  await post<ApiResponse<unknown>>(`/email-verification/send?${publicAuthQuery()}`, { email })
}

// SMS sign-in: auth context belongs in the QUERY STRING. The backend reads it
// with authenticationContextQuery and the request DTO has no client_id /
// tenant_id fields, so body values were silently discarded. publicAuthQuery
// also resolves to the surface client rather than a tenant slug, which these
// endpoints reject outright.
export async function sendSMSLoginCode(phone: string): Promise<void> {
  await post<ApiResponse<unknown>>(`${API_ENDPOINTS.AUTH.SMS_LOGIN_SEND}?${publicAuthQuery()}`, { phone })
}

/**
 * Sign in with an SMS code. Cookie delivery like every other sign-in
 * (UIX-102): the session lands as httpOnly cookies and no bearer value reaches
 * page script.
 */
export async function verifySMSLogin(phone: string, otp: string): Promise<LoginResponse> {
  return post<LoginResponse>(`${API_ENDPOINTS.AUTH.SMS_LOGIN_VERIFY}?${publicAuthQuery()}`, { phone, otp }, {
    headers: TOKEN_DELIVERY_HEADER,
  })
}
