import { useLayoutEffect } from "react"
import { holdSplash } from "../lib/splash"

/**
 * A full-page wait (UIX-332). What is seen is the splash of index.html, the same
 * at every step of a sign-in; the message is for screen readers only.
 */
export function LoadingScreen({ message }: { message: string }) {
  useLayoutEffect(() => holdSplash(), [])
  return (
    <div role="status" aria-live="polite" aria-busy="true" className="min-h-svh">
      <span className="sr-only">{message}</span>
    </div>
  )
}
