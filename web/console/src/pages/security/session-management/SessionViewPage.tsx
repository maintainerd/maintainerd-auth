import { useNavigate } from "react-router-dom"
import { useCan } from "@/hooks/useAccess"
import { useTranslation } from "react-i18next"
import { Clock, Hash, Shield, Settings, Check, X } from "lucide-react"
import { Button, Card, CardContent, Separator } from "@maintainerd/maintainerd-ui"
import { SettingsViewSkeleton } from "@/components/details/SettingsViewSkeleton"
import { DetailsContainer } from "@/components/container"
import { PageHeader } from "@/components/layout"
import { useSessionSettings } from "@/hooks/useSessionSettings"
import type { LucideIcon } from "lucide-react"
import type { ReactNode } from "react"

function Attr({ icon: Icon, label, value }: { icon: LucideIcon; label: string; value: ReactNode }) {
  return (
    <div className="flex flex-col gap-1">
      <div className="flex items-center gap-1.5 text-xs font-medium uppercase tracking-wide text-muted-foreground">
        <Icon className="size-3.5" />
        {label}
      </div>
      <div className="text-sm text-foreground">{value}</div>
    </div>
  )
}

function SectionLabel({ children }: { children: ReactNode }) {
  return <h3 className="text-sm font-semibold text-foreground">{children}</h3>
}

export default function SessionViewPage({ standalone = true }: { standalone?: boolean }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const canConfigure = useCan("security-setting:update")
  const { data, isLoading, isError } = useSessionSettings()
  const configureUrl = `/security/session/configure`

  const content = (
    <>
      {isLoading && <SettingsViewSkeleton />}

      {isError && !isLoading && (
        <Card>
          <CardContent className="py-12 text-center text-sm text-destructive">
            {t("security.sessions.loadFailed")}
          </CardContent>
        </Card>
      )}

      {!isLoading && data && (
        <Card>
          <CardContent>
            <div className="flex flex-col gap-4 sm:flex-row sm:items-start sm:justify-between">
              <div className="flex min-w-0 items-center gap-4">
                <div className="flex size-14 shrink-0 items-center justify-center rounded-xl bg-primary/10 text-primary">
                  <Clock className="size-6" />
                </div>
                <div className="min-w-0 space-y-1">
                  <h1 className="text-lg font-semibold tracking-tight">{t("security.sessions.heading")}</h1>
                </div>
              </div>
              {canConfigure && (
                <Button
                variant="outline"
                size="sm"
                className="h-9 gap-2"
                onClick={() => navigate(configureUrl)}
              >
                <Settings className="size-4" />
                {t("security.common.configure")}
              </Button>
              )}
            </div>

            <Separator className="my-5" />
            <SectionLabel>{t("security.sessions.sections.lifetimes")}</SectionLabel>
            <div className="mt-3 grid grid-cols-1 gap-x-8 gap-y-4 sm:grid-cols-2 lg:grid-cols-3">
              <Attr icon={Clock} label={t("security.sessions.attrs.accessTtl")} value={t("security.common.units.minutes", { count: data.access_token_ttl_minutes })} />
              <Attr icon={Clock} label={t("security.sessions.attrs.refreshTtl")} value={t("security.common.units.days", { count: data.refresh_token_ttl_days })} />
            </div>

            <Separator className="my-5" />
            <SectionLabel>{t("security.sessions.sections.timeouts")}</SectionLabel>
            <div className="mt-3 grid grid-cols-1 gap-x-8 gap-y-4 sm:grid-cols-2 lg:grid-cols-3">
              <Attr icon={Clock} label={t("security.sessions.attrs.idleTimeout")} value={t("security.common.units.minutes", { count: data.idle_timeout_minutes })} />
              <Attr icon={Clock} label={t("security.sessions.attrs.absoluteTimeout")} value={t("security.common.units.hours", { count: data.absolute_timeout_hours })} />
              <Attr icon={Hash} label={t("security.sessions.attrs.maxConcurrent")} value={data.max_concurrent_sessions > 0 ? String(data.max_concurrent_sessions) : t("security.sessions.values.unlimited")} />
            </div>

            <Separator className="my-5" />
            <SectionLabel>{t("security.sessions.sections.rotation")}</SectionLabel>
            <div className="mt-3 grid grid-cols-1 gap-x-8 gap-y-4 sm:grid-cols-2 lg:grid-cols-3">
              <Attr icon={data.rotate_refresh_tokens ? Check : X} label={t("security.sessions.attrs.rotateTokens")} value={data.rotate_refresh_tokens ? t("security.common.enabled") : t("security.common.disabled")} />
              <Attr icon={Clock} label={t("security.sessions.attrs.reuseGrace")} value={data.refresh_token_reuse_interval_seconds > 0 ? t("security.common.units.seconds", { count: data.refresh_token_reuse_interval_seconds }) : t("security.sessions.values.instantRevocation")} />
            </div>

            <Separator className="my-5" />
            <SectionLabel>{t("security.sessions.sections.cookies")}</SectionLabel>
            <div className="mt-3 grid grid-cols-1 gap-x-8 gap-y-4 sm:grid-cols-2 lg:grid-cols-3">
              <Attr icon={data.cookie_secure ? Check : X} label={t("security.sessions.attrs.secure")} value={data.cookie_secure ? t("security.sessions.values.httpsOnly") : t("security.common.disabled")} />
              <Attr icon={data.cookie_http_only ? Check : X} label={t("security.sessions.attrs.httpOnly")} value={data.cookie_http_only ? t("security.common.enabled") : t("security.common.disabled")} />
              <Attr icon={Shield} label={t("security.sessions.attrs.sameSite")} value={data.cookie_same_site} />
              <Attr icon={data.revoke_sessions_on_password_change ? Check : X} label={t("security.sessions.attrs.revokeOnPasswordChange")} value={data.revoke_sessions_on_password_change ? t("security.common.enabled") : t("security.common.disabled")} />
            </div>
          </CardContent>
        </Card>
      )}
    </>
  )

  if (!standalone) return content

  return (
    <DetailsContainer>
      <div className="flex flex-col gap-6">
        <PageHeader
          title={t("security.sessions.title")}
          description={t("security.sessions.description")}
        />
        {content}
      </div>
    </DetailsContainer>
  )
}
