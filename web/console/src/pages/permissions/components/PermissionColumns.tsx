import { createColumnHelper } from "@tanstack/react-table"
import { DataTableColumnHeader } from "@/components/data-table"
import { StatusBadge } from "@/components/details"
import i18n from "@/i18n"
import { EMPTY_VALUE, formatDateTime } from "@/lib/format"
import type { PermissionEntity } from "@/services/api/permissions/types"

const columnHelper = createColumnHelper<PermissionEntity>()

export const permissionColumns = [
  columnHelper.accessor("name", {
    header: ({ column }) => <DataTableColumnHeader column={column} title={i18n.t("permissions.columns.name")} />,
    cell: ({ getValue }) => <span className="font-medium max-md:whitespace-normal max-md:break-all">{getValue()}</span>,
  }),
  columnHelper.accessor("description", {
    header: () => i18n.t("permissions.columns.description"),
    cell: ({ getValue }) => <span className="text-sm text-muted-foreground max-md:whitespace-normal">{getValue() ?? EMPTY_VALUE}</span>,
  }),
  columnHelper.display({
    id: "api",
    header: () => i18n.t("permissions.columns.api"),
    cell: ({ row }) => <span className="text-sm">{row.original.api?.display_name ?? row.original.api?.name ?? EMPTY_VALUE}</span>,
  }),
  columnHelper.accessor("status", {
    header: () => i18n.t("permissions.columns.status"),
    cell: ({ getValue }) => <StatusBadge status={getValue()} />,
  }),
  columnHelper.accessor("is_system", {
    header: () => i18n.t("permissions.columns.type"),
    cell: ({ getValue }) => getValue() ? <span className="text-xs text-muted-foreground">{i18n.t("permissions.columns.system")}</span> : null,
  }),
  columnHelper.accessor("created_at", {
    header: ({ column }) => <DataTableColumnHeader column={column} title={i18n.t("permissions.columns.created")} />,
    cell: ({ getValue }) => <span className="text-sm text-muted-foreground">{formatDateTime(getValue(), "date")}</span>,
  }),
]
