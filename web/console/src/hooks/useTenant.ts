/**
 * Tenant Hook
 * The host's tenant, resolved once by the boot sequence (app/boot.ts).
 */

import { useAppSelector } from '@/store/hooks'

export function useTenant() {
  const { currentTenant, surface, identityUrl, consoleUrl, consoleClient, error } = useAppSelector(
    (state) => state.tenant,
  )
  return { currentTenant, surface, identityUrl, consoleUrl, consoleClient, error }
}
