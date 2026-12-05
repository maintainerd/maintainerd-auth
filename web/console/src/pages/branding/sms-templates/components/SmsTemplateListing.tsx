import { useMemo } from "react"
import { useLocation, useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import type { SortingState } from "@tanstack/react-table"
import { ResourceListing, type FilterGroup } from "@/components/data-table"
import { smsTemplateColumns } from "./SmsTemplateColumns"
import { useSmsTemplatesList } from "@/hooks/useSmsTemplates"

const DEFAULT_SORT: SortingState = [{ id: "created_at", desc: false }]
const SEARCH_FIELDS = ["name"]

export function SmsTemplateListing({ tableInCard }: { tableInCard?: boolean } = {}) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const location = useLocation()
  const from = `${location.pathname}${location.search}` || "/branding?tab=sms-templates"
  // Stable per language: the listing re-queries when its filter groups change identity.
  const filterGroups = useMemo<readonly FilterGroup[]>(() => [
    { key: "status", label: t("branding.smsTemplates.listing.statusFilter"), options: ["active", "inactive"] },
  ], [t])
  const navState = { from, backLabel: t("branding.smsTemplates.backToList") }

  return (
    <ResourceListing
      tableInCard={tableInCard}
      columns={smsTemplateColumns}
      defaultSort={DEFAULT_SORT}
      searchFields={SEARCH_FIELDS}
      searchPlaceholder={t("branding.smsTemplates.listing.searchPlaceholder")}
      useData={useSmsTemplatesList}
      filterGroups={filterGroups}
      onRowClick={(template) =>
        navigate(`/branding/sms-templates/${template.smsTemplateId}`, { state: navState })
      }
      emptyTitle={t("branding.smsTemplates.listing.emptyTitle")}
      emptyDescription={t("branding.smsTemplates.listing.emptyDescription")}
    />
  )
}
