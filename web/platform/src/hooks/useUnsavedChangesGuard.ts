import { useCallback, useEffect, useState } from "react"
import { useLocation } from "react-router-dom"
import { holdNavigation, letNavigate } from "../lib/unsavedChanges"

interface PendingLeave {
  leave: () => void
  stay?: () => void
}

/**
 * Guards against losing unsaved form changes (UIX-315, UIX-365), active only
 * while `isDirty`:
 *
 *  1. A `beforeunload` prompt for a refresh, a closed tab or an external URL.
 *  2. Every other way out inside the app (the menu, feature search, the
 *     browser's back button) opens the form's own confirmation, through the
 *     app's `useLeaveBlocker`.
 *  3. `guard(action)` does the same for the ways out the form owns (Cancel, the
 *     back link). A clean form runs the action at once.
 *
 * Pair it with a confirmation driven by `isPromptOpen` / `confirmLeave` /
 * `cancelLeave`.
 */
export function useUnsavedChangesGuard(isDirty: boolean) {
  const [pending, setPending] = useState<PendingLeave | null>(null)

  const { pathname } = useLocation()
  useEffect(() => {
    if (!isDirty) return
    const handler = (e: BeforeUnloadEvent) => {
      e.preventDefault()
      e.returnValue = ""
    }
    window.addEventListener("beforeunload", handler)
    const release = holdNavigation(pathname, (leave, stay) => setPending({ leave, stay }))
    return () => {
      window.removeEventListener("beforeunload", handler)
      release()
    }
  }, [isDirty, pathname])

  const guard = useCallback(
    (action: () => void) => {
      if (isDirty) setPending({ leave: action })
      else action()
    },
    [isDirty],
  )

  const confirmLeave = useCallback(() => {
    setPending(null)
    if (pending) letNavigate(pending.leave)
  }, [pending])

  const cancelLeave = useCallback(() => {
    setPending(null)
    pending?.stay?.()
  }, [pending])

  return { guard, isPromptOpen: pending !== null, confirmLeave, cancelLeave }
}
