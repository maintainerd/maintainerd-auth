import { useNavigate } from "react-router-dom"
import { Archive, Edit, Eye, Pause, Play, Trash2, XCircle, type LucideIcon } from "lucide-react"
import { RowActions, type RowActionItem } from "@/components/data-table"
import { useDeleteService, useUpdateServiceStatus } from "@/hooks/useServices"
import { useCan } from "@/hooks/useAccess"
import { useToast } from "@/hooks/useToast"
import type { Service, ServiceStatus } from "@/services/api/services/types"
import { useTranslation } from "react-i18next"
import { useStatusLabel } from "@/components/badges"

interface ServiceActionsProps {
  service: Service
}

interface StatusAction {
  status: ServiceStatus
  labelKey: `services.actions.status.${ServiceStatus}.label`
  titleKey: `services.actions.status.${ServiceStatus}.title`
  descriptionKey: `services.actions.status.${ServiceStatus}.description`
  icon: LucideIcon
}

const STATUS_ACTIONS: Record<ServiceStatus, StatusAction> = {
  active: {
    status: "active",
    labelKey: "services.actions.status.active.label",
    titleKey: "services.actions.status.active.title",
    descriptionKey: "services.actions.status.active.description",
    icon: Play,
  },
  maintenance: {
    status: "maintenance",
    labelKey: "services.actions.status.maintenance.label",
    titleKey: "services.actions.status.maintenance.title",
    descriptionKey: "services.actions.status.maintenance.description",
    icon: Pause,
  },
  deprecated: {
    status: "deprecated",
    labelKey: "services.actions.status.deprecated.label",
    titleKey: "services.actions.status.deprecated.title",
    descriptionKey: "services.actions.status.deprecated.description",
    icon: Archive,
  },
  inactive: {
    status: "inactive",
    labelKey: "services.actions.status.inactive.label",
    titleKey: "services.actions.status.inactive.title",
    descriptionKey: "services.actions.status.inactive.description",
    icon: XCircle,
  },
}

export function ServiceActions({ service }: ServiceActionsProps) {
  const navigate = useNavigate()
  const { t } = useTranslation()
  const { showSuccess, showError } = useToast()
  const statusLabel = useStatusLabel()
  const deleteServiceMutation = useDeleteService()
  const updateStatusMutation = useUpdateServiceStatus()
  // Only what the caller's role can do is offered; the server refuses the rest (UIX-321).
  const mayUpdate = useCan("service:update")
  const mayDelete = useCan("service:delete")

  const changeStatus = async (status: ServiceStatus) => {
    try {
      await updateStatusMutation.mutateAsync({
        serviceId: service.service_id,
        data: { status },
      })
      showSuccess(t("services.actions.statusUpdated", { status: statusLabel(status) }))
    } catch (error) {
      showError(error)
    }
  }

  // Availability mirrors the backend rules: system services cannot be edited,
  // change status, or be deleted.
  const statusActions = !mayUpdate || service.is_system
    ? []
    : Object.values(STATUS_ACTIONS)
        .filter((action) => action.status !== service.status)
        .map((action) => ({
          key: `status-${action.status}`,
          label: t(action.labelKey),
          icon: action.icon,
          // Everything except Activate takes the service (partly) out of use →
          // destructive (red confirm). Activate is restorative → default.
          destructive: action.status !== "active",
          onSelect: () => changeStatus(action.status),
          confirm: {
            title: t(action.titleKey),
            description: t(action.descriptionKey),
            confirmText: t(action.labelKey),
          },
        }) satisfies RowActionItem)

  const items: RowActionItem[] = [
    {
      key: "view",
      label: t("services.actions.view"),
      icon: Eye,
      onSelect: () => navigate(`/services/${service.service_id}`),
    },
    ...(mayUpdate && !service.is_system
      ? [
          {
            key: "edit",
            label: t("services.actions.edit"),
            icon: Edit,
            onSelect: () => navigate(`/services/${service.service_id}/edit`),
          } satisfies RowActionItem,
        ]
      : []),
    ...statusActions,
    ...(mayDelete && !service.is_system
      ? [
          {
            key: "delete",
            label: t("services.actions.delete"),
            icon: Trash2,
            destructive: true,
            separatorBefore: true,
            onSelect: async () => {
              try {
                await deleteServiceMutation.mutateAsync(service.service_id)
                showSuccess(t("services.actions.deleted"))
              } catch (error) {
                showError(error)
              }
            },
            confirm: {
              title: t("services.actions.delete"),
              description: t("services.actions.deleteDescription"),
              destructive: true,
              itemName: service.name,
            },
          } satisfies RowActionItem,
        ]
      : []),
  ]

  return <RowActions items={items} />
}
