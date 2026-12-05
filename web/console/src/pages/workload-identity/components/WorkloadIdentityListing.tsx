import { useNavigate } from "react-router-dom"
import { useCanAccess } from "@/hooks/useAccess"
import type { SortingState } from "@tanstack/react-table"
import { ResourceListing, type FilterGroup } from "@/components/data-table"
import { workloadIdentityColumns } from "./WorkloadIdentityColumns"
import { useWorkloadIdentitiesList } from "@/hooks/useWorkloadIdentity"
import { useMemo } from "react"
import { useTranslation } from "react-i18next"

// Sort id is the API column (backend allow-list), not the display column id —
// "Created" would be rejected by the backend sanitizer and silently fall back.
const DEFAULT_SORT: SortingState = [{ id: "created_at", desc: true }]

const SEARCH_FIELDS = ["name"]
// Human option values, matching the is_system ("system"/"regular") convention in
// the other listings — the chips read as words, not booleans.
const STATUS_OPTIONS = ["active", "inactive"] as const

export function WorkloadIdentityListing({ tableInCard }: { tableInCard?: boolean } = {}) {
  const navigate = useNavigate()
  const canAccess = useCanAccess()
  const { t } = useTranslation()
  const filterGroups = useMemo<readonly FilterGroup[]>(
    () => [{ key: "is_active", label: t("workloadIdentity.listing.statusFilter"), options: STATUS_OPTIONS }],
    [t],
  )

  return (
    <ResourceListing
      tableInCard={tableInCard}
      columns={workloadIdentityColumns}
      defaultSort={DEFAULT_SORT}
      searchFields={SEARCH_FIELDS}
      searchPlaceholder={t("workloadIdentity.listing.searchPlaceholder")}
      useData={useWorkloadIdentitiesList}
      filterGroups={filterGroups}
      onRowClick={(federation) =>
        navigate(`/workload-identity/${federation.workload_identity_federation_id}`)
      }
      onCreate={canAccess("/workload-identity/create") ? () => navigate(`/workload-identity/create`) : undefined}
      createLabel={t("workloadIdentity.listing.create")}
      emptyTitle={t("workloadIdentity.listing.emptyTitle")}
      emptyDescription={t("workloadIdentity.listing.emptyDescription")}
    />
  )
}
