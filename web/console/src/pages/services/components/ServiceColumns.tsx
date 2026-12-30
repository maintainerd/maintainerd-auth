import type { ColumnDef } from "@tanstack/react-table"
import { FileText, Server } from "lucide-react"
import i18n from "@/i18n"
import { formatDateTime, formatRelative } from "@/lib/format"
import { ServiceActions } from "./ServiceActions"
import { DataTableColumnHeader } from "@/components/data-table"
import { StatusBadge, SystemBadge } from "@/components/badges"
import type { Service } from "@/services/api/services/types"

export const serviceColumns: ColumnDef<Service>[] = [
  {
    id: "Service",
    accessorKey: "display_name",
    header: ({ column }) => <DataTableColumnHeader column={column} title={i18n.t("services.columns.service")} />,
    cell: ({ row }) => {
      const service = row.original
      return (
        <div className="flex items-center gap-3 px-3 py-1 max-w-xs xl:max-w-md 2xl:max-w-xl">
          <div className="flex size-10 shrink-0 items-center justify-center rounded-lg bg-muted text-muted-foreground">
            <Server className="size-5" />
          </div>
          <div className="flex min-w-0 flex-col gap-1">
            <div className="flex items-center gap-2">
              <span className="truncate font-medium">{service.display_name}</span>
              <SystemBadge isSystem={service.is_system} />
            </div>
            <span className="truncate text-sm text-muted-foreground">{service.name}</span>
          </div>
        </div>
      )
    },
  },
  {
    id: "Status",
    accessorKey: "status",
    header: ({ column }) => <DataTableColumnHeader column={column} title={i18n.t("services.columns.status")} />,
    cell: ({ row }) => (
      <div className="px-3 py-1">
        <StatusBadge status={row.original.status} />
      </div>
    ),
  },
  {
    id: "Version",
    accessorKey: "version",
    header: ({ column }) => <DataTableColumnHeader column={column} title={i18n.t("services.columns.version")} />,
    cell: ({ row }) => (
      <div className="px-3 py-1">
        <span className="font-mono text-sm">{row.original.version}</span>
      </div>
    ),
  },
  {
    id: "APIs",
    accessorKey: "api_count",
    header: ({ column }) => <DataTableColumnHeader column={column} title={i18n.t("services.columns.apis")} />,
    cell: ({ row }) => (
      <div className="flex items-center gap-2 px-3 py-1 text-sm">
        <Server className="size-4 text-muted-foreground" />
        <span className="font-medium">{row.original.api_count}</span>
      </div>
    ),
  },
  {
    id: "Policies",
    accessorKey: "policy_count",
    header: ({ column }) => <DataTableColumnHeader column={column} title={i18n.t("services.columns.policies")} />,
    cell: ({ row }) => (
      <div className="flex items-center gap-2 px-3 py-1 text-sm">
        <FileText className="size-4 text-muted-foreground" />
        <span className="font-medium">{row.original.policy_count}</span>
      </div>
    ),
  },
  {
    id: "Created",
    accessorKey: "created_at",
    header: ({ column }) => <DataTableColumnHeader column={column} title={i18n.t("services.columns.created")} />,
    cell: ({ row }) => {
      const createdAt = new Date(row.original.created_at)
      const createdDate = formatDateTime(createdAt, "dateNumeric")
      return (
        <div className="flex flex-col gap-1 px-3 py-1">
          <span className="text-sm font-medium">
            {formatRelative(createdAt)}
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
    enableSorting: false,
    enableHiding: false,
    cell: ({ row }) => (
      <div className="px-3 py-1">
        <ServiceActions service={row.original} />
      </div>
    ),
  },
]
