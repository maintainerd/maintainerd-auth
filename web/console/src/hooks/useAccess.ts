import { useCallback } from "react"
import { useAppSelector } from "@/store/hooks"
import { canAccess, hasAnyPermission, type AccessContext } from "@/lib/access"

/** The caller's permissions and whether this console is the root tenant's. */
export function useAccessContext(): AccessContext {
  const permissions = useAppSelector((state) => state.auth.permissions)
  const isRootTenant = useAppSelector((state) => state.tenant.currentTenant?.is_system ?? false)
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
