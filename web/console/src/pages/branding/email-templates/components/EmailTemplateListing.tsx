import { useMemo } from "react"
import { useLocation, useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import type { SortingState } from "@tanstack/react-table"
import { ResourceListing, type FilterGroup } from "@/components/data-table"
import { emailTemplateColumns } from "./EmailTemplateColumns"
import { useEmailTemplatesList } from "@/hooks/useEmailTemplates"

const DEFAULT_SORT: SortingState = [{ id: "created_at", desc: false }]
const SEARCH_FIELDS = ["name", "subject"]

export function EmailTemplateListing({ tableInCard }: { tableInCard?: boolean } = {}) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const location = useLocation()
  const from = `${location.pathname}${location.search}` || "/branding?tab=email-templates"
  // Stable per language: the listing re-queries when its filter groups change identity.
  const filterGroups = useMemo<readonly FilterGroup[]>(() => [
    { key: "status", label: t("branding.emailTemplates.listing.statusFilter"), options: ["active", "inactive"] },
  ], [t])
  const navState = { from, backLabel: t("branding.emailTemplates.backToList") }

  return (
    <ResourceListing
      tableInCard={tableInCard}
      columns={emailTemplateColumns}
      defaultSort={DEFAULT_SORT}
      searchFields={SEARCH_FIELDS}
      searchPlaceholder={t("branding.emailTemplates.listing.searchPlaceholder")}
      useData={useEmailTemplatesList}
      filterGroups={filterGroups}
      onRowClick={(template) =>
        navigate(`/branding/email-templates/${template.emailTemplateId}`, { state: navState })
      }
      emptyTitle={t("branding.emailTemplates.listing.emptyTitle")}
      emptyDescription={t("branding.emailTemplates.listing.emptyDescription")}
    />
  )
}
