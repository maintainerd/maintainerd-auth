import type { ReactNode } from "react"
import type { LucideIcon } from "lucide-react"
import { Card, CardContent, cn } from "@maintainerd/maintainerd-ui"

const TONES = {
  neutral: "bg-muted text-muted-foreground",
  info: "bg-info-subtle text-info-text",
  success: "bg-success-subtle text-success-text",
  warning: "bg-warning-subtle text-warning-text",
  danger: "bg-destructive-subtle text-destructive-text",
} as const

/**
 * The one status message (UIX-013): an icon disc in a status tone, a title, a
 * line of copy and the actions. Two layouts, one component:
 *  - `page`: the content of a full-page status card (wrap it in LoginLayout);
 *  - `shell`: a card inside a signed-in shell, so its navigation stays.
 * Both apps carry this same file.
 */
// shortcut: @maintainerd/maintainerd-ui 0.1.0 has no status message; both apps keep this copy until a release adds one (UIX-111).
export function StatusMessage({
  icon: Icon,
  tone = "neutral",
  title,
  description,
  children,
  variant = "page",
  alert = false,
}: {
  icon: LucideIcon
  tone?: keyof typeof TONES
  title: ReactNode
  description?: ReactNode
  /** The actions. In the page layout, buttons stretch to the card width. */
  children?: ReactNode
  variant?: "page" | "shell"
  /** Announce it (an error the user did not ask for). */
  alert?: boolean
}) {
  const role = alert ? "alert" : undefined
  if (variant === "shell") {
    return (
      <Card role={role}>
        <CardContent className="flex flex-col items-center justify-center gap-4 py-12 text-center">
          <div className={cn("flex size-12 items-center justify-center rounded-full", TONES[tone])}>
            <Icon className="size-6" aria-hidden="true" />
          </div>
          <div className="space-y-1">
            <h2 className="text-lg font-semibold">{title}</h2>
            {description && <p className="mx-auto max-w-sm text-sm text-muted-foreground">{description}</p>}
          </div>
          {children && <div className="flex flex-wrap justify-center gap-2">{children}</div>}
        </CardContent>
      </Card>
    )
  }
  return (
    <div role={role} className="flex flex-col gap-8 text-center">
      <div className="flex flex-col items-center gap-3">
        <div className={cn("flex size-14 items-center justify-center rounded-full", TONES[tone])}>
          <Icon className="size-7" aria-hidden="true" />
        </div>
        <h1 className="text-2xl font-semibold tracking-tight">{title}</h1>
        {description && <p className="max-w-xs text-sm text-muted-foreground">{description}</p>}
      </div>
      {children && <div className="flex flex-col gap-2 [&>*]:w-full">{children}</div>}
    </div>
  )
}
