import { useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { Eye, Edit, Trash2, Play, Pause } from "lucide-react"
import { RowActions, type RowActionItem } from "@/components/data-table"
import { useUpdateClientStatus, useDeleteClient } from "@/hooks/useClients"
import { useCan } from "@/hooks/useAccess"
import { useToast } from "@/hooks/useToast"
import type { Client, ClientStatus } from "@/services/api/clients/types"
import { useStatusLabel } from "@/components/badges"

interface ClientActionsProps {
  client: Client
}

export function ClientActions({ client }: ClientActionsProps) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { showSuccess, showError } = useToast()
  const statusLabel = useStatusLabel()
  const updateStatusMutation = useUpdateClientStatus()
  const deleteClientMutation = useDeleteClient()
  // Only what the caller's role can do is offered; the server refuses the rest (UIX-233).
  const mayUpdate = useCan("client:update")
  const mayDelete = useCan("client:delete")

  const changeStatus = async (status: ClientStatus) => {
    try {
      await updateStatusMutation.mutateAsync({
        clientId: client.client_id,
        data: { status }
      })
      showSuccess(t("clients.actions.statusUpdated", { status: statusLabel(status) }))
    } catch (error) {
      showError(error)
    }
  }

  // Availability mirrors the backend rules: system clients can't change status or
  // be deleted; the default client also can't be deactivated or deleted.
  const isActive = client.status === "active"
  const canActivate = mayUpdate && !client.is_system && !isActive
  const canDeactivate = mayUpdate && !client.is_system && isActive && !client.is_default
  const canDelete = mayDelete && !client.is_system && !client.is_default

  const items: RowActionItem[] = [
    {
      key: "view",
      label: t("clients.actions.viewDetails"),
      icon: Eye,
      onSelect: () => navigate(`/clients/${client.client_id}`),
    },
    ...(mayUpdate
      ? [
          {
            key: "edit",
            label: t("clients.actions.edit"),
            icon: Edit,
            onSelect: () => navigate(`/clients/${client.client_id}/edit`),
          } satisfies RowActionItem,
        ]
      : []),
    ...(canActivate
      ? [
          {
            key: "activate",
            label: t("clients.actions.activate.label"),
            icon: Play,
            onSelect: () => changeStatus("active"),
            confirm: {
              title: t("clients.actions.activate.label"),
              description: t("clients.actions.activate.description"),
              confirmText: t("clients.actions.activate.confirm"),
            },
          } satisfies RowActionItem,
        ]
      : []),
    ...(canDeactivate
      ? [
          {
            key: "deactivate",
            label: t("clients.actions.deactivate.label"),
            icon: Pause,
            destructive: true,
            onSelect: () => changeStatus("inactive"),
            confirm: {
              title: t("clients.actions.deactivate.label"),
              description: t("clients.actions.deactivate.description"),
              confirmText: t("clients.actions.deactivate.confirm"),
            },
          } satisfies RowActionItem,
        ]
      : []),
    ...(canDelete
      ? [
          {
            key: "delete",
            label: t("clients.actions.delete.label"),
            icon: Trash2,
            destructive: true,
            separatorBefore: true,
            onSelect: async () => {
              try {
                await deleteClientMutation.mutateAsync(client.client_id)
                showSuccess(t("clients.actions.delete.success"))
              } catch (error) {
                showError(error)
              }
            },
            confirm: {
              title: t("clients.actions.delete.label"),
              description: t("clients.actions.delete.description"),
              destructive: true,
              itemName: client.name,
            },
          } satisfies RowActionItem,
        ]
      : []),
  ]

  return <RowActions items={items} />
}
