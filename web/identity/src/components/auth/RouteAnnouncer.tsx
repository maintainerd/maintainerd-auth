import { useEffect, useRef } from 'react'
import { useLocation } from 'react-router-dom'
import { useTenant } from '@/hooks/useTenant'
import { focusPageHeading } from '@/utils/focusPageHeading'

/**
 * After every route change, move focus to the new page's heading and name the
 * document after it, so keyboard and screen-reader users hear where they are
 * instead of being left on a removed button (UIX-112). The first paint keeps
 * the browser's own focus.
 */
export function RouteAnnouncer() {
  const { pathname } = useLocation()
  const { currentTenant } = useTenant()
  const siteName = currentTenant?.display_name || currentTenant?.name
  const first = useRef(true)

  useEffect(() => {
    if (first.current) {
      first.current = false
      return
    }
    // Lazy routes render after a Suspense fallback; retry briefly.
    let tries = 0
    const timer = window.setInterval(() => {
      if (focusPageHeading(siteName) || ++tries >= 20) window.clearInterval(timer)
    }, 50)
    return () => window.clearInterval(timer)
  }, [pathname, siteName])

  return null
}
