import { cn } from "@maintainerd/maintainerd-ui"

// Canonical status pill for the whole app. Common status keywords → dot colour;
// any entity's status string maps through here and unknown values fall back to a
// neutral dot. Colour is carried by a small dot (not a pastel block), which
// reads enterprise rather than "vibecoded". This is the single StatusBadge — the
// pastel/icon variant was retired so every listing, header, and tab matches.
const STATUS_DOT: Record<string, string> = {
  active: "bg-success",
  enabled: "bg-success",
  verified: "bg-success",
  accepted: "bg-success",
  allow: "bg-success",
  pending: "bg-warning",
  draft: "bg-warning",
  configuring: "bg-warning",
  maintenance: "bg-warning",
  inactive: "bg-muted-foreground",
  disabled: "bg-muted-foreground",
  archived: "bg-muted-foreground",
  expired: "bg-muted-foreground",
  deny: "bg-destructive",
  suspended: "bg-destructive",
  blocked: "bg-destructive",
  revoked: "bg-destructive",
  quarantined: "bg-destructive",
  deprecated: "bg-destructive",
}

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
  const normalizedStatus = status?.toLowerCase() ?? ""
  const dot = STATUS_DOT[normalizedStatus] ?? "bg-muted-foreground"
  return (
    <span
      data-md-status-badge
      data-status={normalizedStatus}
      className={cn(
        "inline-flex items-center gap-1.5 rounded-md border bg-background px-2 py-0.5 text-xs font-medium capitalize",
        className,
      )}
    >
      <span data-md-status-dot className={cn("size-1.5 rounded-full", dot)} />
      {label ?? status}
    </span>
  )
}
