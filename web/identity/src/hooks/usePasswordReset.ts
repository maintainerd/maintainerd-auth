/**
 * The password reset link and the server's password policy check.
 */

import { useMutation, useQuery } from '@tanstack/react-query'
import { checkPassword, fetchResetPasswordContext } from '@/services/api/auth'
import type { ResetPasswordQueryParams } from '@/services/api/auth/types'

const passwordResetKeys = {
  context: (link: ResetPasswordQueryParams | null) => ['password-reset', 'context', link] as const,
}

/**
 * The account a reset link resets (UIX-113), or nothing for an incomplete
 * link. Read afresh on every visit and never retried: a dead link answers
 * 400/401, which is the verdict.
 */
export function useResetPasswordContext(link: ResetPasswordQueryParams | null) {
  return useQuery({
    queryKey: passwordResetKeys.context(link),
    queryFn: () => fetchResetPasswordContext(link!),
    enabled: link !== null,
    retry: false,
    staleTime: 0,
    gcTime: 0,
  })
}

/** The tenant's enforced policy applied to a candidate password (UIX-113). */
export function useCheckPassword() {
  return useMutation({
    mutationFn: (candidate: { password: string; email?: string; username?: string }) => checkPassword(candidate),
  })
}
