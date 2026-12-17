import { useCallback, useRef } from "react"

/**
 * Wraps an async action so a second call made while the first is still
 * running is ignored. The guard is a ref set synchronously, because a
 * `disabled={isPending}` prop only takes effect after the next render and a
 * fast double click lands before it.
 */
export function useSubmitOnce<A extends unknown[]>(action: (...args: A) => Promise<void>) {
  const inFlight = useRef(false)
  return useCallback(
    async (...args: A) => {
      if (inFlight.current) return
      inFlight.current = true
      try {
        await action(...args)
      } finally {
        inFlight.current = false
      }
    },
    [action],
  )
}
