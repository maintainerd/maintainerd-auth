/**
 * Tenant Hook
 * The host's tenant, resolved once by the boot sequence (app/boot.ts) and held
 * in the query cache.
 */

import { useQuery } from '@tanstack/react-query'
import { tenantQuery } from '@/app/boot'

export function useTenant() {
  // Read-only: AppBootstrap alone runs the boot requests, in their order.
  const { data } = useQuery({ ...tenantQuery, enabled: false })
  return {
    currentTenant: data?.currentTenant ?? null,
    surface: data?.surface ?? null,
    identityUrl: data?.identityUrl ?? null,
    consoleUrl: data?.consoleUrl ?? null,
    issuer: data?.issuer ?? null,
    consoleClient: data?.consoleClient ?? null,
    error: data?.error ?? null,
  }
}
