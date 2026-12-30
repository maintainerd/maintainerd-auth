import type { ColumnDef } from "@tanstack/react-table"
import { Building2 } from "lucide-react"
import i18n from "@/i18n"
import { formatDateTime, formatRelative } from "@/lib/format"
import { TenantActions } from "./TenantActions"
import { DataTableColumnHeader } from "@/components/data-table"
import { StatusBadge } from "@/components/details/StatusBadge"
import type { TenantEntity } from "@/services/api/tenants/types"

export const tenantColumns: ColumnDef<TenantEntity>[] = [
  {
    id: "Tenant",
    accessorKey: "display_name",
    header: ({ column }) => <DataTableColumnHeader column={column} title={i18n.t("tenants.columns.tenant")} />,
    cell: ({ row }) => {
      const tenant = row.original
      return (
        <div className="flex items-center gap-3 px-3 py-1 max-w-xs xl:max-w-md 2xl:max-w-xl">
          <div className="flex size-10 shrink-0 items-center justify-center rounded-lg bg-muted text-muted-foreground">
            <Building2 className="size-5" />
          </div>
          <div className="flex min-w-0 flex-col gap-1">
            <span className="font-medium truncate">{tenant.display_name}</span>
            <span className="text-sm text-muted-foreground truncate">{tenant.name}</span>
          </div>
        </div>
      )
    },
  },
  {
    id: "Status",
    accessorKey: "status",
    header: ({ column }) => <DataTableColumnHeader column={column} title={i18n.t("tenants.columns.status")} />,
    cell: ({ row }) => (
      <div className="px-3 py-1">
        <StatusBadge status={row.original.status} />
      </div>
    ),
  },
  {
    id: "Created",
    accessorKey: "created_at",
    header: ({ column }) => <DataTableColumnHeader column={column} title={i18n.t("tenants.columns.created")} />,
    cell: ({ row }) => {
      const tenant = row.original
      const createdDate = formatDateTime(tenant.created_at, "dateNumeric")
      return (
        <div className="flex flex-col gap-1 px-3 py-1">
          <span className="text-sm font-medium">
            {formatRelative(new Date(tenant.created_at))}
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
      const tenant = row.original
      return (
        <div className="px-3 py-1">
          <TenantActions tenant={tenant} />
        </div>
      )
    },
  },
]
