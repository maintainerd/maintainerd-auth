/**
 * Tenant Hook
 * The host's tenant, resolved by the boot sequence (app/boot.ts) and held in
 * the query cache.
 */

import { useCallback, useMemo } from 'react'
import { useQuery } from '@tanstack/react-query'
import { tenantQuery } from '@/app/boot'
import { bootstrapToTenantEntity } from '@/services'

export function useTenant() {
  // Read-only: AppBootstrap alone runs the boot requests, in their order.
  const { data: bootstrap, error, isFetching } = useQuery({ ...tenantQuery(), enabled: false })
  const currentTenant = useMemo(() => (bootstrap ? bootstrapToTenantEntity(bootstrap) : null), [bootstrap])
  const getCurrentTenant = useCallback(() => currentTenant, [currentTenant])

  return {
    currentTenant,
    // Full domain-bootstrap payload: surface, identity_url, console_url, and the
    // tenant's default client for this surface (in addition to tenant + branding).
    bootstrap: bootstrap ?? null,
    surface: bootstrap?.surface,
    identityUrl: bootstrap?.identity_url,
    consoleUrl: bootstrap?.console_url,
    defaultClient: bootstrap?.client ?? null,
    // True while the tenant (re-)resolves, e.g. for a new client_id.
    isLoading: isFetching,
    error: error ? error.message : null,
    getCurrentTenant,
  }
}
