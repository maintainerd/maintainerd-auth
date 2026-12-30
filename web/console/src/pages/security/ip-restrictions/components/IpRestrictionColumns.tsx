import type { ColumnDef } from "@tanstack/react-table"
import { CheckCircle, Minus } from "lucide-react"
import { Badge } from "@maintainerd/maintainerd-ui"
import i18n from "@/i18n"
import { formatDateTime, formatRelative } from "@/lib/format"
import { IpRestrictionActions } from "./IpRestrictionActions"
import { DataTableColumnHeader } from "@/components/data-table"
import { StatusBadge } from "@/components/details/StatusBadge"
import type { IpRestrictionRule } from "@/services/api/ip-restriction-rules/types"

export function ipRestrictionColumns(
  onEdit: (rule: IpRestrictionRule) => void,
): ColumnDef<IpRestrictionRule>[] {
  return [
    {
      id: "IP Address",
      accessorKey: "ipAddress",
      header: ({ column }) => <DataTableColumnHeader column={column} title={i18n.t("security.ipRestrictions.columns.ipAddress")} />,
      cell: ({ row }) => (
        <div className="px-3 py-1 font-mono text-sm">{row.original.ipAddress}</div>
      ),
    },
    {
      id: "Description",
      accessorKey: "description",
      header: ({ column }) => <DataTableColumnHeader column={column} title={i18n.t("security.ipRestrictions.columns.description")} />,
      cell: ({ row }) => (
        <div className="px-3 py-1 text-muted-foreground max-w-xs truncate xl:max-w-md 2xl:max-w-xl">
          {row.original.description}
        </div>
      ),
    },
    {
      id: "Type",
      accessorKey: "type",
      header: ({ column }) => <DataTableColumnHeader column={column} title={i18n.t("security.ipRestrictions.columns.type")} />,
      cell: ({ row }) => {
        const rule = row.original
        const isAllow = rule.type === "allow"
        return (
          <div className="px-3 py-1">
            <Badge variant="secondary" className="text-xs">
              {isAllow ? <CheckCircle className="h-3 w-3 mr-1" /> : <Minus className="h-3 w-3 mr-1" />}
              {isAllow ? i18n.t("security.ipRestrictions.columns.allow") : i18n.t("security.ipRestrictions.columns.deny")}
            </Badge>
          </div>
        )
      },
    },
    {
      id: "Status",
      accessorKey: "status",
      header: ({ column }) => <DataTableColumnHeader column={column} title={i18n.t("security.ipRestrictions.columns.status")} />,
      cell: ({ row }) => (
        <div className="px-3 py-1">
          <StatusBadge status={row.original.status} />
        </div>
      ),
    },
    {
      id: "Created",
      accessorKey: "createdAt",
      header: ({ column }) => <DataTableColumnHeader column={column} title={i18n.t("security.ipRestrictions.columns.created")} />,
      cell: ({ row }) => {
        const rule = row.original
        const createdDate = formatDateTime(rule.createdAt, "dateNumeric")
        return (
          <div className="flex flex-col gap-1 px-3 py-1">
            <span className="text-sm font-medium">
              {formatRelative(new Date(rule.createdAt))}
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
        const rule = row.original
        return (
          <div className="px-3 py-1">
            <IpRestrictionActions rule={rule} onEdit={onEdit} />
          </div>
        )
      },
    },
  ]
}
