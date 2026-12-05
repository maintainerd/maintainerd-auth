import { useMemo } from "react"
import { useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { useCanAccess } from "@/hooks/useAccess"
import type { SortingState } from "@tanstack/react-table"
import { ResourceListing, type FilterGroup } from "@/components/data-table"
import { clientColumns } from "./ClientColumns"
import { useClientsList } from "@/hooks/useClients"

// Sort id is the API column (backend allow-list), not the display column id —
// "Created" would be rejected by the backend sanitizer and silently fall back.
const DEFAULT_SORT: SortingState = [{ id: "created_at", desc: false }]
const SEARCH_FIELDS = ["name", "display_name"]

export function ClientListing({ tableInCard }: { tableInCard?: boolean } = {}) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const canAccess = useCanAccess()
  const filterGroups = useMemo<readonly FilterGroup[]>(() => [
    { key: "status", label: t("clients.listing.filters.status"), options: ["active", "inactive"] },
    { key: "client_type", label: t("clients.listing.filters.clientType"), options: ["traditional", "spa", "mobile", "m2m"] },
    { key: "is_system", label: t("clients.listing.filters.type"), options: ["system", "regular"] },
    { key: "registration", label: t("clients.listing.filters.registration"), options: ["self-registered", "operator"] },
  ], [t])

  return (
    <ResourceListing
      tableInCard={tableInCard}
      columns={clientColumns}
      defaultSort={DEFAULT_SORT}
      searchFields={SEARCH_FIELDS}
      searchPlaceholder={t("clients.listing.searchPlaceholder")}
      useData={useClientsList}
      filterGroups={filterGroups}
      onRowClick={(client) => navigate(`/clients/${client.client_id}`)}
      onCreate={canAccess("/clients/create") ? () => navigate(`/clients/create`) : undefined}
      createLabel={t("clients.listing.createLabel")}
      emptyTitle={t("clients.listing.emptyTitle")}
      emptyDescription={t("clients.listing.emptyDescription")}
    />
  )
}
