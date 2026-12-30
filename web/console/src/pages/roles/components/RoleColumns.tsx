import type { ColumnDef } from "@tanstack/react-table"
import { Badge } from "@maintainerd/maintainerd-ui"
import { Shield } from "lucide-react"
import { RoleActions } from "./RoleActions"
import { DataTableColumnHeader } from "@/components/data-table"
import { SystemBadge } from "@/components/badges"
import { StatusBadge } from "@/components/details/StatusBadge"
import type { Role } from "@/services/api/roles/types"
import i18n from "@/i18n"
import { formatDateTime, formatRelative } from "@/lib/format"

export const roleColumns: ColumnDef<Role>[] = [
  {
    id: "Role",
    accessorKey: "name",
    header: ({ column }) => <DataTableColumnHeader column={column} title={i18n.t("roles.columns.role")} />,
    cell: ({ row }) => {
      const role = row.original
      return (
        <div className="flex items-center gap-3 px-3 py-1 max-w-xs xl:max-w-md 2xl:max-w-xl">
          <div className="flex size-10 shrink-0 items-center justify-center rounded-lg bg-muted text-muted-foreground">
            <Shield className="size-5" />
          </div>
          <div className="flex min-w-0 flex-col gap-1">
            <div className="flex items-center gap-2">
              <span className="font-medium">{role.name}</span>
              <SystemBadge isSystem={role.is_system} />
              {role.is_default && <Badge variant="outline" className="text-xs">{i18n.t("roles.columns.default")}</Badge>}
            </div>
            <span className="text-sm text-muted-foreground truncate">{role.description}</span>
          </div>
        </div>
      )
    },
  },
  {
    id: "Status",
    accessorKey: "status",
    header: ({ column }) => <DataTableColumnHeader column={column} title={i18n.t("roles.columns.status")} />,
    cell: ({ row }) => {
      const role = row.original
      return (
        <div className="px-3 py-1">
          <StatusBadge status={role.status} />
        </div>
      )
    },
  },
  {
    id: "Created",
    accessorKey: "created_at",
    header: ({ column }) => <DataTableColumnHeader column={column} title={i18n.t("roles.columns.created")} />,
    cell: ({ row }) => {
      const role = row.original
      const createdDate = formatDateTime(role.created_at, "dateNumeric")
      return (
        <div className="flex flex-col gap-1 px-3 py-1">
          <span className="text-sm font-medium">
            {formatRelative(new Date(role.created_at))}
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
    cell: ({ row }) => {
      const role = row.original
      return (
        <div className="px-3 py-1">
          <RoleActions role={role} />
        </div>
      )
    },
  },
]
