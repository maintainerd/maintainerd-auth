import { useCallback, useRef } from "react"

/**
 * Wraps an async action so a second call made while the first is still
 * running is ignored. The guard is a ref set synchronously, because a
 * `disabled={isPending}` prop only takes effect after the next render and a
 * fast double click lands before it (UIX-306).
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

/**
 * The same guard for a react-query mutation: pass its `mutateAsync`. A failure
 * is already reported by the mutation (its `onError` or its `error` state), so
 * the rejection is swallowed here instead of surfacing as an unhandled one.
 */
export function useMutateOnce<V, R>(mutateAsync: (variables: V) => Promise<R>) {
  const run = useCallback(
    async (variables: V) => {
      try {
        await mutateAsync(variables)
      } catch {
        // reported by the mutation itself
      }
    },
    [mutateAsync],
  )
  return useSubmitOnce(run)
}
