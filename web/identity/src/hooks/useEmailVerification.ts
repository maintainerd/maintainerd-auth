/**
 * Sign-up email verification. Mutations do not toast; the page keeps its own
 * feedback.
 */

import { useMutation } from '@tanstack/react-query'
import { sendEmailVerification, verifyEmail } from '@/services/api/auth'

export function useVerifyEmail() {
  return useMutation({ mutationFn: ({ email, otp }: { email: string; otp: string }) => verifyEmail(email, otp) })
}

export function useResendEmailVerification() {
  return useMutation({ mutationFn: (email: string) => sendEmailVerification(email) })
}
