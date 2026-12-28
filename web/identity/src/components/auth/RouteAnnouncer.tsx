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
  const lastPath = useRef(pathname)
  const mayFocus = useRef(false)

  useEffect(() => {
    if (lastPath.current !== pathname) mayFocus.current = true
    lastPath.current = pathname
    // Lazy routes and a page's first data come after the loading screen; retry a while.
    let tries = 0
    const timer = window.setInterval(() => {
      if (focusPageHeading(siteName, mayFocus.current)) {
        mayFocus.current = false
        window.clearInterval(timer)
      } else if (++tries >= 200) window.clearInterval(timer)
    }, 50)
    return () => window.clearInterval(timer)
  }, [pathname, siteName])

  return null
}
