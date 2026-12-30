import type { ColumnDef } from "@tanstack/react-table"
import { Mail } from "lucide-react"
import { DataTableColumnHeader } from "@/components/data-table"
import { StatusBadge } from "@/components/details/StatusBadge"
import i18n from "@/i18n"
import { formatDateTime, formatRelative } from "@/lib/format"
import type { Invite } from "@/services/api/invites/types"
import { InviteActions } from "./InviteActions"

export const inviteColumns: ColumnDef<Invite>[] = [
  {
    id: "Email",
    accessorKey: "invited_email",
    header: ({ column }) => <DataTableColumnHeader column={column} title={i18n.t("invitations.columns.email")} />,
    cell: ({ row }) => (
      <div className="flex items-center gap-3 px-3 py-1 max-w-xs xl:max-w-md 2xl:max-w-xl">
        <div className="flex size-10 shrink-0 items-center justify-center rounded-lg bg-muted text-muted-foreground">
          <Mail className="size-5" />
        </div>
        <span className="truncate font-medium">{row.original.invited_email}</span>
      </div>
    ),
  },
  {
    id: "Status",
    accessorKey: "status",
    header: ({ column }) => <DataTableColumnHeader column={column} title={i18n.t("invitations.columns.status")} />,
    cell: ({ row }) => (
      <div className="px-3 py-1">
        <StatusBadge status={row.original.status} />
      </div>
    ),
  },
  {
    id: "Registration flow",
    accessorKey: "registration_flow_name",
    enableSorting: false,
    header: ({ column }) => <DataTableColumnHeader column={column} title={i18n.t("invitations.columns.registrationFlow")} />,
    cell: ({ row }) => (
      <div className="px-3 py-1">
        <span className="text-sm">
          {row.original.registration_flow_name ?? (
            <span className="text-muted-foreground">{i18n.t("invitations.columns.defaultRegistration")}</span>
          )}
        </span>
      </div>
    ),
  },
  {
    id: "Expires",
    accessorKey: "expires_at",
    header: ({ column }) => <DataTableColumnHeader column={column} title={i18n.t("invitations.columns.expires")} />,
    cell: ({ row }) => (
      <div className="px-3 py-1">
        <span className="text-sm">{formatDateTime(row.original.expires_at, "date")}</span>
      </div>
    ),
  },
  {
    id: "Invited",
    accessorKey: "created_at",
    header: ({ column }) => <DataTableColumnHeader column={column} title={i18n.t("invitations.columns.invited")} />,
    cell: ({ row }) => {
      const created = row.original.created_at
      const createdDate = formatDateTime(created, "dateNumeric")
      return (
        <div className="flex flex-col gap-1 px-3 py-1">
          <span className="text-sm font-medium">
            {formatRelative(new Date(created))}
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
    cell: ({ row }) => (
      <div className="px-3 py-1">
        <InviteActions invite={row.original} />
      </div>
    ),
    enableSorting: false,
    enableHiding: false,
  },
]
