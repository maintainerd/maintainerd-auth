import { useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { Edit, Eye, Trash2, Play, XCircle, type LucideIcon } from "lucide-react"
import { RowActions, type RowActionItem } from "@/components/data-table"
import { useDeleteApi, useUpdateApiStatus } from "@/hooks/useApis"
import { useCan } from "@/hooks/useAccess"
import { useToast } from "@/hooks/useToast"
import type { Api, ApiStatus } from "@/services/api/api/types"
import { useStatusLabel } from "@/components/badges"

interface ApiActionsProps {
  api: Api
}

interface StatusAction {
  status: ApiStatus
  labelKey: "apis.statusActions.activate.label" | "apis.statusActions.deactivate.label"
  descriptionKey: "apis.statusActions.activate.description" | "apis.statusActions.deactivate.description"
  icon: LucideIcon
}

const STATUS_ACTIONS: Record<ApiStatus, StatusAction> = {
  active: {
    status: "active",
    labelKey: "apis.statusActions.activate.label",
    descriptionKey: "apis.statusActions.activate.description",
    icon: Play,
  },
  inactive: {
    status: "inactive",
    labelKey: "apis.statusActions.deactivate.label",
    descriptionKey: "apis.statusActions.deactivate.description",
    icon: XCircle,
  },
}

export function ApiActions({ api }: ApiActionsProps) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { showSuccess, showError } = useToast()
  const statusLabel = useStatusLabel()
  const deleteApiMutation = useDeleteApi()
  const updateStatusMutation = useUpdateApiStatus()
  // Only what the caller's role can do is offered; the server refuses the rest (UIX-321).
  const mayUpdate = useCan("api:update")
  const mayDelete = useCan("api:delete")

  const changeStatus = async (status: ApiStatus) => {
    try {
      await updateStatusMutation.mutateAsync({
        apiId: api.api_id,
        data: { status },
      })
      showSuccess(t("apis.actions.statusUpdated", { status: statusLabel(status) }))
    } catch (error) {
      showError(error)
    }
  }

  // Availability mirrors the backend rules: system APIs cannot be edited,
  // change status, or be deleted.
  const statusActions = !mayUpdate || api.is_system
    ? []
    : Object.values(STATUS_ACTIONS)
        .filter((action) => action.status !== api.status)
        .map((action) => ({
          key: `status-${action.status}`,
          label: t(action.labelKey),
          icon: action.icon,
          // Deactivate takes the API out of use → destructive (red confirm).
          // Activate is restorative → default.
          destructive: action.status !== "active",
          onSelect: () => changeStatus(action.status),
          confirm: {
            title: t(action.labelKey),
            description: t(action.descriptionKey),
            confirmText: t(action.labelKey),
          },
        }) satisfies RowActionItem)

  const items: RowActionItem[] = [
    {
      key: "view",
      label: t("apis.actions.viewDetails"),
      icon: Eye,
      onSelect: () => navigate(`/apis/${api.api_id}`),
    },
    ...(mayUpdate && !api.is_system
      ? [
          {
            key: "edit",
            label: t("apis.actions.edit"),
            icon: Edit,
            onSelect: () => navigate(`/apis/${api.api_id}/edit`),
          } satisfies RowActionItem,
        ]
      : []),
    ...statusActions,
    ...(mayDelete && !api.is_system
      ? [
          {
            key: "delete",
            label: t("apis.actions.delete"),
            icon: Trash2,
            destructive: true,
            separatorBefore: true,
            onSelect: async () => {
              try {
                await deleteApiMutation.mutateAsync(api.api_id)
                showSuccess(t("apis.actions.deleted"))
              } catch (error) {
                showError(error)
              }
            },
            confirm: {
              title: t("apis.actions.delete"),
              description: t("apis.actions.deleteDescription"),
              destructive: true,
              itemName: api.name,
            },
          } satisfies RowActionItem,
        ]
      : []),
  ]

  return <RowActions items={items} />
}
