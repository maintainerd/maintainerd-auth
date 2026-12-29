import type { ReactNode } from "react"
import { useTranslation } from "react-i18next"
import { InformationCard } from "@/components/card/InformationCard"
import { CopyableCode } from "@/components/inputs"
import type { Webhook } from "@/services/api/webhooks/types"

/** Where the events go, and what happens when nobody answers. */
export function WebhookInformation({ webhook }: { webhook: Webhook }) {
  const { t } = useTranslation()
  const rows: [string, ReactNode][] = [
    [
      t("webhooks.information.endpoint.eventSubscription"),
      webhook.subscribe_all ? t("webhooks.information.endpoint.allEventTypes") : t("webhooks.information.endpoint.selectedEventTypes"),
    ],
    [t("webhooks.information.delivery.maxRetries"), t("webhooks.information.delivery.retries", { count: webhook.max_retries })],
    [t("webhooks.information.delivery.requestTimeout"), t("webhooks.information.delivery.seconds", { count: webhook.timeout_seconds })],
    [t("webhooks.information.signature.title"), t("webhooks.information.signature.body")],
  ]
  return (
    <InformationCard title={t("webhooks.information.endpoint.title")}>
      <p className="mb-2 text-sm font-medium">{t("webhooks.information.endpoint.payloadUrl")}</p>
      <CopyableCode variant="block" value={webhook.url} label={t("webhooks.information.endpoint.payloadUrl")} />
      <dl className="mt-5 divide-y rounded-lg border">
        {rows.map(([label, value]) => (
          <div key={label} className="flex flex-col gap-0.5 px-4 py-3.5 text-sm sm:flex-row sm:gap-4">
            <dt className="shrink-0 text-muted-foreground sm:w-52">{label}</dt>
            <dd className="min-w-0 font-medium">{value}</dd>
          </div>
        ))}
      </dl>
    </InformationCard>
  )
}
