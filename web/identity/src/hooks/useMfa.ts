/**
 * The signed-in account's own second factors: status, enrolment, removal,
 * backup codes and reset, plus signed-out backup-code recovery.
 */
import { useMutation, useQuery, useQueryClient, type UseMutationOptions } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { base64urlToBuffer, serializeCredential } from '@/lib/webauthn'
import {
  beginEmailOtpEnrollment,
  beginSMSEnrollment,
  beginTOTPEnrollment,
  beginWebAuthnRegistration,
  deleteWebAuthnCredential,
  disableEmailOtp,
  disableSMS,
  disableTOTP,
  fetchMFAStatus,
  finishTOTPEnrollment,
  finishWebAuthnRegistration,
  recoverWithBackupCode,
  regenerateBackupCodes,
  resetAllMFA,
  verifyEmailOtpEnrollment,
  verifySMSEnrollment,
  type BackupCodeRecoveryRequest,
  type BackupCodesResponse,
  type TOTPEnrollResponse,
  type WebAuthnCredentialSummary,
} from '@/services/api/mfa'

type MutationOptions<TData, TVariables = void> = Omit<UseMutationOptions<TData, Error, TVariables>, 'mutationFn'>

export const mfaKeys = {
  all: ['mfa'] as const,
  status: () => [...mfaKeys.all, 'status'] as const,
}

/** Retry and freshness stay per caller: each screen kept its own before (identity defaults to retry: 1). */
export function useMfaStatus(options?: { enabled?: boolean; staleTime?: number; retry?: false }) {
  return useQuery({ queryKey: mfaKeys.status(), queryFn: fetchMFAStatus, ...options })
}

/** A write that changes the factor set, so the status query is refetched before the caller's onSuccess. */
function useStatusChangingMutation<TData, TVariables>(
  mutationFn: (vars: TVariables) => Promise<TData>,
  options?: MutationOptions<TData, TVariables>,
) {
  const queryClient = useQueryClient()
  return useMutation({
    ...options,
    mutationFn,
    onSuccess: (...args) => {
      queryClient.invalidateQueries({ queryKey: mfaKeys.status() })
      return options?.onSuccess?.(...args)
    },
  })
}

// ── Authenticator app (TOTP) + backup codes ──────────────────────────────────

export function useBeginTotpEnrollment(options?: MutationOptions<TOTPEnrollResponse>) {
  return useMutation({ ...options, mutationFn: beginTOTPEnrollment })
}

export function useFinishTotpEnrollment(options?: MutationOptions<BackupCodesResponse, string>) {
  return useStatusChangingMutation((code: string) => finishTOTPEnrollment({ code }), options)
}

export function useDisableTotp(options?: MutationOptions<void>) {
  return useStatusChangingMutation(disableTOTP, options)
}

export function useRegenerateBackupCodes(options?: MutationOptions<BackupCodesResponse>) {
  return useStatusChangingMutation(regenerateBackupCodes, options)
}

// ── SMS ──────────────────────────────────────────────────────────────────────

export function useBeginSmsEnrollment(options?: MutationOptions<void, string>) {
  return useMutation({ ...options, mutationFn: (phone: string) => beginSMSEnrollment(phone) })
}

export function useVerifySmsEnrollment(options?: MutationOptions<void, { phone: string; code: string }>) {
  return useStatusChangingMutation(
    (vars: { phone: string; code: string }) => verifySMSEnrollment(vars.phone, vars.code),
    options,
  )
}

export function useDisableSms(options?: MutationOptions<void>) {
  return useStatusChangingMutation(disableSMS, options)
}

// ── Email OTP ────────────────────────────────────────────────────────────────

export function useBeginEmailOtpEnrollment(options?: MutationOptions<void, string>) {
  return useMutation({ ...options, mutationFn: (email: string) => beginEmailOtpEnrollment(email) })
}

export function useVerifyEmailOtpEnrollment(options?: MutationOptions<void, { email: string; code: string }>) {
  return useStatusChangingMutation(
    (vars: { email: string; code: string }) => verifyEmailOtpEnrollment(vars.email, vars.code),
    options,
  )
}

export function useDisableEmailOtp(options?: MutationOptions<void>) {
  return useStatusChangingMutation(disableEmailOtp, options)
}

// ── Passkeys ─────────────────────────────────────────────────────────────────

/** Runs the whole registration ceremony; the variable is the key's display name. */
export function useRegisterPasskey(options?: MutationOptions<WebAuthnCredentialSummary, string>) {
  const { t } = useTranslation()
  return useStatusChangingMutation(async (name: string) => {
    const result = await beginWebAuthnRegistration()
    const pk = result.publicKey
    const publicKey: PublicKeyCredentialCreationOptions = {
      rp: pk.rp,
      user: { id: base64urlToBuffer(pk.user.id), name: pk.user.name, displayName: pk.user.displayName },
      challenge: base64urlToBuffer(pk.challenge),
      pubKeyCredParams: pk.pubKeyCredParams,
      timeout: pk.timeout,
      attestation: pk.attestation,
      authenticatorSelection: pk.authenticatorSelection,
    }
    try {
      const credential = await navigator.credentials.create({ publicKey })
      if (!credential) throw new Error(t('mfa.passkey.cancelled'))
      return finishWebAuthnRegistration(name, serializeCredential(credential as PublicKeyCredential))
    } catch (err) {
      if (err instanceof DOMException && err.name === 'NotAllowedError') throw new Error(t('mfa.passkey.cancelled'))
      throw err
    }
  }, options)
}

export function useDeletePasskey(options?: MutationOptions<void, string>) {
  return useStatusChangingMutation((credentialUuid: string) => deleteWebAuthnCredential(credentialUuid), options)
}

// ── Reset + recovery ─────────────────────────────────────────────────────────

export function useResetAllMfa(options?: MutationOptions<void>) {
  return useStatusChangingMutation(resetAllMFA, options)
}

export function useRecoverWithBackupCode() {
  return useMutation({ mutationFn: (req: BackupCodeRecoveryRequest) => recoverWithBackupCode(req) })
}
