import { useMemo } from "react"
import { useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { useCanAccess } from "@/hooks/useAccess"
import type { SortingState } from "@tanstack/react-table"
import { ResourceListing, type FilterGroup } from "@/components/data-table"
import { roleColumns } from "./RoleColumns"
import { useRoles } from "@/hooks/useRoles"

const DEFAULT_SORT: SortingState = [{ id: "name", desc: false }]
const SEARCH_FIELDS = ["search"]
const STATUS_OPTIONS = ["active", "inactive"]

export function RoleListing({ tableInCard }: { tableInCard?: boolean } = {}) {
  const { t } = useTranslation()
  const filterGroups = useMemo<readonly FilterGroup[]>(() => [
    { key: "status", label: t("roles.listing.filters.status"), options: STATUS_OPTIONS },
  ], [t])
  const navigate = useNavigate()
  const canAccess = useCanAccess()

  return (
    <ResourceListing
      tableInCard={tableInCard}
      columns={roleColumns}
      defaultSort={DEFAULT_SORT}
      searchFields={SEARCH_FIELDS}
      searchPlaceholder={t("roles.listing.searchPlaceholder")}
      useData={useRoles}
      filterGroups={filterGroups}
      onRowClick={(role) => navigate(`/roles/${role.role_id}`)}
      onCreate={canAccess("/roles/create") ? () => navigate(`/roles/create`) : undefined}
      createLabel={t("roles.listing.createLabel")}
      emptyTitle={t("roles.listing.emptyTitle")}
      emptyDescription={t("roles.listing.emptyDescription")}
    />
  )
}
