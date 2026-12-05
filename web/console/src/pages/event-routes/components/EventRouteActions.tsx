import { useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { Edit, Pause, Play, Trash2 } from "lucide-react"
import { RowActions, type RowActionItem } from "@/components/data-table"
import { useDeleteEventRoute, useUpdateEventRoute } from "@/hooks/useEventRoutes"
import { useCan } from "@/hooks/useAccess"
import { useToast } from "@/hooks/useToast"
import type { EventRoute } from "@/services/api/event-routes/types"
import { eventRoutesBackState } from "../eventRouteNavigation"

export function EventRouteActions({ route }: { route: EventRoute }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { showSuccess, showError } = useToast()
  const updateMutation = useUpdateEventRoute()
  const deleteMutation = useDeleteEventRoute()
  const canUpdate = useCan("event-route:update")
  const canDelete = useCan("event-route:delete")

  const setEnabled = async (enabled: boolean) => {
    try {
      await updateMutation.mutateAsync({ uuid: route.uuid, data: { enabled } })
      showSuccess(enabled ? t("eventRoutes.actions.toast.enabled") : t("eventRoutes.actions.toast.disabled"))
    } catch (error) {
      showError(error)
    }
  }

  const items: RowActionItem[] = []
  if (canUpdate) {
    items.push(
      {
        key: "edit",
        label: t("eventRoutes.actions.edit"),
        icon: Edit,
        onSelect: () => navigate(`/event-routes/${route.uuid}/edit`, { state: eventRoutesBackState() }),
      },
      route.enabled
        ? {
            key: "disable",
            label: t("eventRoutes.actions.disable"),
            icon: Pause,
            destructive: true,
            onSelect: () => setEnabled(false),
            confirm: {
              title: t("eventRoutes.actions.disable"),
              description: t("eventRoutes.actions.disableConfirm.description", { key: route.event_type_key, channel: route.channel }),
              confirmText: t("eventRoutes.actions.disableConfirm.confirm"),
            },
          }
        : { key: "enable", label: t("eventRoutes.actions.enable"), icon: Play, onSelect: () => setEnabled(true) },
    )
  }
  if (canDelete) {
    items.push({
      key: "delete",
      label: t("eventRoutes.actions.delete"),
      icon: Trash2,
      destructive: true,
      separatorBefore: items.length > 0,
      onSelect: async () => {
        try {
          await deleteMutation.mutateAsync(route.uuid)
          showSuccess(t("eventRoutes.actions.toast.deleted"))
        } catch (error) {
          showError(error)
        }
      },
      confirm: {
        title: t("eventRoutes.actions.delete"),
        description: t("eventRoutes.actions.deleteConfirm.description"),
        destructive: true,
        itemName: route.event_type_key,
      },
    })
  }

  return items.length > 0 ? <RowActions items={items} /> : null
}
