import * as React from "react"

import { useTranslation } from "react-i18next"

import { cn } from "@maintainerd/maintainerd-ui"

// shortcut: @maintainerd/maintainerd-ui 0.1.0 ships this file untranslated and does not export it; import it from the package once a release exports it with a translatable label (UIX-210, UIX-111).

/**
 * Loading tier 2, route (DESIGN-SYSTEM.md 5): a 2px indeterminate bar in the
 * primary colour at the top of the content area while a lazy page loads. The
 * shell stays on screen. Use it as the fallback of a <Suspense> around each
 * layout's <Outlet />. Hidden for the first `delayMs` so fast loads show
 * nothing; under reduced motion the bar is a static segment.
 */
function RouteProgress({ delayMs = 150, className }: { delayMs?: number; className?: string }) {
  const { t } = useTranslation()
  const [visible, setVisible] = React.useState(delayMs <= 0)

  React.useEffect(() => {
    if (delayMs <= 0) return
    const timer = setTimeout(() => setVisible(true), delayMs)
    return () => clearTimeout(timer)
  }, [delayMs])

  return (
    <div
      data-slot="route-progress"
      role="progressbar"
      aria-label={t("common.status.loadingPage")}
      aria-busy="true"
      className={cn("relative h-0.5 w-full overflow-hidden", className)}
    >
      {visible && (
        <div className="absolute inset-y-0 left-0 w-[30%] bg-primary motion-safe:animate-[md-route-progress_1.2s_ease-in-out_infinite]" />
      )}
    </div>
  )
}

export { RouteProgress }
