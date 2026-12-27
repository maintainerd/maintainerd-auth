import { useNavigate } from "react-router-dom"
import { useCan } from "@/hooks/useAccess"
import { useTranslation } from "react-i18next"
import { Mail, Server, UserRound, CalendarDays, Settings, FlaskConical } from "lucide-react"
import { Button, Card, CardContent, Badge } from "@maintainerd/maintainerd-ui"
import { SettingsViewSkeleton } from "@/components/details/SettingsViewSkeleton"
import { DetailsContainer } from "@/components/container"
import { DetailHeaderCard, StatusBadge, EmptyState, type DetailAttribute } from "@/components/details"
import { EMPTY_VALUE, formatDateTime } from "@/lib/format"
import { PageHeader } from "@/components/layout"
import { useEmailConfig } from "@/hooks/useNotifier"

// maintainerd delivers over SMTP only; any provider is reached via its SMTP relay.
const PROVIDER_LABELS: Record<string, string> = {
  smtp: "SMTP",
}

export default function EmailDeliveryPage({ standalone = true }: { standalone?: boolean }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const canConfigure = useCan("email-config:update")

  const { data, isLoading, isError } = useEmailConfig()

  const isConfigured = Boolean(data?.provider && data?.from_address)
  const notConfigured = (!data && !isLoading && !isError) || (data && !isConfigured) || isError
  const providerLabel = PROVIDER_LABELS[data?.provider ?? ""] ?? data?.provider
  const isSmtp = data?.provider === "smtp"
  const configureUrl = `/messaging/email/configure`

  const attributes: DetailAttribute[] = data && isConfigured
    ? [
        { icon: Server, label: t("messaging.emailDelivery.provider"), value: providerLabel },
        ...(isSmtp
          ? [
              { icon: Server, label: t("messaging.emailDelivery.host"), value: <span className="font-mono text-xs">{data.host || EMPTY_VALUE}</span> },
              { icon: Server, label: t("messaging.emailDelivery.port"), value: <span className="font-mono text-xs">{data.port || EMPTY_VALUE}</span> },
              { icon: Server, label: t("messaging.emailDelivery.encryption"), value: (data.encryption || "none").toUpperCase() },
            ]
          : []),
        ...(data.username
          ? [{ icon: UserRound, label: isSmtp ? t("messaging.emailDelivery.username") : t("messaging.emailDelivery.keyId"), value: <span className="font-mono text-xs">{data.username}</span> }]
          : []),
        { icon: Mail, label: t("messaging.emailDelivery.fromAddress"), value: data.from_address || EMPTY_VALUE },
        ...(data.from_name ? [{ icon: UserRound, label: t("messaging.emailDelivery.fromName"), value: data.from_name }] : []),
        ...(data.reply_to ? [{ icon: Mail, label: t("messaging.emailDelivery.replyTo"), value: data.reply_to }] : []),
        { icon: CalendarDays, label: t("messaging.emailDelivery.created"), value: formatDateTime(data.created_at, "dateTime") },
        { icon: CalendarDays, label: t("messaging.emailDelivery.lastUpdated"), value: formatDateTime(data.updated_at, "dateTime") },
      ]
    : []

  const content = (
    <>
      {isLoading && <SettingsViewSkeleton />}

      {!isLoading && notConfigured && (
        <Card>
          <CardContent>
            <EmptyState
              icon={Mail}
              title={t("messaging.emailDelivery.emptyTitle")}
              description={t("messaging.emailDelivery.emptyDescription")}
              action={
                canConfigure ? (
                  <Button className="gap-2" onClick={() => navigate(configureUrl)}>
                  <Settings className="size-4" />
                  {t("messaging.emailDelivery.configure")}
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
              <Mail className="size-6" />
            </div>
          }
          title={providerLabel}
          badge={
            <div className="flex items-center gap-2">
              <StatusBadge status={data.status || "active"} />
              {data.test_mode && (
                <Badge variant="secondary" className="gap-1 border-warning/30 bg-warning-subtle font-normal text-warning-text">
                  <FlaskConical className="size-3" />
                  {t("messaging.emailDelivery.testMode")}
                </Badge>
              )}
            </div>
          }
          subtitle={data.from_address}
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
              {t("messaging.emailDelivery.configure")}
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
          title={t("messaging.emailDelivery.title")}
          description={t("messaging.emailDelivery.description")}
        />
        {content}
      </div>
    </DetailsContainer>
  )
}
