/**
 * Tenant Hook
 * Custom hook that uses Redux for tenant state management and initialization
 */

import { useCallback } from 'react'
import { useAppDispatch, useAppSelector } from '@/store/hooks'
import { useToast } from '@/hooks/useToast'
import { bootstrapTenantAsync } from '@/store/tenant/reducers'

export function useTenant() {
  const dispatch = useAppDispatch()
  const { showError } = useToast()
  const {
    currentTenant,
    surface,
    identityUrl,
    consoleUrl,
    consoleClient,
    isLoading,
    error,
  } = useAppSelector((state) => state.tenant)

  // Resolve the tenant for the current host via the backend bootstrap endpoint.
  // The backend resolves the tenant from the FULL host (including any subdomain),
  // so we pass `window.location.host` verbatim and never parse a slug here.
  const initializeFromHost = useCallback(async () => {
    try {
      const result = await dispatch(bootstrapTenantAsync(window.location.host)).unwrap()
      return result
    } catch (error) {
      showError('Failed to initialize tenant')
      throw error
    }
  }, [dispatch, showError])

  return {
    // State
    currentTenant,
    surface,
    identityUrl,
    consoleUrl,
    consoleClient,
    isLoading,
    error,
    // Actions
    initializeFromHost,
  }
}
