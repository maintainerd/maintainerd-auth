import { useNavigate } from "react-router-dom"
import { useCan } from "@/hooks/useAccess"
import { useTranslation } from "react-i18next"
import { MessageSquare, Server, Phone, Hash, CalendarDays, Settings, FlaskConical } from "lucide-react"
import { Button, Card, CardContent, Badge } from "@maintainerd/maintainerd-ui"
import { SettingsViewSkeleton } from "@/components/details/SettingsViewSkeleton"
import { DetailsContainer } from "@/components/container"
import { DetailHeaderCard, StatusBadge, EmptyState, type DetailAttribute } from "@/components/details"
import { formatDateTime } from "@/lib/format"
import { PageHeader } from "@/components/layout"
import { useSMSConfig } from "@/hooks/useNotifier"
import { smsProviderLabel } from "./smsProviders"


export default function SMSDeliveryPage({ standalone = true }: { standalone?: boolean }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const canConfigure = useCan("sms-config:update")

  const { data, isLoading, isError } = useSMSConfig()

  const isConfigured = Boolean(data?.provider)
  const notConfigured = (!data && !isLoading && !isError) || (data && !isConfigured) || isError
  const providerLabel = data?.provider ? smsProviderLabel(data.provider) : data?.provider
  const configureUrl = `/messaging/sms/configure`

  const attributes: DetailAttribute[] = data && isConfigured
    ? [
        { icon: Server, label: t("messaging.smsDelivery.provider"), value: providerLabel },
        ...(data.account_sid
          ? [{ icon: Hash, label: t("messaging.smsDelivery.accountId"), value: <span className="font-mono text-xs">{data.account_sid}</span> }]
          : []),
        ...(data.from_number
          ? [{ icon: Phone, label: t("messaging.smsDelivery.fromNumber"), value: <span className="font-mono text-xs">{data.from_number}</span> }]
          : []),
        ...(data.sender_id
          ? [{ icon: Hash, label: t("messaging.smsDelivery.senderId"), value: data.sender_id }]
          : []),
        { icon: Hash, label: t("messaging.smsDelivery.dailySendLimit"), value: String(data.daily_send_limit ?? 1000) },
        { icon: CalendarDays, label: t("messaging.smsDelivery.created"), value: formatDateTime(data.created_at, "dateTime") },
        { icon: CalendarDays, label: t("messaging.smsDelivery.lastUpdated"), value: formatDateTime(data.updated_at, "dateTime") },
      ]
    : []

  const content = (
    <>
      {isLoading && <SettingsViewSkeleton />}

      {!isLoading && notConfigured && (
        <Card>
          <CardContent>
            <EmptyState
              icon={MessageSquare}
              title={t("messaging.smsDelivery.emptyTitle")}
              description={t("messaging.smsDelivery.emptyDescription")}
              action={
                canConfigure ? (
                  <Button className="gap-2" onClick={() => navigate(configureUrl)}>
                  <Settings className="size-4" />
                  {t("messaging.smsDelivery.configure")}
                </Button>
                ) : undefined
              }
            />
          </CardContent>
        </Card>
      )}

      {!isLoading && data && isConfigured && (
        <DetailHeaderCard
          headingLevel={2}
          leading={
            <div className="flex size-14 shrink-0 items-center justify-center rounded-xl bg-primary/10 text-primary">
              <MessageSquare className="size-6" />
            </div>
          }
          title={providerLabel}
          badge={
            <div className="flex items-center gap-2">
              <StatusBadge status={data.status || "active"} />
              {data.test_mode && (
                <Badge variant="secondary" className="gap-1 border-warning/30 bg-warning-subtle font-normal text-warning-text">
                  <FlaskConical className="size-3" />
                  {t("messaging.smsDelivery.testMode")}
                </Badge>
              )}
            </div>
          }
          subtitle={data.from_number || data.sender_id || t("messaging.smsDelivery.noSender")}
          attributes={attributes}
          actions={
            canConfigure ? (
              <Button
              variant="outline"
              size="sm"
              className="h-9 gap-2"
              onClick={() => navigate(configureUrl)}
            >
              <Settings className="size-4" />
              {t("messaging.smsDelivery.configure")}
            </Button>
            ) : undefined
          }
        />
      )}
    </>
  )

  if (!standalone) return content

  return (
    <DetailsContainer>
      <div className="flex flex-col gap-6">
        <PageHeader
          title={t("messaging.smsDelivery.title")}
          description={t("messaging.smsDelivery.description")}
        />
        {content}
      </div>
    </DetailsContainer>
  )
}
