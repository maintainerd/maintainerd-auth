import { useState } from "react"
import { useTranslation } from "react-i18next"
import { CheckCircle2, Clock3, RefreshCw, RotateCcw, TriangleAlert } from "lucide-react"
import { Badge, Button, ListSkeleton } from "@maintainerd/maintainerd-ui"
import { InformationCard } from "@/components/card"
import { EmptyState } from "@/components/details"
import { useCan } from "@/hooks/useAccess"
import { useToast } from "@/hooks/useToast"
import { formatDateTime } from "@/lib/format"
import type { DeliveryHistoryItem } from "@/services/api/webhooks"
import { useReplayWebhookDelivery, useWebhookDeliveries } from "@/hooks/useWebhooks"

interface Props {
  webhookId: string
}

function deliveryStatusVariant(
  status: DeliveryHistoryItem["final_status"],
): "default" | "destructive" | "secondary" {
  if (status === "success") return "default"
  if (status === "dead_letter") return "destructive"
  return "secondary"
}

function deliveryStatusLabel(d: DeliveryHistoryItem) {
  if (d.final_status === "success") return "webhooks.deliveries.delivered"
  if (d.final_status === "dead_letter") return "webhooks.deliveries.deadLettered"
  return d.attempt_count > 0 ? "webhooks.deliveries.retrying" : "webhooks.deliveries.waiting"
}

const formatDeliveredAt = (value: string) => formatDateTime(value, "dateTimeSeconds")

function DeliveryStatusIcon({ status }: { status: DeliveryHistoryItem["final_status"] }) {
  if (status === "success") return <CheckCircle2 className="size-4" />
  if (status === "dead_letter") return <TriangleAlert className="size-4" />
  return <Clock3 className="size-4" />
}

export function WebhookDeliveries({ webhookId }: Props) {
  const { t } = useTranslation()
  const mayUpdate = useCan("webhook-endpoint:update")
  const { showSuccess, showError } = useToast()
  const [replayingId, setReplayingId] = useState<string | null>(null)

  const { data, isLoading, isError, refetch } = useWebhookDeliveries(webhookId)
  const replayMut = useReplayWebhookDelivery(webhookId)

  const replay = async (deliveryId: string, eventId: string) => {
    setReplayingId(deliveryId)
    try {
      await replayMut.mutateAsync(eventId)
      showSuccess(t("webhooks.deliveries.toast.replayInitiated"))
    } catch (e) {
      showError(e, t("webhooks.deliveries.toast.replayFailed"))
    } finally {
      setReplayingId(null)
    }
  }

  const deliveries = Array.isArray(data) ? data : []

  return (
    <InformationCard
      title={t("webhooks.deliveries.title")}
      description={t("webhooks.deliveries.description")}
      icon={RefreshCw}
      action={
        <Button variant="outline" size="sm" className="h-9 gap-2" onClick={() => refetch()}>
          <RefreshCw className="h-3 w-3 mr-1" /> {t("webhooks.deliveries.refresh")}
        </Button>
      }
    >
      <div className="space-y-4">
        {isLoading && <ListSkeleton label={t("components.loadingScreen.loading")} />}

        {isError && (
          <p className="py-8 text-center text-sm text-destructive">
            {t("webhooks.deliveries.loadFailed")}
          </p>
        )}

        {!isLoading && !isError && deliveries.length === 0 && (
          <EmptyState
            icon={RefreshCw}
            title={t("webhooks.deliveries.emptyTitle")}
            description={t("webhooks.deliveries.emptyDescription")}
          />
        )}

        {deliveries.length > 0 && (
          <div className="space-y-3">
            {deliveries.map((d: DeliveryHistoryItem) => (
              <div
                key={d.delivery_history_id}
                data-md-listing-item
                className="flex flex-col gap-3 rounded-lg border p-4 sm:flex-row sm:items-start sm:justify-between"
              >
                <div className="flex min-w-0 items-start gap-3">
                  <div className="flex size-9 shrink-0 items-center justify-center rounded-lg bg-muted text-muted-foreground">
                    <DeliveryStatusIcon status={d.final_status} />
                  </div>
                  <div className="min-w-0 space-y-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="text-sm font-medium">{d.event_type}</span>
                      <Badge
                        variant={deliveryStatusVariant(d.final_status)}
                        className="font-normal"
                      >
                        {t(deliveryStatusLabel(d))}
                      </Badge>
                      {d.is_replay && (
                        <Badge variant="outline" className="font-normal">
                          {t("webhooks.deliveries.replayBadge")}
                        </Badge>
                      )}
                    </div>
                    <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
                      <span>{d.response_status != null ? t("webhooks.deliveries.response", { status: d.response_status }) : t("webhooks.deliveries.responseNone")}</span>
                      <span>{t("webhooks.deliveries.attempt", { attempt: d.attempt_count })}</span>
                      <span>{formatDeliveredAt(d.created_at)}</span>
                    </div>
                    {d.response_summary && d.response_summary !== `HTTP ${d.response_status}` && (
                      <p className="break-words text-sm text-muted-foreground">
                        {d.response_summary}
                      </p>
                    )}
                  </div>
                </div>
                {mayUpdate && <Button
                  variant="outline"
                  size="sm"
                  className="h-9 w-fit gap-2"
                  disabled={replayingId === d.delivery_history_id}
                  onClick={() => replay(d.delivery_history_id, d.event_id)}
                >
                  <RotateCcw className="h-3 w-3" />
                  {t("webhooks.deliveries.replay")}
                </Button>}
              </div>
            ))}
          </div>
        )}
      </div>
    </InformationCard>
  )
}
