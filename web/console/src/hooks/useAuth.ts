import { useCallback } from 'react'
import { useAppDispatch, useAppSelector } from '@/store/hooks'
import { refreshAccountAsync } from '@/store/auth/actions'

export function useAuth() {
  const dispatch = useAppDispatch()
  const { profile, account, isAuthenticated, status } = useAppSelector((state) => state.auth)

  // refreshAccount re-syncs auth state with the live cookie session and returns
  // the fresh account (or null). Use after events that change the account but
  // happen outside login (e.g. profile creation) so routing reflects the current
  // email_verified + profiles state.
  const refreshAccount = useCallback(async () => {
    try {
      return await dispatch(refreshAccountAsync()).unwrap()
    } catch {
      return null
    }
  }, [dispatch])

  return {
    // State
    profile,
    account,
    isAuthenticated,
    status,
    // Actions
    refreshAccount,
  }
}
