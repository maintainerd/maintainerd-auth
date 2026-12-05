import { useNavigate } from "react-router-dom"
import { useCanAccess } from "@/hooks/useAccess"
import type { SortingState } from "@tanstack/react-table"
import { ResourceListing, type FilterGroup } from "@/components/data-table"
import { registrationFlowColumns } from "./RegistrationFlowColumns"
import { useRegistrationFlowsList } from "@/hooks/useRegistrationFlows"
import { useMemo } from "react"
import { useTranslation } from "react-i18next"

// `created_at` is the backend column name. A display label like "Created" is not
// in the backend's sort allow-list (SanitizeOrder), so it was silently discarded
// and the server fell back to its own default ordering.
const DEFAULT_SORT: SortingState = [{ id: "created_at", desc: true }]
// The backend exposes one free-text `search` filter spanning name + identifier,
// so a single field covers both — matching identity-providers and roles.
const SEARCH_FIELDS = ["search"]
const STATUS_OPTIONS = ["active", "inactive"] as const
const TYPE_OPTIONS = ["system", "regular"] as const

export function RegistrationFlowListing({ tableInCard }: { tableInCard?: boolean } = {}) {
  const navigate = useNavigate()
  const canAccess = useCanAccess()
  const { t } = useTranslation()
  const filterGroups = useMemo<readonly FilterGroup[]>(
    () => [
      { key: "status", label: t("registrationFlows.listing.statusFilter"), options: STATUS_OPTIONS },
      { key: "is_system", label: t("registrationFlows.listing.typeFilter"), options: TYPE_OPTIONS },
    ],
    [t],
  )

  return (
    <ResourceListing
      tableInCard={tableInCard}
      columns={registrationFlowColumns}
      defaultSort={DEFAULT_SORT}
      searchFields={SEARCH_FIELDS}
      searchPlaceholder={t("registrationFlows.listing.searchPlaceholder")}
      useData={useRegistrationFlowsList}
      filterGroups={filterGroups}
      onRowClick={(flow) => navigate(`/registration-flows/${flow.registration_flow_id}`)}
      onCreate={canAccess("/registration-flows/create") ? () => navigate(`/registration-flows/create`) : undefined}
      createLabel={t("registrationFlows.listing.create")}
      emptyTitle={t("registrationFlows.listing.emptyTitle")}
      emptyDescription={t("registrationFlows.listing.emptyDescription")}
    />
  )
}
