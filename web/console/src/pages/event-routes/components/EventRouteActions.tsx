import { useNavigate } from "react-router-dom"
import { Edit, Pause, Play, Trash2 } from "lucide-react"
import { RowActions, type RowActionItem } from "@/components/data-table"
import { useDeleteEventRoute, useUpdateEventRoute } from "@/hooks/useEventRoutes"
import { useCan } from "@/hooks/useAccess"
import { useToast } from "@/hooks/useToast"
import type { EventRoute } from "@/services/api/event-routes/types"
import { EVENT_ROUTES_BACK_STATE } from "../eventRouteNavigation"

export function EventRouteActions({ route }: { route: EventRoute }) {
  const navigate = useNavigate()
  const { showSuccess, showError } = useToast()
  const updateMutation = useUpdateEventRoute()
  const deleteMutation = useDeleteEventRoute()
  const canUpdate = useCan("event-route:update")
  const canDelete = useCan("event-route:delete")

  const setEnabled = async (enabled: boolean) => {
    try {
      await updateMutation.mutateAsync({ uuid: route.uuid, data: { enabled } })
      showSuccess(`Route ${enabled ? "enabled" : "disabled"}`)
    } catch (error) {
      showError(error)
    }
  }

  const items: RowActionItem[] = []
  if (canUpdate) {
    items.push(
      {
        key: "edit",
        label: "Edit Route",
        icon: Edit,
        onSelect: () => navigate(`/event-routes/${route.uuid}/edit`, { state: EVENT_ROUTES_BACK_STATE }),
      },
      route.enabled
        ? {
            key: "disable",
            label: "Disable Route",
            icon: Pause,
            destructive: true,
            onSelect: () => setEnabled(false),
            confirm: {
              title: "Disable Route",
              description: `${route.event_type_key} events will stop being published to ${route.channel} until the route is enabled again.`,
              confirmText: "Disable",
            },
          }
        : { key: "enable", label: "Enable Route", icon: Play, onSelect: () => setEnabled(true) },
    )
  }
  if (canDelete) {
    items.push({
      key: "delete",
      label: "Delete Route",
      icon: Trash2,
      destructive: true,
      separatorBefore: items.length > 0,
      onSelect: async () => {
        try {
          await deleteMutation.mutateAsync(route.uuid)
          showSuccess("Route deleted")
        } catch (error) {
          showError(error)
        }
      },
      confirm: {
        title: "Delete Route",
        description: "This removes the route. Its events stop being published until a new route is created.",
        destructive: true,
        itemName: route.event_type_key,
      },
    })
  }

  return items.length > 0 ? <RowActions items={items} /> : null
}
