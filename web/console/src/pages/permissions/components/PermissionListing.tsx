import { useMemo, useState } from "react"
import { useSearchParams } from "react-router-dom"
import { useTranslation } from "react-i18next"
import type { SortingState } from "@tanstack/react-table"
import { ResourceListing, type FilterGroup } from "@/components/data-table"
import { permissionColumns } from "./PermissionColumns"
import { PermissionCreateDialog } from "./PermissionCreateDialog"
import { useCan } from "@/hooks/useAccess"
import { usePermissionsList } from "@/hooks/usePermissions"

const DEFAULT_SORT: SortingState = [{ id: "created_at", desc: true }]
const SEARCH_FIELDS = ["search"]
const STATUS_OPTIONS = ["active", "inactive"]
const TYPE_OPTIONS = ["system", "regular"]

/** The CreateMenu entry lands here with this flag rather than on a /create
 *  route, because creating a permission needs an API chosen in the dialog. */
const CREATE_PARAM = "create"

export function PermissionListing() {
  const { t } = useTranslation()
  const mayCreate = useCan("permission:create")
  const filterGroups = useMemo<readonly FilterGroup[]>(() => [
    { key: "status", label: t("permissions.listing.filters.status"), options: STATUS_OPTIONS },
    { key: "is_system", label: t("permissions.listing.filters.type"), options: TYPE_OPTIONS },
  ], [t])
  const [searchParams, setSearchParams] = useSearchParams()
  const [isCreateOpen, setIsCreateOpen] = useState(() => searchParams.get(CREATE_PARAM) === "1")

  const handleCreateOpenChange = (open: boolean) => {
    setIsCreateOpen(open)
    // Drop the flag once consumed, so a refresh or a back-navigation doesn't
    // reopen the dialog on top of the listing.
    if (!open && searchParams.get(CREATE_PARAM)) {
      const next = new URLSearchParams(searchParams)
      next.delete(CREATE_PARAM)
      setSearchParams(next, { replace: true })
    }
  }

  return (
    <>
      <ResourceListing
        tableInCard
        columns={permissionColumns}
        defaultSort={DEFAULT_SORT}
        searchFields={SEARCH_FIELDS}
        searchPlaceholder={t("permissions.listing.searchPlaceholder")}
        useData={usePermissionsList}
        filterGroups={filterGroups}
        emptyTitle={t("permissions.listing.emptyTitle")}
        emptyDescription={t("permissions.listing.emptyDescription")}
        onCreate={mayCreate ? () => handleCreateOpenChange(true) : undefined}
        createLabel={t("permissions.listing.createLabel")}
      />
      {/* No onRowClick: there is no /permissions/:id route, so every row was a
          one-way trip to the 404 page. */}
      <PermissionCreateDialog open={mayCreate && isCreateOpen} onOpenChange={handleCreateOpenChange} />
    </>
  )
}
