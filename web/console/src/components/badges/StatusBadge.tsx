import { cn } from "@maintainerd/maintainerd-ui"
import { STATUS_DOT, isKnownStatus, useStatusLabel } from "./status"

/** A restrained, entity-agnostic status pill: a small coloured dot + label. The
 *  `status` keyword selects the tone (theme badge config); `label` overrides the
 *  displayed text when it differs from the keyword. */
export function StatusBadge({
  status,
  label,
  className,
}: {
  status: string
  label?: string
  className?: string
}) {
  const statusLabel = useStatusLabel()
  const normalizedStatus = status?.toLowerCase() ?? ""
  const dot = (isKnownStatus(normalizedStatus) ? STATUS_DOT[normalizedStatus] : undefined) ?? "bg-muted-foreground"
  return (
    <span
      data-md-status-badge
      data-status={normalizedStatus}
      className={cn(
        "inline-flex items-center gap-1.5 rounded-md border bg-background px-2 py-0.5 text-xs font-medium",
        className,
      )}
    >
      <span data-md-status-dot className={cn("size-1.5 rounded-full", dot)} />
      {label ?? statusLabel(status)}
    </span>
  )
}
