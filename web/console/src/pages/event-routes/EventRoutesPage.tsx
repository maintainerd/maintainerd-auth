import { useMemo } from "react"
import { useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { Info } from "lucide-react"
import type { SortingState } from "@tanstack/react-table"
import { Alert, AlertDescription } from "@maintainerd/maintainerd-ui"
import { PageHeader } from "@/components/layout"
import { ResourceListing, type FilterGroup } from "@/components/data-table"
import { useEventRoutesList } from "@/hooks/useEventRoutes"
import { useCan, useCanAccess } from "@/hooks/useAccess"
import { eventRouteColumns } from "./components/EventRouteColumns"
import { eventRoutesBackState } from "./eventRouteNavigation"

const DEFAULT_SORT: SortingState = [{ id: "created_at", desc: false }]
const SEARCH_FIELDS = ["event_type_key"]

function EventRouteListing() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const filterGroups: readonly FilterGroup[] = useMemo(
    () => [{ key: "status", label: t("eventRoutes.list.filters.status"), options: ["enabled", "disabled"] }],
    [t],
  )
  const canAccess = useCanAccess()
  const canEdit = useCan("event-route:update")

  return (
    <div className="flex flex-col gap-4">
      <Alert>
        <Info className="mt-0.5 size-4 shrink-0" />
        <AlertDescription>
          {t("eventRoutes.list.notice")}
        </AlertDescription>
      </Alert>
      <ResourceListing
        tableInCard
        columns={eventRouteColumns}
        defaultSort={DEFAULT_SORT}
        searchFields={SEARCH_FIELDS}
        searchPlaceholder={t("eventRoutes.list.searchPlaceholder")}
        useData={useEventRoutesList}
        filterGroups={filterGroups}
        onRowClick={
          canEdit
            ? (route) => navigate(`/event-routes/${route.uuid}/edit`, { state: eventRoutesBackState() })
            : undefined
        }
        onCreate={canAccess("/event-routes/create") ? () => navigate("/event-routes/create", { state: eventRoutesBackState() }) : undefined}
        createLabel={t("eventRoutes.list.createLabel")}
        emptyTitle={t("eventRoutes.list.emptyTitle")}
        emptyDescription={t("eventRoutes.list.emptyDescription")}
      />
    </div>
  )
}

export default function EventRoutesPage({ standalone = true }: { standalone?: boolean }) {
  const { t } = useTranslation()
  if (!standalone) return <EventRouteListing />

  return (
    <div className="mx-auto flex w-full max-w-6xl flex-col gap-4">
      <PageHeader
        title={t("eventRoutes.page.title")}
        description={t("eventRoutes.page.description")}
      />
      <EventRouteListing />
    </div>
  )
}
