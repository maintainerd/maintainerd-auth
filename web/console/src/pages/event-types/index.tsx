import { useMemo, useState } from "react"
import { useTranslation } from "react-i18next"
import { Info, Radio, Search } from "lucide-react"
import {
  Input,
  Card,
  CardContent,
  Alert,
  AlertDescription,
  Skeleton,
  Switch,
} from "@maintainerd/maintainerd-ui"
import { PageContainer, PageHeader } from "@/components/layout"
import { DetailsContainer } from "@/components/container"
import { EmptyState } from "@/components/details"
import { InformationCard } from "@/components/card/InformationCard"
import { useEventTypes, useTenantEventTypes, useSetTenantEventType } from "@/hooks/useEventTypes"
import { useToast } from "@/hooks/useToast"
import { useCan } from "@/hooks/useAccess"
import type { EventType } from "@/services/api/event-types/types"

/** Group event types by category, preserving a stable alphabetical order. */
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

export default function EventTypesPage({ standalone = true }: { standalone?: boolean }) {
  const { t } = useTranslation()
  const catalog = useEventTypes()
  // The overrides are served for webhook-endpoint:read and written for
  // webhook-endpoint:update; the tab itself is open to event-route:read too (UIX-272).
  const canReadState = useCan("webhook-endpoint:read")
  const canUpdate = useCan("webhook-endpoint:update")
  const states = useTenantEventTypes({ enabled: canReadState })
  // Without the saved states every switch would read "on" (UIX-372).
  const isLoading = catalog.isLoading || states.isLoading
  const isError = catalog.isError || states.isError
  const data = isLoading || isError ? undefined : catalog.data
  const tenantConfigs = states.data
  const setTenantEventType = useSetTenantEventType()
  const { showSuccess, showError } = useToast()
  const [search, setSearch] = useState("")

  // Overrides only contain events with an explicit on/off; absence = enabled.
  const overrides = useMemo(() => {
    const map = new Map<string, boolean>()
    for (const c of tenantConfigs ?? []) map.set(c.event_type_id, c.enabled)
    return map
  }, [tenantConfigs])

  const isEnabled = (eventTypeUuid: string) => overrides.get(eventTypeUuid) ?? true

  const handleToggle = (eventType: EventType, enabled: boolean) => {
    setTenantEventType.mutate(
      { event_type_id: eventType.uuid, enabled },
      {
        onSuccess: () => showSuccess(t(enabled ? "eventTypes.page.toast.enabled" : "eventTypes.page.toast.disabled", { key: eventType.key })),
        onError: (error) => showError(error, t("eventTypes.page.toast.updateFailed")),
      },
    )
  }

  const groups = useMemo(() => {
    const all = data ?? []
    const term = search.trim().toLowerCase()
    const filtered = term
      ? all.filter(
          (type) =>
            type.key.toLowerCase().includes(term) ||
            type.category.toLowerCase().includes(term) ||
            type.description.toLowerCase().includes(term),
        )
      : all
    return groupByCategory(filtered)
  }, [data, search])

  const content = (
    <div className="flex flex-col gap-4">
      <Alert>
        <Info className="mt-0.5 size-4 shrink-0" />
        <AlertDescription>
          {t("eventTypes.page.masterSwitchNotice")}
        </AlertDescription>
      </Alert>

      <div className="relative max-w-sm">
        <Search className="absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
        <Input
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          placeholder={t("eventTypes.page.searchPlaceholder")}
          className="pl-9"
        />
      </div>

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
        <p className="py-8 text-center text-sm text-destructive">{t("eventTypes.page.loadFailed")}</p>
      )}

      {data && groups.length === 0 && (
        <EmptyState
          icon={Radio}
          title={search ? t("eventTypes.page.empty.noMatchTitle") : t("eventTypes.page.empty.noneTitle")}
          description={
            search
              ? t("eventTypes.page.empty.noMatchDescription")
              : t("eventTypes.page.empty.noneDescription")
          }
        />
      )}

      {groups.length > 0 && (
        <div className="space-y-4">
          {groups.map(([category, types]) => (
            <InformationCard
              key={category}
              title={category}
              description={t("eventTypes.page.categoryCount", { count: types.length })}
            >
              <div className="divide-y divide-border/60">
                {types.map((type) => {
                  const enabled = isEnabled(type.uuid)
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
                          {canReadState && !enabled && (
                            <span className="rounded border border-foreground/40 px-1.5 py-0.5 text-xs font-medium">
                              {t("eventTypes.page.off")}
                            </span>
                          )}
                          {type.version > 1 && (
                            <span className="text-xs text-muted-foreground">{t("eventTypes.page.version", { version: type.version })}</span>
                          )}
                        </div>
                        {type.description && (
                          <p className="text-sm text-muted-foreground">{type.description}</p>
                        )}
                      </div>
                      {/* No switch without the right to flip it, and none where the state
                          is unknown: it would claim "on" for a type that may be off. */}
                      {canUpdate && canReadState && (
                        <Switch
                          checked={enabled}
                          onCheckedChange={(checked) => handleToggle(type, checked)}
                          aria-label={t(enabled ? "eventTypes.page.disableAria" : "eventTypes.page.enableAria", { key: type.key })}
                        />
                      )}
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

  if (!standalone) return content

  return (
    <DetailsContainer>
      <PageContainer>
        <PageHeader
          title={t("eventTypes.page.title")}
          description={t("eventTypes.page.description")}
        />
        {content}
      </PageContainer>
    </DetailsContainer>
  )
}
