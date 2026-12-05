/**
 * The console's "Log out" (UIX-001, UIX-014): ends the console session and the
 * hosted-identity SSO session, and reports a sign-out whose console-session
 * POST failed so the /logout landing can say so.
 */
import { useCallback } from 'react'
import { useTenant } from '@/hooks/useTenant'
import { logout, LOGOUT_INCOMPLETE_KEY } from '@/services/api/auth'

function readIncomplete(): boolean {
  try {
    return window.sessionStorage.getItem(LOGOUT_INCOMPLETE_KEY) === '1'
  } catch {
    return false
  }
}

export function useSignOut() {
  const { identityUrl } = useTenant()

  const signOut = useCallback(() => logout(identityUrl), [identityUrl])

  /** Forgets a failed sign-out, once the user has seen it. */
  const dismissIncomplete = useCallback(() => window.sessionStorage.removeItem(LOGOUT_INCOMPLETE_KEY), [])

  return { signOut, incomplete: readIncomplete(), dismissIncomplete }
}
