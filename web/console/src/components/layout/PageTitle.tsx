import { useEffect, useRef } from "react"
import { useTenant } from "@/hooks/useTenant"

const headingText = () => (document.querySelector("main h1") ?? document.querySelector("main h2"))?.textContent?.trim()

/**
 * Names the browser tab after the page on screen, "Users – Acme", and tells a
 * screen reader when that changes (UIX-341). It follows the heading itself, so a
 * details page is named once its record has loaded.
 */
export function PageTitle() {
  const site = useTenant().currentTenant?.branding?.company_name || "Maintainerd"
  const announcer = useRef<HTMLParagraphElement>(null)

  useEffect(() => {
    let last: string | undefined
    const update = () => {
      const heading = headingText()
      const title = heading ? `${heading} – ${site}` : site
      if (document.title !== title) document.title = title
      // The first page is announced by the browser itself.
      if (heading && last && heading !== last && announcer.current) announcer.current.textContent = heading
      if (heading) last = heading
    }
    const observer = new MutationObserver(update)
    observer.observe(document.body, { childList: true, subtree: true, characterData: true })
    // After the theme, which names the tab after the company alone.
    const frame = requestAnimationFrame(update)
    return () => {
      observer.disconnect()
      cancelAnimationFrame(frame)
    }
  }, [site])

  return <p ref={announcer} aria-live="polite" className="sr-only" />
}
