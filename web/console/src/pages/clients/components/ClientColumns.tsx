import type { ColumnDef } from "@tanstack/react-table"
import { Badge } from "@maintainerd/maintainerd-ui"
import { AppWindow, Monitor, Smartphone, Globe, Cog, type LucideIcon } from "lucide-react"
import i18n from "@/i18n"
import { formatDateTime, formatRelative } from "@/lib/format"
import { ClientActions } from "./ClientActions"
import { DataTableColumnHeader } from "@/components/data-table"
import { DcrBadge, SystemBadge } from "@/components/badges"
import { StatusBadge } from "@/components/details/StatusBadge"
import type { Client, ClientType } from "@/services/api/clients/types"

// Neutral secondary badge + icon, matching the identity-provider "Provider"
// column — the pastel block variant is retired app-wide.
const TYPE_CONFIG: Record<ClientType, { icon: LucideIcon; labelKey: `clients.columns.types.${ClientType}` }> = {
  traditional: { icon: Globe, labelKey: "clients.columns.types.traditional" },
  mobile: { icon: Smartphone, labelKey: "clients.columns.types.mobile" },
  spa: { icon: Monitor, labelKey: "clients.columns.types.spa" },
  m2m: { icon: Cog, labelKey: "clients.columns.types.m2m" },
}

const getTypeBadge = (type: ClientType) => {
  const config = TYPE_CONFIG[type]
  const Icon = config?.icon ?? Monitor

  return (
    <Badge variant="secondary" className="text-xs">
      <Icon className="h-3 w-3 mr-1" />
      {config ? i18n.t(config.labelKey) : type}
    </Badge>
  )
}

export const clientColumns: ColumnDef<Client>[] = [
  {
    id: "Client",
    accessorKey: "display_name",
    header: ({ column }) => <DataTableColumnHeader column={column} title={i18n.t("clients.columns.client")} />,
    cell: ({ row }) => {
      const client = row.original
      return (
        <div className="flex items-center gap-3 px-3 py-1 max-w-xs">
          <div className="flex size-10 shrink-0 items-center justify-center rounded-lg bg-muted text-muted-foreground">
            <AppWindow className="size-5" />
          </div>
          <div className="flex min-w-0 flex-col gap-1">
            <div className="flex items-center gap-2">
              <span className="font-medium truncate">{client.display_name}</span>
              <SystemBadge isSystem={client.is_system} />
              <DcrBadge registeredVia={client.registered_via} />
            </div>
            <span className="text-sm text-muted-foreground truncate">{client.name}</span>
          </div>
        </div>
      )
    },
  },
  {
    id: "Type",
    accessorKey: "client_type",
    header: ({ column }) => <DataTableColumnHeader column={column} title={i18n.t("clients.columns.type")} />,
    cell: ({ row }) => {
      return (
        <div className="px-3 py-1">
          {getTypeBadge(row.original.client_type)}
        </div>
      )
    },
  },
  {
    id: "Status",
    accessorKey: "status",
    header: ({ column }) => <DataTableColumnHeader column={column} title={i18n.t("clients.columns.status")} />,
    cell: ({ row }) => {
      return (
        <div className="px-3 py-1">
          <StatusBadge status={row.original.status} />
        </div>
      )
    },
  },
  {
    id: "Created",
    accessorKey: "created_at",
    header: ({ column }) => <DataTableColumnHeader column={column} title={i18n.t("clients.columns.created")} />,
    cell: ({ row }) => {
      const client = row.original
      const createdDate = formatDateTime(client.created_at, "dateNumeric")
      return (
        <div className="flex flex-col gap-1 px-3 py-1">
          <span className="text-sm font-medium">
            {formatRelative(new Date(client.created_at))}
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
      const client = row.original
      return (
        <div className="px-3 py-1">
          <ClientActions client={client} />
        </div>
      )
    },
  },
]
