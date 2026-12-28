/**
 * Sign-up email verification. Mutations do not toast; the page keeps its own
 * feedback.
 */

import { useMutation } from '@tanstack/react-query'
import { sendEmailVerification, verifyEmail } from '@/services/api/auth'

export function useVerifyEmail() {
  return useMutation({ mutationFn: ({ email, otp, phone }: { email: string; otp: string; phone?: string }) => verifyEmail(email, otp, phone) })
}

export function useResendEmailVerification() {
  return useMutation({ mutationFn: (email: string) => sendEmailVerification(email) })
}
