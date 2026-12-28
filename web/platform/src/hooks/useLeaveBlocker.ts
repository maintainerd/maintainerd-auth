import { useEffect, useRef } from "react"
import { useBlocker } from "react-router-dom"
import { askToLeave, navigationIsHeld, releaseNavigation } from "../lib/unsavedChanges"

/**
 * Asks before the person leaves a form with unsaved text by a way the form does
 * not own: the menu, feature search or the browser's back button. Mounted once,
 * in the app's root layout. Pairs with `useUnsavedChangesGuard`.
 *
 * Only what the person does is held. The app's own moves (to the list after a
 * save, to the sign-in page when the session ends) do not happen inside a click
 * or a key press, and pass. So does a change of the address within the page.
 */
export function useLeaveBlocker() {
  const inUserEvent = useRef(false)
  useEffect(() => {
    const mark = () => {
      inUserEvent.current = true
      setTimeout(() => {
        inUserEvent.current = false
      }, 0)
    }
    document.addEventListener("click", mark, true)
    document.addEventListener("keydown", mark, true)
    return () => {
      document.removeEventListener("click", mark, true)
      document.removeEventListener("keydown", mark, true)
    }
  }, [])

  const blocker = useBlocker(({ currentLocation: from, nextLocation: to, historyAction }) => {
    const samePage = from.pathname === to.pathname
    const byPerson = historyAction === "POP" ? !samePage || from.search !== to.search : inUserEvent.current && !samePage
    if (navigationIsHeld() && byPerson) return true
    if (!samePage) releaseNavigation()
    return false
  })
  useEffect(() => {
    if (blocker.state === "blocked") askToLeave(blocker.proceed, blocker.reset)
  }, [blocker])
}
