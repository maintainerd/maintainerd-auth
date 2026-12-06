import { Activity, RefreshCw, ShieldCheck, Timer } from "lucide-react"
import { useTranslation } from "react-i18next"
import { InformationCard } from "@/components/card/InformationCard"
import { Badge } from "@maintainerd/maintainerd-ui"
import type { Webhook } from "@/services/api/webhooks/types"

interface WebhookInformationProps {
  webhook: Webhook
}

/** A small key/value row used inside the information card. */
function InfoRow({ label, value }: { label: string; value: React.ReactNode }) {
  return (
    <div className="flex flex-col gap-1 sm:flex-row sm:items-baseline sm:gap-4">
      <dt className="w-44 shrink-0 text-xs font-medium uppercase tracking-wide text-muted-foreground">
        {label}
      </dt>
      <dd className="min-w-0 text-sm">{value}</dd>
    </div>
  )
}

export function WebhookInformation({ webhook }: WebhookInformationProps) {
  const { t } = useTranslation()
  return (
    <div className="grid gap-4 lg:grid-cols-[minmax(0,1fr)_minmax(20rem,24rem)]">
      <InformationCard
        title={t("webhooks.information.endpoint.title")}
        icon={Activity}
        description={t("webhooks.information.endpoint.description")}
      >
        <dl className="space-y-4">
          <InfoRow
            label={t("webhooks.information.endpoint.payloadUrl")}
            value={<span className="break-all font-mono">{webhook.url}</span>}
          />
          <InfoRow
            label={t("webhooks.information.endpoint.eventSubscription")}
            value={
              <Badge variant="secondary" className="font-normal">
                {webhook.subscribe_all ? t("webhooks.information.endpoint.allEventTypes") : t("webhooks.information.endpoint.selectedEventTypes")}
              </Badge>
            }
          />
          <InfoRow
            label={t("webhooks.information.endpoint.descriptionLabel")}
            value={webhook.description || <span className="text-muted-foreground">{t("webhooks.information.endpoint.noDescription")}</span>}
          />
        </dl>
      </InformationCard>

      <div className="space-y-4">
        <InformationCard
          title={t("webhooks.information.delivery.title")}
          icon={Timer}
          description={t("webhooks.information.delivery.description")}
        >
          <dl className="space-y-4">
            <InfoRow
              label={t("webhooks.information.delivery.maxRetries")}
              value={
                <span className="inline-flex items-center gap-2">
                  <RefreshCw className="size-3.5 text-muted-foreground" />
                  {t("webhooks.information.delivery.attempts", { count: webhook.max_retries })}
                </span>
              }
            />
            <InfoRow label={t("webhooks.information.delivery.requestTimeout")} value={t("webhooks.information.delivery.seconds", { count: webhook.timeout_seconds })} />
          </dl>
        </InformationCard>

        <InformationCard
          title={t("webhooks.information.signature.title")}
          icon={ShieldCheck}
          description={t("webhooks.information.signature.description")}
        >
          <p className="text-sm text-muted-foreground">
            {t("webhooks.information.signature.body")}
          </p>
        </InformationCard>
      </div>
    </div>
  )
}
