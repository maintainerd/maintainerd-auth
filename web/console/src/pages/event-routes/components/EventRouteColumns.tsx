import type { ColumnDef } from "@tanstack/react-table"
import { Radio } from "lucide-react"
import i18n from "@/i18n"
import { formatDateTime, formatRelative } from "@/lib/format"
import { Badge } from "@maintainerd/maintainerd-ui"
import { DataTableColumnHeader } from "@/components/data-table"
import { StatusBadge } from "@/components/details/StatusBadge"
import type { EventRoute } from "@/services/api/event-routes/types"
import { EventRouteActions } from "./EventRouteActions"

export const eventRouteColumns: ColumnDef<EventRoute>[] = [
  {
    id: "event",
    accessorKey: "event_type_key",
    header: ({ column }) => <DataTableColumnHeader column={column} title={i18n.t("eventRoutes.columns.event")} />,
    cell: ({ row }) => (
      <div className="flex items-center gap-3 px-3 py-1">
        <div className="flex size-10 shrink-0 items-center justify-center rounded-lg bg-muted text-muted-foreground">
          <Radio className="size-5" />
        </div>
        <code className="truncate font-mono text-sm font-medium">{row.original.event_type_key}</code>
      </div>
    ),
  },
  {
    id: "channel",
    accessorKey: "channel",
    header: ({ column }) => <DataTableColumnHeader column={column} title={i18n.t("eventRoutes.columns.channel")} />,
    cell: ({ row }) => (
      <div className="px-3 py-1">
        <Badge variant="secondary" className="text-xs font-normal">{row.original.channel}</Badge>
      </div>
    ),
  },
  {
    id: "status",
    accessorKey: "enabled",
    header: ({ column }) => <DataTableColumnHeader column={column} title={i18n.t("eventRoutes.columns.status")} />,
    cell: ({ row }) => (
      <div className="px-3 py-1">
        <StatusBadge status={row.original.enabled ? "enabled" : "disabled"} />
      </div>
    ),
  },
  {
    id: "created_at",
    accessorKey: "created_at",
    header: ({ column }) => <DataTableColumnHeader column={column} title={i18n.t("eventRoutes.columns.created")} />,
    cell: ({ row }) => {
      const createdDate = formatDateTime(row.original.created_at, "dateNumeric")
      return (
        <div className="flex flex-col gap-1 px-3 py-1">
          <span className="text-sm font-medium">
            {formatRelative(new Date(row.original.created_at))}
          </span>
          <span className="text-xs text-muted-foreground">
            {createdDate}
          </span>
        </div>
      )
    },
  },
  {
    id: "actions",
    enableHiding: false,
    cell: ({ row }) => (
      <div className="px-3 py-1">
        <EventRouteActions route={row.original} />
      </div>
    ),
  },
]
