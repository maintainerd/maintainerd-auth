import { useCallback } from 'react'
import { useSearchParams, type To } from 'react-router-dom'

/**
 * The query keys that carry a relying party's sign-in through every detour
 * (forgot password, verify email, SMS, recovery, status pages). Anything else on
 * the current URL (reset tokens, link signatures, account-link handles) stays
 * behind (UIX-106).
 */
export const FLOW_PARAMS = ['client_id', 'request_id', 'return_to', 'login_hint', 'ui_locales'] as const

export function flowSearch(search: string | URLSearchParams): string {
  const current = new URLSearchParams(search)
  const kept = new URLSearchParams()
  for (const key of FLOW_PARAMS) {
    const value = current.get(key)
    if (value) kept.set(key, value)
  }
  return kept.toString()
}

/** `flowTo('/login')` → the path with the current sign-in flow kept. */
export function useFlowLink() {
  const [searchParams] = useSearchParams()
  return useCallback((pathname: string): To => {
    const search = flowSearch(searchParams)
    return search ? { pathname, search: `?${search}` } : { pathname }
  }, [searchParams])
}
