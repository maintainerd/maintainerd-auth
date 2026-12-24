import { useNavigate } from "react-router-dom"
import { useCan } from "@/hooks/useAccess"
import { useTranslation } from "react-i18next"
import { ShieldAlert, Hash, Clock, Settings, Check, X } from "lucide-react"
import { Button, Card, CardContent, Badge, Separator } from "@maintainerd/maintainerd-ui"
import { SettingsViewSkeleton } from "@/components/details/SettingsViewSkeleton"
import { DetailsContainer } from "@/components/container"
import { PageHeader } from "@/components/layout"
import { useLockoutConfig } from "@/hooks/useLockoutConfig"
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

export default function LockoutViewPage({ standalone = true }: { standalone?: boolean }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const canConfigure = useCan("security-setting:update")
  const { data, isLoading, isError } = useLockoutConfig()
  const configureUrl = `/security/lockout/configure`

  const content = (
    <>
      {isLoading && <SettingsViewSkeleton />}

      {isError && !isLoading && (
        <Card>
          <CardContent className="py-12 text-center text-sm text-destructive">
            {t("security.lockout.loadFailed")}
          </CardContent>
        </Card>
      )}

      {!isLoading && data && (
        <Card>
          <CardContent>
            <div className="flex flex-col gap-4 sm:flex-row sm:items-start sm:justify-between">
              <div className="flex min-w-0 items-center gap-4">
                <div className="flex size-14 shrink-0 items-center justify-center rounded-xl bg-primary/10 text-primary">
                  <ShieldAlert className="size-6" />
                </div>
                <div className="min-w-0 space-y-1">
                  <div className="flex flex-wrap items-center gap-2.5">
                    <h1 className="text-lg font-semibold tracking-tight">{t("security.lockout.title")}</h1>
                    <Badge
                      variant="secondary"
                      className={data.enabled
                        ? "gap-1 border-success/30 bg-success-subtle text-success-text"
                        : "gap-1"
                      }
                    >
                      {data.enabled ? t("security.common.enabled") : t("security.common.disabled")}
                    </Badge>
                  </div>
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
            <SectionLabel>{t("security.lockout.sections.policy")}</SectionLabel>
            <div className="mt-3 grid grid-cols-1 gap-x-8 gap-y-4 sm:grid-cols-2 lg:grid-cols-3">
              <Attr icon={Hash} label={t("security.lockout.attrs.maxFailedAttempts")} value={String(data.max_failed_attempts)} />
              <Attr icon={Clock} label={t("security.lockout.attrs.lockoutDuration")} value={t("security.common.units.minutes", { count: data.lockout_duration_minutes })} />
              <Attr icon={Clock} label={t("security.lockout.attrs.observationWindow")} value={t("security.common.units.minutes", { count: data.observation_window_minutes })} />
              <Attr icon={Clock} label={t("security.lockout.attrs.maxLockoutDuration")} value={t("security.common.units.minutes", { count: data.max_lockout_duration_minutes })} />
            </div>

            <Separator className="my-5" />
            <SectionLabel>{t("security.lockout.sections.progressive")}</SectionLabel>
            <div className="mt-3 grid grid-cols-1 gap-x-8 gap-y-4 sm:grid-cols-2 lg:grid-cols-3">
              <Attr icon={data.progressive_lockout ? Check : X} label={t("security.lockout.attrs.progressiveLockout")} value={data.progressive_lockout ? t("security.common.enabled") : t("security.common.disabled")} />
              <Attr icon={Clock} label={t("security.lockout.attrs.progressionReset")} value={t("security.common.units.hours", { count: data.progression_reset_hours })} />
            </div>

            <Separator className="my-5" />
            <SectionLabel>{t("security.lockout.sections.behavior")}</SectionLabel>
            <div className="mt-3 grid grid-cols-1 gap-x-8 gap-y-4 sm:grid-cols-2 lg:grid-cols-3">
              <Attr icon={data.auto_unlock ? Check : X} label={t("security.lockout.attrs.autoUnlock")} value={data.auto_unlock ? t("security.lockout.values.afterDuration") : t("security.lockout.values.manualOnly")} />
              <Attr icon={data.reset_count_on_success ? Check : X} label={t("security.lockout.attrs.resetOnSuccess")} value={data.reset_count_on_success ? t("security.common.enabled") : t("security.common.disabled")} />
              <Attr icon={data.notify_user_on_lockout ? Check : X} label={t("security.lockout.attrs.notifyUser")} value={data.notify_user_on_lockout ? t("security.common.enabled") : t("security.common.disabled")} />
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
          title={t("security.lockout.title")}
          description={t("security.lockout.description")}
        />
        {content}
      </div>
    </DetailsContainer>
  )
}
