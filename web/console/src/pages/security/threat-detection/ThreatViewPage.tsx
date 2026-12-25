import { useNavigate } from "react-router-dom"
import { useCan } from "@/hooks/useAccess"
import { useTranslation } from "react-i18next"
import { ShieldAlert, Hash, Settings, Check, X } from "lucide-react"
import { Button, Card, CardContent, Separator } from "@maintainerd/maintainerd-ui"
import { SettingsViewSkeleton } from "@/components/details/SettingsViewSkeleton"
import { DetailsContainer } from "@/components/container"
import { PageHeader } from "@/components/layout"
import { useThreatDetectionSettings } from "@/hooks/useThreatDetectionSettings"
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

export default function ThreatViewPage({ standalone = true }: { standalone?: boolean }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const canConfigure = useCan("security-setting:update")
  const { data, isLoading, isError } = useThreatDetectionSettings()
  const configureUrl = `/security/threat/configure`

  const content = (
    <>
      {isLoading && <SettingsViewSkeleton />}

      {isError && !isLoading && (
        <Card>
          <CardContent className="py-12 text-center text-sm text-destructive">
            {t("security.threat.loadFailed")}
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
                  <h1 className="text-lg font-semibold tracking-tight">{t("security.threat.title")}</h1>
                </div>
              </div>
              {canConfigure && (
                <Button variant="outline" size="sm" className="h-9 gap-2" onClick={() => navigate(configureUrl)}>
                <Settings className="size-4" />
                {t("security.common.configure")}
              </Button>
              )}
            </div>

            <Separator className="my-5" />
            <SectionLabel>{t("security.threat.sections.engines")}</SectionLabel>
            <div className="mt-3 grid grid-cols-1 gap-x-8 gap-y-4 sm:grid-cols-2">
              <Attr icon={data.brute_force_detection_enabled ? Check : X} label={t("security.threat.attrs.bruteForce")} value={data.brute_force_detection_enabled ? t("security.common.enabled") : t("security.common.disabled")} />
              <Attr icon={data.impossible_travel_detection_enabled ? Check : X} label={t("security.threat.attrs.impossibleTravel")} value={data.impossible_travel_detection_enabled ? t("security.common.enabled") : t("security.common.disabled")} />
              <Attr icon={data.new_device_notification_enabled ? Check : X} label={t("security.threat.attrs.newDevice")} value={data.new_device_notification_enabled ? t("security.common.enabled") : t("security.common.disabled")} />
              <Attr icon={data.velocity_check_enabled ? Check : X} label={t("security.threat.attrs.velocity")} value={data.velocity_check_enabled ? t("security.common.enabled") : t("security.common.disabled")} />
            </div>

            <Separator className="my-5" />
            <SectionLabel>{t("security.threat.sections.risk")}</SectionLabel>
            <div className="mt-3 grid grid-cols-1 gap-x-8 gap-y-4 sm:grid-cols-2">
              <Attr icon={data.risk_based_step_up_enabled ? Check : X} label={t("security.threat.attrs.riskStepUp")} value={data.risk_based_step_up_enabled ? t("security.common.enabled") : t("security.common.disabled")} />
              <Attr icon={data.compromised_credential_monitoring_enabled ? Check : X} label={t("security.threat.attrs.compromised")} value={data.compromised_credential_monitoring_enabled ? t("security.threat.values.monitored") : t("security.common.disabled")} />
              <Attr icon={Hash} label={t("security.threat.attrs.stepUpThreshold")} value={t("security.threat.values.score", { score: data.risk_step_up_threshold })} />
              <Attr icon={Hash} label={t("security.threat.attrs.blockThreshold")} value={t("security.threat.values.score", { score: data.risk_block_threshold })} />
            </div>

            <Separator className="my-5" />
            <SectionLabel>{t("security.threat.sections.network")}</SectionLabel>
            <div className="mt-3 grid grid-cols-1 gap-x-8 gap-y-4 sm:grid-cols-2 lg:grid-cols-3">
              <Attr icon={data.ip_reputation_check_enabled ? Check : X} label={t("security.threat.attrs.ipReputation")} value={data.ip_reputation_check_enabled ? t("security.common.enabled") : t("security.common.disabled")} />
              <Attr icon={data.block_tor_exit_nodes ? Check : X} label={t("security.threat.attrs.blockTor")} value={data.block_tor_exit_nodes ? t("security.threat.values.blocked") : t("security.threat.values.allowed")} />
              <Attr icon={Hash} label={t("security.threat.attrs.velocityLimit")} value={t("security.threat.values.failuresPerIp", { count: data.velocity_failures_per_ip_per_hour })} />
              <Attr icon={Hash} label={t("security.threat.attrs.distinctAccounts")} value={t("security.threat.values.accountsPerIp", { count: data.distinct_accounts_per_ip_per_hour })} />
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
          title={t("security.threat.title")}
          description={t("security.threat.description")}
        />
        {content}
      </div>
    </DetailsContainer>
  )
}
