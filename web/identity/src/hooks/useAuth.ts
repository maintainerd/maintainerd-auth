import { useCallback, useMemo } from 'react'
import { useSearchParams } from 'react-router-dom'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import i18n from '@/i18n'
import { authStatusOf, endSession, sessionQuery } from '@/app/boot'
import {
  login as authLogin,
  verifyMFALogin,
  register as authRegister,
  registerInvite as authRegisterInvite,
  logout as authLogout,
  validateAuthentication,
  forgotPassword as authForgotPassword,
  resetPassword as authResetPassword,
  type ResetPasswordRequest,
  type ResetPasswordQueryParams,
} from '@/services'
import type { AccountEntity, ProfileEntity } from '@/services/api/auth/types'
import { ApiError } from '@/services/api/client'
import { useTenant } from '@/hooks/useTenant'
import { clearOAuthReturnTo, clearInviteCallback } from '@/utils/oauthRedirect'
import { clearPendingOAuthFlow } from '@/utils/oauthFlow'
import { forgetRememberedClientId } from '@/utils/clientContext'

// RegisterInput is the signup payload the form collects. fullname and phone are
// present only when the resolved registration context requires them.
export interface RegisterInput {
  email: string
  password: string
  fullname?: string
  phone?: string
}

export interface ResetPasswordInput {
  password: ResetPasswordRequest
  queryParams: ResetPasswordQueryParams
}

/**
 * What a failed auth call throws: a plain object that keeps the typed code and
 * Retry-After, so the form branches on the code and counts down instead of
 * matching text (UIX-104/107), the status, so a caller tells an invalid link
 * (404) from a field problem (400), and the validation details for the fields.
 */
function rejection(error: unknown, fallback: string) {
  const message = error instanceof Error ? error.message : fallback
  return error instanceof ApiError
    ? { message, code: error.code, retryAfter: error.retryAfter, status: error.status, responseData: error.responseData }
    : { message }
}

function profileOf(account: AccountEntity | null): ProfileEntity | null {
  const first = account?.profiles?.[0]
  if (!account || !first) return null
  return {
    profile_id: first.profile_id,
    email: account.email,
    first_name: first.first_name,
    last_name: first.last_name || '',
    display_name: first.display_name || '',
    phone: account.phone,
    created_at: '',
    updated_at: '',
  } as ProfileEntity
}

// clearAuthContinuationState drops every client-side marker that could survive
// a logout and hijack the NEXT session's landing: the OAuth return-to / invite
// callback / pending broker-flow records, plus the register/verify hints. Left
// behind, a stale return-to would throw the next login into an abandoned
// /authorize flow instead of the account.
function clearAuthContinuationState() {
  clearOAuthReturnTo()
  clearInviteCallback()
  clearPendingOAuthFlow()
  forgetRememberedClientId()
  try {
    window.sessionStorage.removeItem('register_email')
    window.sessionStorage.removeItem('register_fullname')
    window.sessionStorage.removeItem('register_phone')
    window.sessionStorage.removeItem('phone_verification_required')
  } catch {
    // sessionStorage may be unavailable (privacy mode); nothing to clear then.
  }
}

/**
 * The signed-in session and the sign-in actions. The session is the one
 * session query (app/boot.ts): nothing else stores the account. Anything
 * making a redirect decision must read `status`, not `isAuthenticated`, which
 * is false for both `unknown` and `error`.
 */
