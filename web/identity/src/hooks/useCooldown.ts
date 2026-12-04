import { useCallback, useEffect, useState } from 'react'

/**
 * A Retry-After countdown for a throttled form (UIX-107): start(seconds) and
 * read secondsLeft, which ticks to 0. A missing value starts nothing.
 */
export function useCooldown() {
  const [secondsLeft, setSecondsLeft] = useState(0)

  useEffect(() => {
    if (secondsLeft <= 0) return
    const timer = window.setTimeout(() => setSecondsLeft((s) => s - 1), 1000)
    return () => window.clearTimeout(timer)
  }, [secondsLeft])

  const start = useCallback((seconds?: number) => {
    if (seconds && seconds > 0) setSecondsLeft(Math.ceil(seconds))
  }, [])

  return { secondsLeft, start }
}
