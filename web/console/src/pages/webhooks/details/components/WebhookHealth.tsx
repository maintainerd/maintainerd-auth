import { useTranslation } from "react-i18next"
import { Button, Card, CardContent, cn } from "@maintainerd/maintainerd-ui"
import { useWebhookDeliveries } from "@/hooks/useWebhooks"
import { formatDateTime } from "@/lib/format"

/** How many of the last deliveries the strip shows. */
const SHOWN = 24

/** Whether what is sent also arrives: the first thing one opens a webhook for (UIX-384). */
export function WebhookHealth({ webhookId, onShowDeliveries }: { webhookId: string; onShowDeliveries: () => void }) {
  const { t } = useTranslation()
  const { data } = useWebhookDeliveries(webhookId)
  // The Deliveries tab says when they cannot be loaded; here is nothing to add.
  if (!data) return null

  const latest = [...data].sort((a, b) => b.created_at.localeCompare(a.created_at)).slice(0, SHOWN)
  const failed = latest.filter((delivery) => delivery.final_status !== "success")
  const arrived = latest.length - failed.length

  return (
    <Card>
      <CardContent className="flex flex-col gap-5 sm:flex-row sm:items-center sm:gap-10">
        <div className="min-w-0 flex-1">
          <h2 className="text-lg font-semibold leading-snug">
            {latest.length === 0
              ? t("webhooks.health.none")
              : failed.length === 0
                ? t("webhooks.health.allArrived", { count: latest.length })
                : t("webhooks.health.someArrived", { arrived, total: latest.length })}
          </h2>
          <p className="mt-0.5 text-sm text-muted-foreground">
            {latest.length === 0
              ? t("webhooks.health.noneDetail")
              : failed.length === 0
                ? t("webhooks.health.last", { date: formatDateTime(latest[0].created_at) })
                : failed[0].response_status
                  ? t("webhooks.health.failedWith", { count: failed.length, status: failed[0].response_status, date: formatDateTime(failed[0].created_at) })
                  : t("webhooks.health.failed", { count: failed.length, date: formatDateTime(failed[0].created_at) })}
          </p>
          {latest.length > 1 && (
            <>
              <div aria-hidden className="mt-4 flex h-8.5 gap-1">
                {[...latest].reverse().map((delivery) => (
                  <span
                    key={delivery.delivery_history_id}
                    className={cn("max-w-10 flex-1 rounded-[3px]", delivery.final_status === "success" ? "bg-success" : "bg-destructive")}
                  />
                ))}
              </div>
              <p aria-hidden className="mt-1.5 text-xs text-muted-foreground">{t("webhooks.health.oldestFirst")}</p>
            </>
          )}
        </div>
        {latest.length > 0 && (
          <Button variant="outline" size="sm" className="h-9 w-fit" onClick={onShowDeliveries}>{t("webhooks.health.see")}</Button>
        )}
      </CardContent>
    </Card>
  )
}
