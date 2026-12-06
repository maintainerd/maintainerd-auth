import * as React from "react"
import { Loader2 } from "lucide-react"

import { useTranslation } from "react-i18next"

import { cn } from "@maintainerd/maintainerd-ui"

// shortcut: @maintainerd/maintainerd-ui 0.1.0 ships this file untranslated and does not export it; import it from the package once a release exports it with a translatable label (UIX-210, UIX-111).

/**
 * Loading tier 1, boot (DESIGN-SYSTEM.md 5): the one full-screen splash both
 * apps show while they bootstrap or hand over between screens. The app passes
 * its brand lockup and the message; only the message changes between screens.
 *
 * Nothing but the page background renders for the first `delayMs`, so a fast
 * bootstrap never flashes the splash.
 */
// shortcut: no 300 ms minimum display; the caller unmounts the splash. Add it
// with the bootstrap restructure (UIX-110), which owns when the splash ends.
function AppSplash({
  lockup,
  message,
  delayMs = 150,
  className,
}: {
  lockup: React.ReactNode
  message?: string
  delayMs?: number
  className?: string
}) {
  const { t } = useTranslation()
  const [visible, setVisible] = React.useState(delayMs <= 0)

  React.useEffect(() => {
    if (delayMs <= 0) return
    const timer = setTimeout(() => setVisible(true), delayMs)
    return () => clearTimeout(timer)
  }, [delayMs])

  return (
    <div
      data-slot="app-splash"
      role="status"
      aria-live="polite"
      aria-busy="true"
      className={cn(
        "flex min-h-svh flex-col items-center justify-center bg-[var(--md-auth-page-bg,var(--background))] px-4 text-foreground",
        className
      )}
    >
      {visible && (
        <div className="flex flex-col items-center gap-6 text-center">
          {lockup}
          <div className="flex items-center gap-2 text-muted-foreground">
            <Loader2 className="size-4 animate-spin" aria-hidden="true" />
            <span className="text-sm">{t("common.status.splash", { message: message ?? t("common.status.loadingDefault") })}</span>
          </div>
        </div>
      )}
    </div>
  )
}

export { AppSplash }
