import { useNavigate } from "react-router-dom"
import { useCanAccess } from "@/hooks/useAccess"
import type { SortingState } from "@tanstack/react-table"
import { ResourceListing, type FilterGroup } from "@/components/data-table"
import { serviceColumns } from "./ServiceColumns"
import { useServicesList } from "@/hooks/useServices"
import { useMemo } from "react"
import { useTranslation } from "react-i18next"

const DEFAULT_SORT: SortingState = [{ id: "created_at", desc: false }]
// Backend list filters the free-text search maps onto (ILIKE per field).
const SEARCH_FIELDS = ["name", "display_name", "description", "version"]
const STATUS_OPTIONS = ["active", "maintenance", "deprecated", "inactive"] as const
const TYPE_OPTIONS = ["system", "regular"] as const

export function ServiceListing({ tableInCard }: { tableInCard?: boolean } = {}) {
  const navigate = useNavigate()
  const canAccess = useCanAccess()
  const { t } = useTranslation()
  const filterGroups = useMemo<readonly FilterGroup[]>(
    () => [
      { key: "status", label: t("services.listing.statusFilter"), options: STATUS_OPTIONS },
      { key: "is_system", label: t("services.listing.typeFilter"), options: TYPE_OPTIONS },
    ],
    [t],
  )

  return (
    <ResourceListing
      tableInCard={tableInCard}
      columns={serviceColumns}
      defaultSort={DEFAULT_SORT}
      searchFields={SEARCH_FIELDS}
      searchPlaceholder={t("services.listing.searchPlaceholder")}
      useData={useServicesList}
      filterGroups={filterGroups}
      onRowClick={(service) => navigate(`/services/${service.service_id}`)}
      onCreate={canAccess("/services/create") ? () => navigate(`/services/create`) : undefined}
      createLabel={t("services.listing.create")}
      emptyTitle={t("services.listing.emptyTitle")}
      emptyDescription={t("services.listing.emptyDescription")}
    />
  )
}
