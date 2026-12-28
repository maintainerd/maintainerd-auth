import type { ColumnDef } from "@tanstack/react-table"
import { ShieldAlert, ShieldCheck } from "lucide-react"
import { Badge } from "@maintainerd/maintainerd-ui"
import i18n from "@/i18n"
import { EMPTY_VALUE, formatDateTime, formatRelative } from "@/lib/format"
import type { AuthEvent } from "@/services/api/auth-events/types"

const severityVariant: Record<string, "default" | "destructive" | "secondary" | "outline"> = {
  INFO: "secondary",
  WARN: "outline",
  CRITICAL: "destructive",
}

// The server lists newest first and takes no caller-chosen order (DAT-011), so no
// column here sorts (UIX-278): a header that did nothing would only mislead.
export const authEventColumns: ColumnDef<AuthEvent>[] = [
  {
    id: "event_type",
    accessorKey: "event_type",
    enableSorting: false,
    header: () => i18n.t("logMonitoring.columns.event"),
    cell: ({ row }) => {
      const event = row.original
      return (
        <div className="flex items-center gap-3 px-3 py-1 max-w-md">
          <div className="flex size-10 shrink-0 items-center justify-center rounded-lg bg-muted text-muted-foreground">
            {event.result === "success" ? (
              <ShieldCheck className="size-5 text-success-text" />
            ) : (
              <ShieldAlert className="size-5 text-destructive" />
            )}
          </div>
          <div className="flex min-w-0 flex-col gap-1">
            <span className="font-mono text-sm font-medium truncate">{event.event_type}</span>
            <span className="text-xs text-muted-foreground">{event.category}</span>
          </div>
        </div>
      )
    },
  },
  {
    id: "actor",
    enableSorting: false,
    header: () => i18n.t("logMonitoring.columns.user"),
    cell: ({ row }) => {
      const { actor, target } = row.original
      const person = actor ?? target
      if (!person) return <div className="px-3 py-1 text-sm text-muted-foreground">{EMPTY_VALUE}</div>
      return (
        <div className="flex max-w-56 flex-col gap-1 px-3 py-1">
          <span className="truncate text-sm font-medium">{person.name}</span>
          <span className="truncate text-xs text-muted-foreground">
            {actor && target && target.user_id !== actor.user_id
              ? i18n.t("logMonitoring.columns.onUser", { name: target.name })
              : person.login}
          </span>
        </div>
      )
    },
  },
  {
    id: "severity",
    accessorKey: "severity",
    enableSorting: false,
    header: () => i18n.t("logMonitoring.columns.severity"),
    cell: ({ row }) => (
      <div className="px-3 py-1">
        <Badge variant={severityVariant[row.original.severity] ?? "outline"} className="text-xs font-normal">
          {row.original.severity}
        </Badge>
      </div>
    ),
  },
  {
    id: "result",
    accessorKey: "result",
    enableSorting: false,
    header: () => i18n.t("logMonitoring.columns.result"),
    cell: ({ row }) => (
      <div className="px-3 py-1">
        <Badge
          variant={row.original.result === "success" ? "default" : "destructive"}
          className="text-xs font-normal"
        >
          {row.original.result}
        </Badge>
      </div>
    ),
  },
  {
    id: "ip_address",
    accessorKey: "ip_address",
    enableSorting: false,
    header: () => i18n.t("logMonitoring.columns.ipAddress"),
    cell: ({ row }) => (
      <div className="px-3 py-1">
        <span className="font-mono text-sm">{row.original.ip_address || EMPTY_VALUE}</span>
      </div>
    ),
  },
  {
    id: "created_at",
    accessorKey: "created_at",
    enableSorting: false,
    header: () => i18n.t("logMonitoring.columns.timestamp"),
    cell: ({ row }) => {
      const event = row.original
      const createdAtLabel = formatDateTime(event.created_at, "dateTimeNumeric")
      return (
        <div className="flex flex-col gap-1 px-3 py-1">
          <span className="text-sm font-medium">
            {formatRelative(new Date(event.created_at))}
          </span>
          <span className="text-xs text-muted-foreground">
            {createdAtLabel}
          </span>
        </div>
      )
    },
  },
]
