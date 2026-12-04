/**
 * Tenant Hook
 * The host's tenant, resolved by the boot sequence (app/boot.ts).
 */

import { useCallback } from 'react'
import { useAppSelector } from '@/store/hooks'

export function useTenant() {
  const { currentTenant, bootstrap, isLoading, error } = useAppSelector((state) => state.tenant)

  const getCurrentTenant = useCallback(() => {
    return currentTenant
  }, [currentTenant])

  return {
    // State
    currentTenant,
    // Full domain-bootstrap payload: surface, identity_url, console_url, and the
    // tenant's default client for this surface (in addition to tenant + branding).
    bootstrap,
    surface: bootstrap?.surface,
    identityUrl: bootstrap?.identity_url,
    consoleUrl: bootstrap?.console_url,
    defaultClient: bootstrap?.client ?? null,
    isLoading,
    error,
    // Actions
    getCurrentTenant,
  }
}
