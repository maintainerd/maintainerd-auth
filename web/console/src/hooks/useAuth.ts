import { useCallback, useMemo } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { authStatusOf, sessionQuery } from '@/app/boot'
import { fetchAccount } from '@/services'
import type { AccountEntity, ProfileEntity } from '@/services/api/auth/types'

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

/**
 * The signed-in session, read from the one session query (app/boot.ts).
 * Anything making a redirect decision must read `status`, not
 * `isAuthenticated`, which is false for both `unknown` and `error`.
 */
export function useAuth() {
  const queryClient = useQueryClient()
  // Read-only: AppBootstrap alone runs the boot requests, in their order.
  const query = useQuery({ ...sessionQuery, enabled: false })
  const account = query.data ?? null
  const status = authStatusOf(query)
  const profile = useMemo(() => profileOf(account), [account])

  // refreshAccount re-reads /account with the live cookie session and returns
  // the fresh account (or null), so routing reflects changes made outside the
  // boot (e.g. the OAuth callback just set the session cookie).
  const refreshAccount = useCallback(async () => {
    let fresh: AccountEntity | null = null
    try {
      fresh = await fetchAccount()
    } catch {
      fresh = null
    }
    queryClient.setQueryData(sessionQuery.queryKey, fresh)
    return fresh
  }, [queryClient])

  return {
    profile,
    account,
    isAuthenticated: status === 'authenticated',
    status,
    refreshAccount,
  }
}
