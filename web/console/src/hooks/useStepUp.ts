/**
 * Step-up elevation (acr=2) for the console (UIX-002, UIX-014): the bridge
 * that lets the API client's 403 `step_up_required` handling open the dialog,
 * and the ceremony's calls.
 */
import { useEffect, useRef, useState } from 'react'
import { useMutation, type UseMutationOptions } from '@tanstack/react-query'
import { getAssertion } from '@/lib/webauthn'
import { MFA_METHOD_META, extractMFACode } from '@maintainerd/auth-platform/lib/mfaMethods'
import {
  beginWebAuthnAuthentication,
  issueStepUpChallenge,
  sendStepUpEmailOtp,
  sendStepUpSMS,
  verifyStepUp,
  type StepUpChallenge,
  type StepUpVerifyResult,
} from '@/services/api/mfa'
import { registerStepUpHandler } from '@/services/api/stepUp'
import { StepUpCancelledError } from '@/services/api/errors'

type MutationOptions<TData, TVariables = void> = Omit<UseMutationOptions<TData, Error, TVariables>, 'mutationFn'>

/**
 * Registers the step-up handler while mounted. When a request is answered with
 * 403 `step_up_required`, the dialog opens; `verified` lets the client retry
 * the request on the elevated session, `cancel` fails it quietly.
 */
export function useStepUpBridge() {
  const [open, setOpen] = useState(false)
  // The in-flight ceremony's promise callbacks. A ref, so the dialog's handlers
  // settle exactly one request without re-renders racing.
  const resolverRef = useRef<{ resolve: () => void; reject: (err: Error) => void } | null>(null)

  useEffect(
    () =>
      registerStepUpHandler(
        () =>
          new Promise<void>((resolve, reject) => {
            resolverRef.current = { resolve, reject }
            setOpen(true)
          }),
      ),
    [],
  )

  const verified = () => {
    resolverRef.current?.resolve()
    resolverRef.current = null
  }

  const cancel = () => {
    resolverRef.current?.reject(new StepUpCancelledError())
    resolverRef.current = null
  }

  return { open, setOpen, verified, cancel }
}

export function useStepUpChallenge(options?: MutationOptions<StepUpChallenge>) {
  return useMutation({ ...options, mutationFn: issueStepUpChallenge })
}

export function useSendStepUpSms(options?: MutationOptions<void>) {
  return useMutation({ ...options, mutationFn: sendStepUpSMS })
}

export function useSendStepUpEmailOtp(options?: MutationOptions<void>) {
  return useMutation({ ...options, mutationFn: sendStepUpEmailOtp })
}

export interface StepUpAttempt {
  challengeToken: string
  method: string
  /** The typed code; ignored for a passkey, which runs its own ceremony. */
  code: string
}

/** Verifies the challenge with a typed code, or with a passkey assertion. */
export function useVerifyStepUp(options?: MutationOptions<StepUpVerifyResult, StepUpAttempt>) {
  return useMutation({
    ...options,
    mutationFn: async ({ challengeToken, method, code }: StepUpAttempt) => {
      if (MFA_METHOD_META[method]?.webauthn) {
        const assertion = await getAssertion(await beginWebAuthnAuthentication())
        return verifyStepUp(challengeToken, method, { assertion })
      }
      return verifyStepUp(challengeToken, method, { code: extractMFACode(method, code) })
    },
  })
}
