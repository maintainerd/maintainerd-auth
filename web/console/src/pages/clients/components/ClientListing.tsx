import { useNavigate } from "react-router-dom"
import { useCanAccess } from "@/hooks/useAccess"
import type { SortingState } from "@tanstack/react-table"
import { ResourceListing, type FilterGroup } from "@/components/data-table"
import { clientColumns } from "./ClientColumns"
import { useClientsList } from "@/hooks/useClients"

// Sort id is the API column (backend allow-list), not the display column id —
// "Created" would be rejected by the backend sanitizer and silently fall back.
const DEFAULT_SORT: SortingState = [{ id: "created_at", desc: false }]
const SEARCH_FIELDS = ["name", "display_name"]
const FILTER_GROUPS: readonly FilterGroup[] = [
  { key: "status", label: "Status", options: ["active", "inactive"] },
  { key: "client_type", label: "Client Type", options: ["traditional", "spa", "mobile", "m2m"] },
  { key: "is_system", label: "Type", options: ["system", "regular"] },
  { key: "registration", label: "Registration", options: ["self-registered", "operator"] },
]

export function ClientListing({ tableInCard }: { tableInCard?: boolean } = {}) {
  const navigate = useNavigate()
  const canAccess = useCanAccess()

  return (
    <ResourceListing
      tableInCard={tableInCard}
      columns={clientColumns}
      defaultSort={DEFAULT_SORT}
      searchFields={SEARCH_FIELDS}
      searchPlaceholder="Search clients by name or display name…"
      useData={useClientsList}
      filterGroups={FILTER_GROUPS}
      onRowClick={(client) => navigate(`/clients/${client.client_id}`)}
      onCreate={canAccess("/clients/create") ? () => navigate(`/clients/create`) : undefined}
      createLabel="New Client"
      emptyTitle="No clients yet"
      emptyDescription="Register your first client application, then connect the identity providers it can use for sign-in."
    />
  )
}
