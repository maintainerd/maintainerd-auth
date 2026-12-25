import { useCallback, useEffect, useState } from "react"

/**
 * Guards against losing unsaved form changes (UIX-315). Two layers:
 *
 *  1. A `beforeunload` prompt for browser refresh / tab close / navigating to an
 *     external URL, active only while `isDirty`.
 *  2. `guard(action)` wraps an in-app navigation the form owns (Cancel, Back
 *     link): when the form is dirty it opens a confirmation and runs the action
 *     only once the person confirms; otherwise it runs immediately.
 *
 * Pair it with `<UnsavedChangesDialog>` driven by `isPromptOpen` / `confirmLeave`
 * / `cancelLeave`. Navigations the form does not route through `guard` (the
 * sidebar links) are not intercepted; `beforeunload` still covers hard reloads.
 */
export function useUnsavedChangesGuard(isDirty: boolean) {
  // Wrapped in an object so setState never treats the action as an updater.
  const [pendingAction, setPendingAction] = useState<{ run: () => void } | null>(null)

  useEffect(() => {
    if (!isDirty) return
    const handler = (e: BeforeUnloadEvent) => {
      e.preventDefault()
      e.returnValue = ""
    }
    window.addEventListener("beforeunload", handler)
    return () => window.removeEventListener("beforeunload", handler)
  }, [isDirty])

  const guard = useCallback(
    (action: () => void) => {
      if (isDirty) setPendingAction({ run: action })
      else action()
    },
    [isDirty],
  )

  const confirmLeave = useCallback(() => {
    const action = pendingAction?.run
    setPendingAction(null)
    action?.()
  }, [pendingAction])

  const cancelLeave = useCallback(() => setPendingAction(null), [])

  return { guard, isPromptOpen: pendingAction !== null, confirmLeave, cancelLeave }
}
