import { useMemo, useRef } from "react"
import { useTranslation } from "react-i18next"
import { Radio } from "lucide-react"
import { Card, CardContent, Skeleton, Switch } from "@maintainerd/maintainerd-ui"
import { InformationCard } from "@/components/card/InformationCard"
import { EmptyState } from "@/components/details"
import { useEventTypes, useTenantEventTypes } from "@/hooks/useEventTypes"
import { useWebhookSubscriptions, useAddWebhookSubscription, useRemoveWebhookSubscription } from "@/hooks/useWebhooks"
import { useToast } from "@/hooks/useToast"
import { useCan } from "@/hooks/useAccess"
import type { EventType } from "@/services/api/event-types/types"

interface WebhookEventsProps {
  webhookId: string
}

function groupByCategory(types: EventType[]): [string, EventType[]][] {
  const groups = new Map<string, EventType[]>()
  for (const type of types) {
    const key = type.category || "OTHER"
    const bucket = groups.get(key)
    if (bucket) bucket.push(type)
    else groups.set(key, [type])
  }
  return [...groups.entries()].sort(([a], [b]) => a.localeCompare(b))
}

export function WebhookEvents({ webhookId }: WebhookEventsProps) {
  // A subscription is a write; a read-only role sees the state but cannot change it (UIX-290).
  const mayUpdate = useCan("webhook-endpoint:update")
  const { t } = useTranslation()
  const { data: eventTypes, isLoading, isError } = useEventTypes()
  const { data: overrides } = useTenantEventTypes()
  const isOffEverywhere = (uuid: string) => !!overrides?.some((o) => o.event_type_id === uuid && !o.enabled)
  const { data: subscriptions } = useWebhookSubscriptions(webhookId)
  const addSubscription = useAddWebhookSubscription()
  const removeSubscription = useRemoveWebhookSubscription()
  const { showSuccess, showError } = useToast()

  const subscribedUuids = useMemo(() => {
    const set = new Set<string>()
    for (const s of subscriptions ?? []) set.add(s.event_type_id)
    return set
  }, [subscriptions])

  const isSubscribed = (uuid: string) => subscribedUuids.has(uuid)

  // Event types with a request in flight. A ref, not state: a fast double click lands
  // before React re-renders, so the guard must flip synchronously (UIX-291).
  const inFlight = useRef(new Set<string>())

  const handleToggle = (eventType: EventType, enabled: boolean) => {
    if (inFlight.current.has(eventType.uuid)) return
    inFlight.current.add(eventType.uuid)
    const release = () => inFlight.current.delete(eventType.uuid)
    const data = { event_type_id: eventType.uuid }
    if (enabled) {
      addSubscription.mutate(
        { webhookId, data },
        {
          onSuccess: () => showSuccess(t("webhooks.events.toast.subscribed", { key: eventType.key })),
          onError: (error) => showError(error, t("webhooks.events.toast.subscribeFailed")),
          onSettled: release,
        },
      )
    } else {
      removeSubscription.mutate(
        { webhookId, data },
        {
          onSuccess: () => showSuccess(t("webhooks.events.toast.unsubscribed", { key: eventType.key })),
          onError: (error) => showError(error, t("webhooks.events.toast.unsubscribeFailed")),
          onSettled: release,
        },
      )
    }
  }

  const groups = useMemo(() => {
    const all = eventTypes ?? []
    return groupByCategory(all)
  }, [eventTypes])

  return (
    <div className="space-y-4">
      {isLoading && (
        <div className="space-y-4">
          {Array.from({ length: 3 }).map((_, i) => (
            <Card key={i}>
              <CardContent className="space-y-3">
                <Skeleton className="h-4 w-32" />
                <Skeleton className="h-3 w-full max-w-md" />
                <Skeleton className="h-3 w-full max-w-sm" />
              </CardContent>
            </Card>
          ))}
        </div>
      )}

      {isError && (
        <p className="py-8 text-center text-sm text-destructive">{t("webhooks.events.loadFailed")}</p>
      )}

      {eventTypes && groups.length === 0 && (
        <EmptyState
          icon={Radio}
          title={t("webhooks.events.emptyTitle")}
          description={t("webhooks.events.emptyDescription")}
        />
      )}

      {groups.length > 0 && (
        <div className="space-y-4">
          {groups.map(([category, types]) => (
            <InformationCard
              key={category}
              title={category}
              description={t("webhooks.events.categoryCount", { count: types.length })}
            >
              <div className="divide-y divide-border/60">
                {types.map((type) => {
                  const enabled = isSubscribed(type.uuid)
                  return (
                    <div
                      key={type.uuid}
                      className="flex items-center justify-between gap-4 py-3 first:pt-0 last:pb-0"
                    >
                      <div className="min-w-0 space-y-1">
                        <div className="flex items-center gap-2">
                          <code className="rounded bg-muted px-2 py-0.5 font-mono text-sm break-all font-medium">
                            {type.key}
                          </code>
                          {type.version > 1 && (
                            <span className="text-xs text-muted-foreground">{t("webhooks.events.version", { version: type.version })}</span>
                          )}
                        </div>
                        {type.description && (
                          <p className="text-sm text-muted-foreground">{type.description}</p>
                        )}
                        {isOffEverywhere(type.uuid) && (
                          <p className="text-sm text-warning-text">{t("webhooks.events.offEverywhere")}</p>
                        )}
                      </div>
                      <Switch
                        checked={enabled}
                        onCheckedChange={(checked) => handleToggle(type, checked)}
                        disabled={!mayUpdate}
                        aria-label={t(enabled ? "webhooks.events.unsubscribeAria" : "webhooks.events.subscribeAria", { key: type.key })}
                      />
                    </div>
                  )
                })}
              </div>
            </InformationCard>
          ))}
        </div>
      )}
    </div>
  )
}
