import { useNavigate } from "react-router-dom"
import { useCan } from "@/hooks/useAccess"
import { useTranslation } from "react-i18next"
import { UserPlus, Globe, Shield, Clock, Settings, Check, X, Hash } from "lucide-react"
import { Button, Card, CardContent, Badge, Separator } from "@maintainerd/maintainerd-ui"
import { SettingsViewSkeleton } from "@/components/details/SettingsViewSkeleton"
import { DetailsContainer } from "@/components/container"
import { PageHeader } from "@/components/layout"
import { useRegistrationConfig } from "@/hooks/useRegistrationConfig"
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

export default function RegistrationViewPage({ standalone = true }: { standalone?: boolean }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const canConfigure = useCan("security-setting:update")
  const { data, isLoading, isError } = useRegistrationConfig()
  const configureUrl = `/security/registration/configure`

  const content = (
    <>
      {isLoading && <SettingsViewSkeleton />}

      {isError && !isLoading && (
        <Card>
          <CardContent className="py-12 text-center text-sm text-destructive">
            {t("security.registration.loadFailed")}
          </CardContent>
        </Card>
      )}

      {!isLoading && data && (
        <Card>
          <CardContent>
            <div className="flex flex-col gap-4 sm:flex-row sm:items-start sm:justify-between">
              <div className="flex min-w-0 items-center gap-4">
                <div className="flex size-14 shrink-0 items-center justify-center rounded-xl bg-primary/10 text-primary">
                  <UserPlus className="size-6" />
                </div>
                <div className="min-w-0 space-y-1">
                  <div className="flex flex-wrap items-center gap-2.5">
                    <h1 className="text-lg font-semibold tracking-tight">{t("security.registration.heading")}</h1>
                    <Badge
                      variant="secondary"
                      className={data.self_registration_enabled
                        ? "gap-1 border-success/30 bg-success-subtle text-success-text"
                        : "gap-1"
                      }
                    >
                      {data.self_registration_enabled ? t("security.registration.status.open") : t("security.registration.status.inviteOnly")}
                    </Badge>
                  </div>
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
            <SectionLabel>{t("security.registration.sections.settings")}</SectionLabel>
            <div className="mt-3 grid grid-cols-1 gap-x-8 gap-y-4 sm:grid-cols-2 lg:grid-cols-3">
              <Attr icon={data.self_registration_enabled ? Check : X} label={t("security.registration.attrs.selfRegistration")} value={data.self_registration_enabled ? t("security.common.enabled") : t("security.common.disabled")} />
              <Attr icon={X} label={t("security.registration.attrs.captcha")} value={t("security.registration.values.comingSoon")} />
              <Attr icon={Hash} label={t("security.registration.attrs.rateLimit")} value={t("security.registration.values.rateLimit", { count: data.registration_rate_limit_per_ip_per_hour })} />
            </div>

            <Separator className="my-5" />
            <SectionLabel>{t("security.registration.sections.domains")}</SectionLabel>
            <div className="mt-3 grid grid-cols-1 gap-x-8 gap-y-4 sm:grid-cols-2">
              <Attr icon={Globe} label={t("security.registration.attrs.allowedDomains")} value={
                (data.allowed_email_domains ?? []).length > 0
                  ? <div className="flex flex-wrap gap-1">{data.allowed_email_domains.map((d) => <Badge key={d} variant="secondary" className="font-mono text-xs">{d}</Badge>)}</div>
                  : t("security.registration.values.allDomainsAllowed")
              } />
              <Attr icon={Shield} label={t("security.registration.attrs.blockedDomains")} value={
                (data.blocked_email_domains ?? []).length > 0
                  ? <div className="flex flex-wrap gap-1">{data.blocked_email_domains.map((d) => <Badge key={d} variant="destructive" className="font-mono text-xs">{d}</Badge>)}</div>
                  : t("security.registration.values.none")
              } />
            </div>

            <Separator className="my-5" />
            <SectionLabel>{t("security.registration.sections.verification")}</SectionLabel>
            <div className="mt-3 grid grid-cols-1 gap-x-8 gap-y-4 sm:grid-cols-2 lg:grid-cols-3">
              <Attr icon={data.require_email_verification ? Check : X} label={t("security.registration.attrs.emailVerification")} value={data.require_email_verification ? t("security.registration.values.required") : t("security.registration.values.notRequired")} />
              <Attr icon={data.require_phone_verification ? Check : X} label={t("security.registration.attrs.phoneVerification")} value={data.require_phone_verification ? t("security.registration.values.required") : t("security.registration.values.notRequired")} />
              <Attr icon={data.auto_confirm_enabled ? Check : X} label={t("security.registration.attrs.autoConfirm")} value={data.auto_confirm_enabled ? t("security.common.enabled") : t("security.common.disabled")} />
              <Attr icon={Clock} label={t("security.registration.attrs.verificationTtl")} value={t("security.common.units.hours", { count: data.verification_token_ttl_hours })} />
            </div>

            <Separator className="my-5" />
            <SectionLabel>{t("security.registration.sections.deletion")}</SectionLabel>
            <div className="mt-3 grid grid-cols-1 gap-x-8 gap-y-4 sm:grid-cols-2 lg:grid-cols-3">
              <Attr icon={Clock} label={t("security.registration.attrs.deletionGrace")} value={data.account_deletion_grace_days === 0 ? t("security.registration.values.immediate") : t("security.common.units.days", { count: data.account_deletion_grace_days })} />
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
          title={t("security.registration.title")}
          description={t("security.registration.description")}
        />
        {content}
      </div>
    </DetailsContainer>
  )
}
