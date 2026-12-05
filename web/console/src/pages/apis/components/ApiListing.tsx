import { useMemo } from "react"
import { useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { useCanAccess } from "@/hooks/useAccess"
import type { SortingState } from "@tanstack/react-table"
import { ResourceListing, type FilterGroup } from "@/components/data-table"
import { apiColumns } from "./ApiColumns"
import { useApisList } from "@/hooks/useApis"

const DEFAULT_SORT: SortingState = [{ id: "created_at", desc: false }]
// Backend list filters the free-text search maps onto (ILIKE per field).
const SEARCH_FIELDS = ["name", "display_name", "identifier"]

export function ApiListing({ tableInCard }: { tableInCard?: boolean } = {}) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const canAccess = useCanAccess()
  const filterGroups = useMemo<readonly FilterGroup[]>(() => [
    { key: "status", label: t("apis.listing.filters.status"), options: ["active", "inactive"] },
    { key: "is_system", label: t("apis.listing.filters.type"), options: ["system", "regular"] },
  ], [t])

  return (
    <ResourceListing
      tableInCard={tableInCard}
      columns={apiColumns}
      defaultSort={DEFAULT_SORT}
      searchFields={SEARCH_FIELDS}
      searchPlaceholder={t("apis.listing.searchPlaceholder")}
      useData={useApisList}
      filterGroups={filterGroups}
      onRowClick={(api) => navigate(`/apis/${api.api_id}`)}
      onCreate={canAccess("/apis/create") ? () => navigate(`/apis/create`) : undefined}
      createLabel={t("apis.listing.createLabel")}
      emptyTitle={t("apis.listing.emptyTitle")}
      emptyDescription={t("apis.listing.emptyDescription")}
    />
  )
}
