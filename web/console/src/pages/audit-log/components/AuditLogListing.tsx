import { useMemo } from "react"
import { useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import type { SortingState } from "@tanstack/react-table"
import { ResourceListing, type FilterGroup } from "@/components/data-table"
import { useAuditLogList } from "@/hooks/useAuditLog"
import { auditLogColumns } from "./AuditLogColumns"

const DEFAULT_SORT: SortingState = [{ id: "created_at", desc: false }]
const SEARCH_FIELDS = ["resource_type", "action"]
const RESOURCE_TYPES = [
      "user",
      "client",
      "role",
      "policy",
      "tenant",
      "identity_provider",
      "registration_flow",
      "branding",
] as const
const OUTCOMES = ["success", "failure", "partial"] as const

export function AuditLogListing({ tableInCard }: { tableInCard?: boolean } = {}) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const filterGroups: readonly FilterGroup[] = useMemo(
    () => [
      { key: "resource_type", label: t("auditLog.list.filters.resource"), options: RESOURCE_TYPES },
      { key: "outcome", label: t("auditLog.list.filters.outcome"), options: OUTCOMES },
    ],
    [t],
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
