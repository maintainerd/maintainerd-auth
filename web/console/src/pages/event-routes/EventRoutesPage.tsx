import { useNavigate } from "react-router-dom"
import { Info } from "lucide-react"
import type { SortingState } from "@tanstack/react-table"
import { Alert, AlertDescription } from "@/components/ui/alert"
import { PageHeader } from "@/components/layout"
import { ResourceListing, type FilterGroup } from "@/components/data-table"
import { useEventRoutesList } from "@/hooks/useEventRoutes"
import { useCan, useCanAccess } from "@/hooks/useAccess"
import { eventRouteColumns } from "./components/EventRouteColumns"
import { EVENT_ROUTES_BACK_STATE } from "./eventRouteNavigation"

const DEFAULT_SORT: SortingState = [{ id: "created_at", desc: false }]
const SEARCH_FIELDS = ["event_type_key"]
const FILTER_GROUPS: readonly FilterGroup[] = [
  { key: "status", label: "Status", options: ["enabled", "disabled"] },
]

function EventRouteListing() {
  const navigate = useNavigate()
  const canAccess = useCanAccess()
  const canEdit = useCan("event-route:update")

  return (
    <div className="flex flex-col gap-4">
      <Alert>
        <Info className="mt-0.5 size-4 shrink-0" />
        <AlertDescription>
          Each route publishes one event type to the RabbitMQ message broker whenever it occurs.
        </AlertDescription>
      </Alert>
      <ResourceListing
        tableInCard
        columns={eventRouteColumns}
        defaultSort={DEFAULT_SORT}
        searchFields={SEARCH_FIELDS}
        searchPlaceholder="Search routes by event key…"
        useData={useEventRoutesList}
        filterGroups={FILTER_GROUPS}
        onRowClick={
          canEdit
            ? (route) => navigate(`/event-routes/${route.uuid}/edit`, { state: EVENT_ROUTES_BACK_STATE })
            : undefined
        }
        onCreate={canAccess("/event-routes/create") ? () => navigate("/event-routes/create", { state: EVENT_ROUTES_BACK_STATE }) : undefined}
        createLabel="New Route"
        emptyTitle="No event routes yet"
        emptyDescription="Create a route to publish an event type to the message broker."
      />
    </div>
  )
}

export default function EventRoutesPage({ standalone = true }: { standalone?: boolean }) {
  if (!standalone) return <EventRouteListing />

  return (
    <div className="mx-auto flex w-full max-w-6xl flex-col gap-4">
      <PageHeader
        title="Event Routes"
        description="Configure which integration events are published to the RabbitMQ message broker."
      />
      <EventRouteListing />
    </div>
  )
}
