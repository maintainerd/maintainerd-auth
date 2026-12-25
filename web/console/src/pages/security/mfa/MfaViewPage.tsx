import { useNavigate } from "react-router-dom"
import { useCan } from "@/hooks/useAccess"
import { useTranslation } from "react-i18next"
import { ShieldCheck, Smartphone, Clock, KeyRound, Hash, Settings, Check, X } from "lucide-react"
import { Button, Card, CardContent, Badge, Separator } from "@maintainerd/maintainerd-ui"
import { SettingsViewSkeleton } from "@/components/details/SettingsViewSkeleton"
import { DetailsContainer } from "@/components/container"
import { PageHeader } from "@/components/layout"
import { useMfaConfig } from "@/hooks/useMfaConfig"
import type { LucideIcon } from "lucide-react"
import type { ReactNode } from "react"

const METHODS = ["totp", "webauthn", "sms", "email_otp", "recovery_code"] as const
const MODES = ["disabled", "optional", "enforced"] as const

const isMethod = (value: string): value is (typeof METHODS)[number] => (METHODS as readonly string[]).includes(value)
const isMode = (value: string): value is (typeof MODES)[number] => (MODES as readonly string[]).includes(value)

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

export default function MfaViewPage({ standalone = true }: { standalone?: boolean }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const canConfigure = useCan("security-setting:update")

  const { data, isLoading, isError } = useMfaConfig()
  const modeLabel = (mode: string) => (isMode(mode) ? t(`security.mfa.modes.${mode}`) : mode)
  const methodLabel = (method: string) => (isMethod(method) ? t(`security.mfa.methods.${method}`) : method)

  const configureUrl = `/security/mfa/configure`

  const content = (
    <>
      {isLoading && <SettingsViewSkeleton />}

      {isError && !isLoading && (
        <Card>
          <CardContent className="py-12 text-center text-sm text-destructive">
            {t("security.mfa.loadFailed")}
          </CardContent>
        </Card>
      )}

      {!isLoading && data && (
        <Card>
          <CardContent>
            <div className="flex flex-col gap-4 sm:flex-row sm:items-start sm:justify-between">
              <div className="flex min-w-0 items-center gap-4">
                <div className="flex size-14 shrink-0 items-center justify-center rounded-xl bg-primary/10 text-primary">
                  <ShieldCheck className="size-6" />
                </div>
                <div className="min-w-0 space-y-1">
                  <div className="flex flex-wrap items-center gap-2.5">
                    <h1 className="text-lg font-semibold tracking-tight">{t("security.mfa.heading")}</h1>
                    <Badge
                      variant="secondary"
                      className={
                        data.mode === "enforced"
                          ? "gap-1 border-success/30 bg-success-subtle text-success-text"
                          : data.mode === "optional"
                            ? "gap-1 border-warning/30 bg-warning-subtle text-warning-text"
                            : "gap-1"
                      }
                    >
                      {modeLabel(data.mode)}
                    </Badge>
                  </div>
                  <div className="flex flex-wrap items-center gap-2">
                    {(data.allowed_methods ?? []).map((m) => (
                      <Badge key={m} variant="secondary" className="text-xs">
                        {methodLabel(m)}
                      </Badge>
                    ))}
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
            <div className="grid grid-cols-1 gap-x-8 gap-y-4 sm:grid-cols-2 lg:grid-cols-3">
              <Attr icon={ShieldCheck} label={t("security.mfa.attrs.mode")} value={modeLabel(data.mode)} />
              <Attr icon={Smartphone} label={t("security.mfa.attrs.preferredMethod")} value={methodLabel(data.preferred_method)} />
            </div>

            <Separator className="my-5" />
            <SectionLabel>{t("security.mfa.sections.totp")}</SectionLabel>
            <div className="mt-3 grid grid-cols-1 gap-x-8 gap-y-4 sm:grid-cols-2 lg:grid-cols-3">
              <Attr icon={KeyRound} label={t("security.mfa.attrs.issuer")} value={data.totp_issuer} />
              <Attr icon={Hash} label={t("security.mfa.attrs.digits")} value={t("security.mfa.values.digits", { count: data.totp_digits })} />
              <Attr icon={Clock} label={t("security.mfa.attrs.period")} value={t("security.common.units.seconds", { count: data.totp_period_seconds })} />
            </div>

            <Separator className="my-5" />
            <SectionLabel>{t("security.mfa.sections.trust")}</SectionLabel>
            <div className="mt-3 grid grid-cols-1 gap-x-8 gap-y-4 sm:grid-cols-2 lg:grid-cols-3">
              <Attr icon={Clock} label={t("security.mfa.attrs.trustedDevice")} value={data.trusted_device_period_days > 0 ? t("security.common.units.days", { count: data.trusted_device_period_days }) : t("security.common.disabled")} />
              <Attr icon={Clock} label={t("security.mfa.attrs.enrollmentGrace")} value={data.grace_period_days > 0 ? t("security.common.units.days", { count: data.grace_period_days }) : t("security.mfa.values.none")} />
              <Attr icon={KeyRound} label={t("security.mfa.attrs.recoveryCodes")} value={data.recovery_codes_count > 0 ? t("security.mfa.values.codes", { count: data.recovery_codes_count }) : t("security.common.disabled")} />
              <Attr icon={Clock} label={t("security.mfa.attrs.stepUpTtl")} value={t("security.common.units.minutes", { count: data.step_up_ttl_minutes })} />
              <Attr icon={data.allow_sms ? Check : X} label={t("security.mfa.attrs.allowSms")} value={data.allow_sms ? t("security.common.enabled") : t("security.common.disabled")} />
              <Attr icon={data.allow_email_otp ? Check : X} label={t("security.mfa.attrs.allowEmailOtp")} value={data.allow_email_otp ? t("security.common.enabled") : t("security.common.disabled")} />
              <Attr icon={data.require_mfa_for_sensitive_actions ? Check : X} label={t("security.mfa.attrs.sensitiveActions")} value={data.require_mfa_for_sensitive_actions ? t("security.mfa.values.stepUpRequired") : t("security.mfa.values.notRequired")} />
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
          title={t("security.mfa.title")}
          description={t("security.mfa.description")}
        />
        {content}
      </div>
    </DetailsContainer>
  )
}
