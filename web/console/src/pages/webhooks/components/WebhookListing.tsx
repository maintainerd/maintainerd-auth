import { useMemo } from "react"
import { useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { useCanAccess } from "@/hooks/useAccess"
import type { SortingState } from "@tanstack/react-table"
import { ResourceListing, type FilterGroup } from "@/components/data-table"
import { webhookColumns } from "./WebhookColumns"
import { useWebhooksList } from "@/hooks/useWebhooks"
import { webhooksBackState } from "../webhookNavigation"

const DEFAULT_SORT: SortingState = [{ id: "created_at", desc: false }]
const SEARCH_FIELDS = ["url"]

export function WebhookListing({ tableInCard }: { tableInCard?: boolean } = {}) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const filterGroups: readonly FilterGroup[] = useMemo(
    () => [{ key: "status", label: t("webhooks.list.filters.status"), options: ["active", "inactive", "quarantined"] }],
    [t],
  )
  const canAccess = useCanAccess()

  return (
    <ResourceListing
      tableInCard={tableInCard}
      columns={webhookColumns}
      defaultSort={DEFAULT_SORT}
      searchFields={SEARCH_FIELDS}
      searchPlaceholder={t("webhooks.list.searchPlaceholder")}
      useData={useWebhooksList}
      filterGroups={filterGroups}
      onRowClick={(webhook) =>
        navigate(`/webhooks/${webhook.webhook_endpoint_id}`, { state: webhooksBackState() })
      }
      onCreate={canAccess("/webhooks/create") ? () => navigate(`/webhooks/create`, { state: webhooksBackState() }) : undefined}
      createLabel={t("webhooks.list.createLabel")}
      emptyTitle={t("webhooks.list.emptyTitle")}
      emptyDescription={t("webhooks.list.emptyDescription")}
    />
  )
}
