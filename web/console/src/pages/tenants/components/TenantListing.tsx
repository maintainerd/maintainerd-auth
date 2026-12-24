import type { SortingState } from "@tanstack/react-table"
import { ResourceListing, type FilterGroup } from "@/components/data-table"
import { tenantColumns } from "./TenantColumns"
import { useTenants } from "@/hooks/useTenants"
import { useNavigate } from "react-router-dom"
import { useControlledMode } from "@/hooks/useSetup"
import { useCanAccess } from "@/hooks/useAccess"
import { useMemo } from "react"
import { useTranslation } from "react-i18next"

const DEFAULT_SORT: SortingState = [{ id: "created_at", desc: false }]
// One `search` term the server matches against the name and the display name.
const SEARCH_FIELDS = ["search"]
const STATUS_OPTIONS = ["pending", "active", "inactive", "suspended"] as const

export function TenantListing({ tableInCard }: { tableInCard?: boolean } = {}) {
  const navigate = useNavigate()
  const controlled = useControlledMode()
  const canAccess = useCanAccess()
  const { t } = useTranslation()
  const filterGroups = useMemo<readonly FilterGroup[]>(
    () => [{ key: "status", label: t("tenants.listing.statusFilter"), options: STATUS_OPTIONS }],
    [t],
  )

  return (
    <ResourceListing
      tableInCard={tableInCard}
      columns={tenantColumns}
      defaultSort={DEFAULT_SORT}
      searchFields={SEARCH_FIELDS}
      searchPlaceholder={t("tenants.listing.searchPlaceholder")}
      useData={useTenants}
      filterGroups={filterGroups}
      onRowClick={(tenant) => navigate(`/tenants/${tenant.tenant_id}`)}
      onCreate={controlled || !canAccess("/tenants/create") ? undefined : () => navigate(`/tenants/create`)}
      createLabel={t("tenants.listing.create")}
      emptyTitle={t("tenants.listing.emptyTitle")}
      emptyDescription={t("tenants.listing.emptyDescription")}
    />
  )
}
