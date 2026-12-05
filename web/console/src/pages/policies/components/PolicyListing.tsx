import { useMemo } from "react"
import { useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { useCanAccess } from "@/hooks/useAccess"
import type { SortingState } from "@tanstack/react-table"
import { ResourceListing, type FilterGroup } from "@/components/data-table"
import { policyColumns } from "./PolicyColumns"
import { usePoliciesList } from "@/hooks/usePolicies"

const DEFAULT_SORT: SortingState = [{ id: "created_at", desc: false }]
// Backend list filters the free-text search maps onto (ILIKE per field).
const SEARCH_FIELDS = ["name", "description", "version"]
const STATUS_OPTIONS = ["active", "inactive"]
const TYPE_OPTIONS = ["system", "regular"]

export function PolicyListing({ tableInCard }: { tableInCard?: boolean } = {}) {
  const { t } = useTranslation()
  const filterGroups = useMemo<readonly FilterGroup[]>(() => [
    { key: "status", label: t("policies.listing.filters.status"), options: STATUS_OPTIONS },
    { key: "is_system", label: t("policies.listing.filters.type"), options: TYPE_OPTIONS },
  ], [t])
  const navigate = useNavigate()
  const canAccess = useCanAccess()

  return (
    <ResourceListing
      tableInCard={tableInCard}
      columns={policyColumns}
      defaultSort={DEFAULT_SORT}
      searchFields={SEARCH_FIELDS}
      searchPlaceholder={t("policies.listing.searchPlaceholder")}
      useData={usePoliciesList}
      filterGroups={filterGroups}
      onRowClick={(policy) => navigate(`/policies/${policy.policy_id}`)}
      onCreate={canAccess("/policies/create") ? () => navigate(`/policies/create`) : undefined}
      createLabel={t("policies.listing.createLabel")}
      emptyTitle={t("policies.listing.emptyTitle")}
      emptyDescription={t("policies.listing.emptyDescription")}
    />
  )
}
