import type { ColumnDef } from "@tanstack/react-table"
import { FileText } from "lucide-react"
import { PolicyActions } from "./PolicyActions"
import { DataTableColumnHeader } from "@/components/data-table"
import { SystemBadge, StatusBadge } from "@/components/badges"
import type { Policy } from "@/services/api/policies/types"
import i18n from "@/i18n"
import { formatDateTime, formatRelative } from "@/lib/format"

export const policyColumns: ColumnDef<Policy>[] = [
  {
    id: "Policy",
    accessorKey: "name",
    header: ({ column }) => <DataTableColumnHeader column={column} title={i18n.t("policies.columns.policy")} />,
    cell: ({ row }) => {
      const policy = row.original
      return (
        <div className="flex items-center gap-3 px-3 py-1 max-w-xs xl:max-w-md 2xl:max-w-xl">
          <div className="flex size-10 shrink-0 items-center justify-center rounded-lg bg-muted text-muted-foreground">
            <FileText className="size-5" />
          </div>
          <div className="flex min-w-0 flex-col gap-1">
            <div className="flex items-center gap-2">
              <span className="truncate font-medium">{policy.name}</span>
              <SystemBadge isSystem={policy.is_system} />
            </div>
            <span className="truncate text-sm text-muted-foreground">
              {policy.description || i18n.t("policies.columns.noDescription")}
            </span>
          </div>
        </div>
      )
    },
  },
  {
    id: "Status",
    accessorKey: "status",
    header: ({ column }) => <DataTableColumnHeader column={column} title={i18n.t("policies.columns.status")} />,
    cell: ({ row }) => (
      <div className="px-3 py-1">
        <StatusBadge status={row.original.status} />
      </div>
    ),
  },
  {
    id: "Version",
    accessorKey: "version",
    header: ({ column }) => <DataTableColumnHeader column={column} title={i18n.t("policies.columns.version")} />,
    cell: ({ row }) => (
      <div className="px-3 py-1">
        <span className="font-mono text-sm">{row.original.version}</span>
      </div>
    ),
  },
  {
    id: "Created",
    accessorKey: "created_at",
    header: ({ column }) => <DataTableColumnHeader column={column} title={i18n.t("policies.columns.created")} />,
    cell: ({ row }) => {
      const policy = row.original
      const createdDate = formatDateTime(policy.created_at, "dateNumeric")
      return (
        <div className="flex flex-col gap-1 px-3 py-1">
          <span className="text-sm font-medium">
            {formatRelative(new Date(policy.created_at))}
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
    cell: ({ row }) => {
      const policy = row.original
      return (
        <div className="px-3 py-1">
          <PolicyActions policy={policy} />
        </div>
      )
    },
  },
]
