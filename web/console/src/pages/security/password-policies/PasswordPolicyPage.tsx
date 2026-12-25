import { useNavigate } from "react-router-dom"
import { useCan } from "@/hooks/useAccess"
import { useTranslation } from "react-i18next"
import { KeyRound, Hash, Shield, Clock, Settings, Check, X } from "lucide-react"
import { Button, Card, CardContent, Badge, Separator } from "@maintainerd/maintainerd-ui"
import { SettingsViewSkeleton } from "@/components/details/SettingsViewSkeleton"
import { DetailsContainer } from "@/components/container"
import { PageHeader } from "@/components/layout"
import { usePasswordPolicies } from "@/hooks/usePasswordPolicies"
import type { LucideIcon } from "lucide-react"
import type { ReactNode } from "react"

const HASH_LABELS: Record<string, string> = {
  argon2id: "Argon2id",
  bcrypt: "Bcrypt",
  scrypt: "Scrypt",
  pbkdf2: "PBKDF2",
}

const STRENGTH_SCORES = [0, 1, 2, 3, 4] as const

function isStrengthScore(score: number): score is (typeof STRENGTH_SCORES)[number] {
  return (STRENGTH_SCORES as readonly number[]).includes(score)
}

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

// The on/off state was carried by icon shape and colour alone, which a screen
// reader announces as just the label — "Uppercase" reads identically whether the
// rule is enforced or not. The state is now in the accessible name.
function BoolBadge({ value, label }: { value: boolean; label: string }) {
  const { t } = useTranslation()
  return (
    <Badge
      variant="secondary"
      className={value ? "gap-1 border-success/30 bg-success-subtle text-success-text" : "gap-1"}
    >
      {value ? <Check className="size-3" aria-hidden="true" /> : <X className="size-3" aria-hidden="true" />}
      {label}
      <span className="sr-only">{value ? t("security.passwordPolicy.badges.required") : t("security.passwordPolicy.badges.notRequired")}</span>
    </Badge>
  )
}

export default function PasswordPolicyPage({ standalone = true }: { standalone?: boolean }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const canConfigure = useCan("security-setting:update")

  // Uses the shared hook rather than an inline useQuery. The inline version
  // duplicated the query key as a string literal, so it only stayed in sync with
  // passwordPoliciesKeys.detail() — and therefore only got invalidated after a
  // save — by coincidence.
  const { data, isLoading, isError } = usePasswordPolicies()

  const configureUrl = `/security/password/configure`

  const content = (
    <>
      {isLoading && <SettingsViewSkeleton />}

      {isError && !isLoading && (
        <Card>
          <CardContent className="py-12 text-center text-sm text-destructive">
            {t("security.passwordPolicy.loadFailed")}
          </CardContent>
        </Card>
      )}

      {!isLoading && data && (
        <Card>
          <CardContent>
            <div className="flex flex-col gap-4 sm:flex-row sm:items-start sm:justify-between">
              <div className="flex min-w-0 items-center gap-4">
                <div className="flex size-14 shrink-0 items-center justify-center rounded-xl bg-primary/10 text-primary">
                  <KeyRound className="size-6" />
                </div>
                <div className="min-w-0 space-y-1">
                  <h1 className="text-lg font-semibold tracking-tight">{t("security.passwordPolicy.title")}</h1>
                  <div className="flex flex-wrap items-center gap-2">
                    <BoolBadge value={data.require_uppercase} label={t("security.passwordPolicy.badges.uppercase")} />
                    <BoolBadge value={data.require_lowercase} label={t("security.passwordPolicy.badges.lowercase")} />
                    <BoolBadge value={data.require_number} label={t("security.passwordPolicy.badges.number")} />
                    <BoolBadge value={data.require_symbol} label={t("security.passwordPolicy.badges.symbol")} />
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
                {t("security.passwordPolicy.configure")}
              </Button>
              )}
            </div>

            <Separator className="my-5" />
            <SectionLabel>{t("security.passwordPolicy.sections.complexity")}</SectionLabel>
            <div className="mt-3 grid grid-cols-1 gap-x-8 gap-y-4 sm:grid-cols-2 lg:grid-cols-3">
              <Attr icon={Hash} label={t("security.passwordPolicy.attrs.minLength")} value={t("security.passwordPolicy.values.characters", { count: data.min_length })} />
              <Attr icon={Hash} label={t("security.passwordPolicy.attrs.maxLength")} value={t("security.passwordPolicy.values.characters", { count: data.max_length })} />
              <Attr icon={Shield} label={t("security.passwordPolicy.attrs.minStrength")} value={isStrengthScore(data.min_strength_score) ? t(`security.passwordPolicy.strength.${data.min_strength_score}`) : String(data.min_strength_score)} />
            </div>

            <Separator className="my-5" />
            <SectionLabel>{t("security.passwordPolicy.sections.breach")}</SectionLabel>
            <div className="mt-3 grid grid-cols-1 gap-x-8 gap-y-4 sm:grid-cols-2 lg:grid-cols-3">
              <Attr icon={data.reject_common_passwords ? Check : X} label={t("security.passwordPolicy.attrs.commonPasswords")} value={data.reject_common_passwords ? t("security.passwordPolicy.values.rejected") : t("security.passwordPolicy.values.allowed")} />
              <Attr icon={data.check_hibp ? Check : X} label={t("security.passwordPolicy.attrs.hibp")} value={data.check_hibp ? t("security.passwordPolicy.values.enabled") : t("security.passwordPolicy.values.disabled")} />
              <Attr icon={Hash} label={t("security.passwordPolicy.attrs.historyCount")} value={data.password_history_count > 0 ? t("security.passwordPolicy.values.passwords", { count: data.password_history_count }) : t("security.passwordPolicy.values.disabled")} />
            </div>

            <Separator className="my-5" />
            <SectionLabel>{t("security.passwordPolicy.sections.expiry")}</SectionLabel>
            <div className="mt-3 grid grid-cols-1 gap-x-8 gap-y-4 sm:grid-cols-2 lg:grid-cols-3">
              <Attr icon={Clock} label={t("security.passwordPolicy.attrs.maxAge")} value={data.max_age_days > 0 ? t("security.passwordPolicy.values.days", { count: data.max_age_days }) : t("security.passwordPolicy.values.neverExpires")} />
              <Attr icon={Clock} label={t("security.passwordPolicy.attrs.tempValidity")} value={t("security.passwordPolicy.values.hours", { count: data.temporary_password_validity_hours })} />
              <Attr icon={KeyRound} label={t("security.passwordPolicy.attrs.hashAlgorithm")} value={HASH_LABELS[data.hash_algorithm] ?? data.hash_algorithm} />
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
          title={t("security.passwordPolicy.title")}
          description={t("security.passwordPolicy.description")}
        />
        {content}
      </div>
    </DetailsContainer>
  )
}
