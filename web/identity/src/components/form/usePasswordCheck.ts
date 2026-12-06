import { useEffect, useState } from 'react'
import type { PasswordCheckResult } from '@/services/api/auth'
import { useCheckPassword } from '@/hooks/usePasswordReset'

/**
 * Asks the server what the tenant's enforced policy says about a candidate
 * password (strength score, common passwords, context words), debounced, so
 * the checklist and the server agree (UIX-113). `enabled` should be false
 * until the local rules pass: there is no point asking about a short password.
 */
export function usePasswordCheck(
  password: string,
  identity: { email?: string; username?: string } | undefined,
  enabled: boolean,
): { result: PasswordCheckResult | null; checking: boolean } {
  const [result, setResult] = useState<PasswordCheckResult | null>(null)
  const [checking, setChecking] = useState(false)
  const { mutateAsync: checkPassword } = useCheckPassword()
  const email = identity?.email
  const username = identity?.username

  useEffect(() => {
    setResult(null)
    if (!enabled || !password) {
      setChecking(false)
      return
    }
    let cancelled = false
    setChecking(true)
    const timer = window.setTimeout(() => {
      checkPassword({ password, email, username })
        .then((r) => { if (!cancelled) setResult(r) })
        // A failed check is not a verdict: the server still enforces on submit.
        .catch(() => { if (!cancelled) setResult(null) })
        .finally(() => { if (!cancelled) setChecking(false) })
    }, 400)
    return () => {
      cancelled = true
      window.clearTimeout(timer)
    }
  }, [password, email, username, enabled, checkPassword])

  return { result, checking }
}