export function useAuth() {
  const queryClient = useQueryClient()
  const [searchParams] = useSearchParams()
  // Read-only: AppBootstrap alone runs the boot requests, in their order.
  const query = useQuery({ ...sessionQuery, enabled: false })
  const account = query.data ?? null
  const status = authStatusOf(query)
  const profile = useMemo(() => profileOf(account), [account])
  // Tenant slug resolved by the domain bootstrap (never parsed from the host).
  const tenantSlug = useTenant().currentTenant?.name

  // A password or MFA step that issued a session: load it and record it. No
  // account means no session yet (MFA pending, or a forced password change);
  // marking that "signed in" let the guard redirect away before the next step
  // could render (UIX-101). An account that could not be read, because of a rate
  // limit or an outage, is an error for the form to show: taken for "no session"
  // it brought the empty form back without a word (UIX-354).
  const signIn = useCallback(async () => {
    const fresh = await validateAuthentication()
    if (fresh) queryClient.setQueryData(sessionQuery.queryKey, fresh)
    return fresh
  }, [queryClient])

  const login = useCallback(async (email: string, password: string) => {
    try {
      const response = await authLogin({ username: email, password })
      // MFA enrolled: password step passed but a second factor is required.
      // Surface the challenge to the UI instead of fetching a (nonexistent) session.
      if (response.data?.mfa_required) {
        return {
          requiresProfileSetup: false,
          mfaRequired: true,
          challengeToken: response.data.mfa_challenge_token ?? '',
          allowedMethods: response.data.mfa_allowed_methods ?? [],
          /**
           * Authenticator code length for this tenant, 6 or 8. Carried through
           * the challenge because the second step cannot read the MFA policy:
           * the user is not authenticated yet.
           */
          totpDigits: response.data.mfa_totp_digits ?? 6,
        }
      }
      // Forced password change: no session exists yet, so fetching the account
      // would fail. Hand the signed /reset-password ticket to the UI instead.
      if (response.data?.require_password_change && !response.data.access_token) {
        return {
          mfaRequired: false,
          passwordChangeRequired: true,
          passwordChangeParams: response.data.password_change_params,
        }
      }
      return { account: await signIn(), mfaRequired: false }
    } catch (error: unknown) {
      throw rejection(error, i18n.t('components.store.loginFailed'))
    }
  }, [signIn])

  // completeMFALogin finishes the login MFA second step: the verify call
  // Set-Cookies an acr=2 session, after which the account loads as for a
  // normal login.
  const completeMFALogin = useCallback(async (
    challengeToken: string,
    method: string,
    proof: { code?: string; assertion?: unknown },
    tenantId?: string,
    clientId?: string,
    rememberDevice?: boolean,
  ) => {
    try {
      const response = await verifyMFALogin({
        mfa_challenge_token: challengeToken,
        method,
        code: proof.code,
        assertion: proof.assertion,
        remember_device: rememberDevice,
      }, tenantId, clientId)
      // Forced password change is deferred until after MFA; still no session.
      if (response.data?.require_password_change && !response.data.access_token) {
        return {
          account: null,
          passwordChangeRequired: true,
          passwordChangeParams: response.data.password_change_params,
        }
      }
      return { account: await signIn(), passwordChangeRequired: undefined, passwordChangeParams: undefined }
    } catch (error: unknown) {
      throw rejection(error, i18n.t('components.store.mfaVerificationFailed'))
    }
  }, [signIn])

  // An object parameter rather than positional args: fullname and phone are
  // conditional on the registration flow, and two optional trailing strings would
  // be trivial to transpose. Registration does not sign the user in.
  const register = useCallback(async (input: RegisterInput) => {
    const clientId = searchParams.get('client_id')
    const registrationFlow = searchParams.get('registration_flow')
    try {
      const response = await authRegister({
        email: input.email,
        password: input.password,
        fullname: input.fullname,
        phone: input.phone,
        clientId: clientId || undefined,
        // Tenant comes from the domain bootstrap (its slug), never from a query param.
        tenantId: tenantSlug ?? undefined,
        registrationFlow: registrationFlow || undefined,
      })
      return { data: response.data }
    } catch (error: unknown) {
      // Every actionable backend message ("fullname is required by the
      // registration flow", "username already taken", …) reaches the form.
      throw rejection(error, i18n.t('components.store.registrationFailed'))
    }
  }, [searchParams, tenantSlug])

  const registerInvite = useCallback(async (
    email: string,
    password: string,
  ) => {
    try {
      const response = await authRegisterInvite(
        { password },
        {
          invite_token: searchParams.get('invite_token') || '',
          expires: searchParams.get('expires') || '',
          sig: searchParams.get('sig') || '',
          // email + callback_url are signed into the invite URL; forward them
          // verbatim so the backend signature check passes.
          email: searchParams.get('email') || email,
          callback_url: searchParams.get('callback_url') || undefined,
          client_id: searchParams.get('client_id') || undefined,
          tenant_id: searchParams.get('tenant_id') || undefined,
        },
      )
      return { data: response.data }
    } catch (error: unknown) {
      throw rejection(error, i18n.t('components.store.registrationFailed'))
    }
  }, [searchParams])

  // The tenant stays: it belongs to the host, not the session. A failure is
  // the caller's to report (it rethrows); the local state is cleared either way.
  const logout = useCallback(async () => {
    try {
      await authLogout()
    } finally {
      endSession(queryClient)
      clearAuthContinuationState()
    }
  }, [queryClient])

  // refreshAccount re-syncs the session with the live cookie and returns the
  // fresh account (or null). Use after register / verify email / create
  // profile so routing reflects the current email_verified + profiles state.
  // When the server gives no verdict the known account stays: a passing outage
  // is not a sign-out.
  const refreshAccount = useCallback(async () => {
    let fresh: AccountEntity | null
    try {
      fresh = await validateAuthentication()
    } catch {
      return queryClient.getQueryData<AccountEntity | null>(sessionQuery.queryKey) ?? null
    }
    queryClient.setQueryData(sessionQuery.queryKey, fresh)
    return fresh
  }, [queryClient])

  // requestId: the relying party's pending authorize request, carried in the
  // emailed reset link so signing in afterwards returns to the app (UIX-106).
  const forgotPassword = useCallback(async (email: string, requestId?: string) => {
    try {
      await authForgotPassword(requestId ? { email, request_id: requestId } : { email })
    } catch (error: unknown) {
      throw { message: error instanceof Error ? error.message : i18n.t('components.store.sendResetEmailFailed') }
    }
  }, [])

  const resetPassword = useCallback(async (data: ResetPasswordInput) => {
    try {
      await authResetPassword(data.password, data.queryParams)
    } catch (error: unknown) {
      throw { message: error instanceof Error ? error.message : i18n.t('components.store.resetPasswordFailed') }
    }
  }, [])

  return {
    // State
    profile,
    account,
    isAuthenticated: status === 'authenticated',
    status,
    // Actions
    login,
    completeMFALogin,
    register,
    registerInvite,
    logout,
    refreshAccount,
    forgotPassword,
    resetPassword,
  }
}
