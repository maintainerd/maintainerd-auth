import { useCallback } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { useAppDispatch, useAppSelector } from '@/store/hooks'
import { initializeAuthAsync, refreshAccountAsync } from '@/store/auth/actions'

export function useAuth() {
  const dispatch = useAppDispatch()
  const queryClient = useQueryClient()
  const { profile, account, isAuthenticated, isLoading, isInitialized, error, status } = useAppSelector((state) => state.auth)

  const initializeAuth = useCallback(async () => {
    try {
      queryClient.clear()
      await dispatch(initializeAuthAsync()).unwrap()
    } catch {
      // Silent failure for auth initialization
    }
  }, [dispatch, queryClient])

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
    isLoading,
    isInitialized,
    status,
    error,
    // Actions
    initializeAuth,
    refreshAccount,
  }
}
