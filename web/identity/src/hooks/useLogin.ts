/**
 * Sign-in flow hooks: the login page's provider list, passwordless and SMS
 * sign-in, the forced password change and the login MFA step. Mutations do not
 * toast or route; the caller keeps its own feedback.
 */

import { useMutation, useQuery } from '@tanstack/react-query'
import {
  beginMFALoginWebAuthn,
  completePasswordChangeLogin,
  fetchAccount,
  sendMagicLink,
  sendMFALoginEmailOtp,
  sendMFALoginSMS,
  sendSMSLoginCode,
  verifyMagicLink,
  verifySMSLogin,
  type SendMagicLinkContext,
} from '@/services/api/auth'
import type { ResetPasswordQueryParams, ResetPasswordRequest } from '@/services/api/auth/types'
import { fetchOAuthConnections } from '@/services/api/oauth'
import { getAssertion } from '@/lib/webauthn'
import { MFA_METHOD_META, extractMFACode } from '@maintainerd/auth-platform/lib/mfaMethods'
import { useAuth } from '@/hooks/useAuth'

const loginKeys = {
  connections: (clientId: string | undefined) => ['login', 'connections', clientId] as const,
}

/**
 * The in-flight authorize request's client options (providers, password,
 * magic link, sign-up), read once per visit with no retry, as the page always
 * did; a failure is shown, not retried.
 */
export function useLoginConnections(clientId: string | undefined, enabled: boolean) {
  return useQuery({
    queryKey: loginKeys.connections(clientId),
    queryFn: () => fetchOAuthConnections(clientId!),
    enabled: enabled && Boolean(clientId),
    retry: false,
    staleTime: 0,
    gcTime: 0,
  })
}

export function useSendMagicLink() {
  return useMutation({
    mutationFn: ({ email, context }: { email: string; context: SendMagicLinkContext }) => sendMagicLink(email, context),
  })
}

/**
 * Spends the emailed link. Unless MFA is still owed, the session it issued is
 * read straight away; it is not written to the session cache, since the page
 * reloads into the app.
 */
export function useVerifyMagicLink() {
  return useMutation({
    mutationFn: async (signedQuery: string) => {
      const response = await verifyMagicLink(signedQuery)
      if (response.data?.mfa_required) return { response, account: undefined }
      return { response, account: await fetchAccount() }
    },
  })
}

export function useCompletePasswordChange() {
  return useMutation({
    mutationFn: ({ password, ticket }: { password: ResetPasswordRequest; ticket: ResetPasswordQueryParams }) =>
      completePasswordChangeLogin(password, ticket),
  })
}

export function useSendSMSLoginCode() {
  return useMutation({ mutationFn: (phone: string) => sendSMSLoginCode(phone) })
}

export function useVerifySMSLogin() {
  return useMutation({ mutationFn: ({ phone, otp }: { phone: string; otp: string }) => verifySMSLogin(phone, otp) })
}

/** The login MFA second step for one challenge: code delivery and the verify. */
export function useLoginMFA(challengeToken: string, context: { tenantId?: string; clientId?: string }) {
  const { completeMFALogin } = useAuth()
  const { tenantId, clientId } = context

  const sendSMS = useMutation({ mutationFn: () => sendMFALoginSMS(challengeToken, { tenantId, clientId }) })
  const sendEmailOtp = useMutation({ mutationFn: () => sendMFALoginEmailOtp(challengeToken, { tenantId, clientId }) })
  const verify = useMutation({
    mutationFn: async ({ method, code, rememberDevice }: { method: string; code: string; rememberDevice: boolean }) => {
      if (MFA_METHOD_META[method]?.webauthn) {
        const options = await beginMFALoginWebAuthn(challengeToken, { tenantId, clientId })
        const assertion = await getAssertion(options)
        return completeMFALogin(challengeToken, method, { assertion }, tenantId, clientId, rememberDevice)
      }
      return completeMFALogin(challengeToken, method, { code: extractMFACode(method, code) }, tenantId, clientId, rememberDevice)
    },
  })

  return { sendSMS, sendEmailOtp, verify }
}
