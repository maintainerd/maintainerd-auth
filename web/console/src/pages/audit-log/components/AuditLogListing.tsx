import { useMemo } from "react"
import { useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import type { SortingState } from "@tanstack/react-table"
import { ResourceListing, type FilterGroup } from "@/components/data-table"
import { useAuditLogList, useAuditLogResourceTypes } from "@/hooks/useAuditLog"
import { auditLogColumns } from "./AuditLogColumns"

// Newest first: what just happened is what a log is opened for.
const DEFAULT_SORT: SortingState = [{ id: "created_at", desc: true }]
// One `search` parameter: the server matches it against the action OR the resource type.
const SEARCH_FIELDS = ["search"]
const NO_OPTIONS: readonly string[] = []
const OUTCOMES = ["success", "failure", "partial"] as const

export function AuditLogListing({ tableInCard }: { tableInCard?: boolean } = {}) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  // The server lists the resource types the log holds, so the filter offers every
  // value the list can show (UIX-274).
  const { data: resourceTypes } = useAuditLogResourceTypes()
  const filterGroups: readonly FilterGroup[] = useMemo(
    () => [
      { key: "resource_type", label: t("auditLog.list.filters.resource"), options: resourceTypes ?? NO_OPTIONS },
      { key: "outcome", label: t("auditLog.list.filters.outcome"), options: OUTCOMES },
    ],
    [t, resourceTypes],
  )

  return (
    <ResourceListing
      tableInCard={tableInCard}
      columns={auditLogColumns}
      defaultSort={DEFAULT_SORT}
      searchFields={SEARCH_FIELDS}
      searchPlaceholder={t("auditLog.list.searchPlaceholder")}
      useData={useAuditLogList}
      filterGroups={filterGroups}
      emptyTitle={t("auditLog.list.emptyTitle")}
      emptyDescription={t("auditLog.list.emptyDescription")}
      onRowClick={(entry) => navigate(`/audit-log/${entry.uuid}`)}
    />
  )
}
