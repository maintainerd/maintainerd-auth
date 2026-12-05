import { useCallback } from "react"
import { useAuth } from "@/hooks/useAuth"
import { useTenant } from "@/hooks/useTenant"
import { canAccess, hasAnyPermission, type AccessContext } from "@/lib/access"

const NO_PERMISSIONS: string[] = []

/** The caller's permissions and whether this console is the root tenant's. */
export function useAccessContext(): AccessContext {
  const permissions = useAuth().account?.permissions ?? NO_PERMISSIONS
  const isRootTenant = useTenant().currentTenant?.is_system ?? false
  return { permissions, isRootTenant }
}

/** Whether the caller holds at least one of `required` (UIX-009). */
export function useCan(...required: string[]): boolean {
  const { permissions } = useAccessContext()
  return hasAnyPermission(permissions, required)
}

/** A predicate over console paths for the current caller (UIX-009). */
export function useCanAccess(): (pathname: string) => boolean {
  const { permissions, isRootTenant } = useAccessContext()
  return useCallback((pathname: string) => canAccess(pathname, { permissions, isRootTenant }), [permissions, isRootTenant])
}
