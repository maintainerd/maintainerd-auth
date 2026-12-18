import { useMemo } from "react"
import { useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { useCanAccess } from "@/hooks/useAccess"
import type { SortingState } from "@tanstack/react-table"
import { ResourceListing, type FilterGroup } from "@/components/data-table"
import { useStatusLabel } from "@/components/badges"
import { userColumns } from "./UserColumns"
import { useUsersList } from "@/hooks/useUsers"

const DEFAULT_SORT: SortingState = [{ id: "created_at", desc: false }]
const SEARCH_FIELDS = ["search"]
const STATUS_OPTIONS = ["active", "inactive", "pending", "suspended"]
const SHOW_OPTIONS = ["deleted"]

export function UserListing({ tableInCard }: { tableInCard?: boolean } = {}) {
  const { t } = useTranslation()
  const statusLabel = useStatusLabel()
  const filterGroups = useMemo<readonly FilterGroup[]>(() => [
    { key: "status", label: t("users.listing.filters.status"), options: STATUS_OPTIONS, optionLabel: statusLabel },
    // A deleted account still holds data until erased, so it can be found here
    // and erasure requested from its row (UIX-021).
    { key: "show", label: t("users.listing.filters.show"), options: SHOW_OPTIONS },
  ], [t, statusLabel])
  const navigate = useNavigate()
  const canAccess = useCanAccess()

  return (
    <ResourceListing
      tableInCard={tableInCard}
      columns={userColumns}
      defaultSort={DEFAULT_SORT}
      searchFields={SEARCH_FIELDS}
      searchPlaceholder={t("users.listing.searchPlaceholder")}
      useData={useUsersList}
      filterGroups={filterGroups}
      // A deleted user has no details page; its row offers erasure only.
      onRowClick={(user) => { if (!user.deleted_at) navigate(`/users/${user.user_id}`) }}
      onCreate={canAccess("/users/create") ? () => navigate(`/users/create`) : undefined}
      createLabel={t("users.listing.createLabel")}
      emptyTitle={t("users.listing.emptyTitle")}
      emptyDescription={t("users.listing.emptyDescription")}
    />
  )
}
