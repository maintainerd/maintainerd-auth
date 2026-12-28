import {
  ShieldCheck,
  Key,
  Smartphone,
  MessageSquare,
  Mail,
  RefreshCw,
  ShieldOff,
  Clock,
  Calendar,
} from "lucide-react"
import type { LucideIcon } from "lucide-react"
import { useTranslation } from "react-i18next"
import { InformationCard } from "@/components/card"
import { StatusBadge } from "@/components/details"
import { RowActions, type RowActionItem } from "@/components/data-table"
import { useUserMFA, useResetUserMfa, useResetUserMfaMethod } from "@/hooks/useUsers"
import { useCan } from "@/hooks/useAccess"
import { USER_MFA_RESET } from "@/lib/access"
import { useToast } from "@/hooks/useToast"
import { formatDateTime } from "@/lib/format"
import type { UserMfaMethod } from "@/services/api/users"
import type { UserMFAWebAuthnKey } from "@/services/api/users/types"
import { ListSkeleton } from "@maintainerd/maintainerd-ui"

interface UserMFAProps {
  userId: string
}

const formatDate = (value?: string | null) => formatDateTime(value, "dateTime")

/** A compact section heading used to group rows within the card. */
function SectionLabel({ children }: { children: React.ReactNode }) {
  return (
    <p className="text-xs font-medium uppercase tracking-wide text-muted-foreground">{children}</p>
  )
}

interface MethodRowProps {
  icon: LucideIcon
  title: string
  description: string
  enabled: boolean
  actions?: RowActionItem[]
}

/** A single MFA method, rendered as a full-width status row. */
function MethodRow({ icon: Icon, title, description, enabled, actions }: MethodRowProps) {
  return (
    <div data-md-listing-item className="flex items-center justify-between gap-3 rounded-lg border p-4">
      <div className="flex min-w-0 items-center gap-3">
        <div data-md-listing-icon className="flex size-9 shrink-0 items-center justify-center rounded-lg bg-muted text-muted-foreground">
          <Icon className="size-4" />
        </div>
        <div className="min-w-0">
          <p className="text-sm font-medium">{title}</p>
          <p className="mt-0.5 text-sm text-muted-foreground">{description}</p>
        </div>
      </div>
      <div className="flex shrink-0 items-center gap-1">
        <StatusBadge status={enabled ? "enabled" : "disabled"} />
        {enabled && actions && actions.length > 0 && <RowActions items={actions} />}
      </div>
    </div>
  )
}

export function UserMFA({ userId }: UserMFAProps) {
  const { t } = useTranslation()
  const { data, isLoading, isError } = useUserMFA(userId)
  const mayReset = useCan(USER_MFA_RESET)
  const { showSuccess, showError } = useToast()
  const resetMfaMutation = useResetUserMfa()
  const resetMethodMutation = useResetUserMfaMethod()

  const handleReset = async () => {
    try {
      await resetMfaMutation.mutateAsync(userId)
      showSuccess(t("users.mfa.resetAllDone"))
    } catch (error) {
      showError(error)
    }
  }

  const resetAllActions: RowActionItem[] = !mayReset ? [] : [
    {
      key: "reset-mfa",
      label: t("users.mfa.resetAll"),
      icon: ShieldOff,
      destructive: true,
      onSelect: handleReset,
      confirm: {
        title: t("users.mfa.resetAll"),
        description: t("users.mfa.resetAllDescription"),
        confirmText: t("users.mfa.resetAll"),
      },
    },
  ]

  // Per-method reset (e.g. wipe a lost phone's TOTP while leaving a passkey).
  // RowActions handles the confirmation step before this runs.
  const resetMethod = async (method: UserMfaMethod, label: string) => {
    try {
      await resetMethodMutation.mutateAsync({ userId, method })
      showSuccess(t("users.mfa.resetMethodDone", { method: label }))
    } catch (error) {
      showError(error)
    }
  }

  const resetAction = (method: UserMfaMethod, label: string): RowActionItem[] => !mayReset ? [] : [
    {
      key: "reset",
      label: t("users.mfa.resetMethod", { method: label }),
      icon: ShieldOff,
      destructive: true,
      onSelect: () => resetMethod(method, label),
      confirm: {
        title: t("users.mfa.resetMethod", { method: label }),
        description: t("users.mfa.resetMethodDescription", { method: label }),
        confirmText: t("users.mfa.resetMethodConfirm"),
      },
    },
  ]

  const hasAnyMfa =
    !!data && (data.is_totp_enabled || data.is_webauthn_enabled || data.is_sms_enabled || data.is_email_otp_enabled)
  const passkeys = data?.webauthn_keys ?? []

  return (
    <InformationCard
      title={t("users.mfa.title")}
      description={t("users.mfa.description")}
      icon={ShieldCheck}
      action={hasAnyMfa ? <RowActions items={resetAllActions} variant="header" /> : undefined}
    >
      {isLoading && <ListSkeleton label={t("components.loadingScreen.loading")} />}

      {isError && (
        <p className="py-8 text-center text-sm text-destructive">
          {t("users.mfa.loadFailed")}
        </p>
      )}

      {data && (
        <div className="space-y-6">
          {/* Methods */}
          <section className="space-y-3">
            <SectionLabel>{t("users.mfa.methodsHeading")}</SectionLabel>
            <div className="space-y-3">
              <MethodRow
                icon={Smartphone}
                title={t("users.mfa.methods.totp")}
                description={t("users.mfa.methods.totpDescription")}
                enabled={data.is_totp_enabled}
                actions={resetAction("totp", t("users.mfa.methods.totp"))}
              />
              <MethodRow
                icon={MessageSquare}
                title={t("users.mfa.methods.sms")}
                description={t("users.mfa.methods.smsDescription")}
                enabled={data.is_sms_enabled}
                actions={resetAction("sms", t("users.mfa.methods.sms"))}
              />
              <MethodRow
                icon={Mail}
                title={t("users.mfa.methods.emailOtp")}
                description={t("users.mfa.methods.emailOtpDescription")}
                enabled={data.is_email_otp_enabled}
                actions={resetAction("email_otp", t("users.mfa.methods.emailOtp"))}
              />
              <MethodRow
                icon={Key}
                title={t("users.mfa.methods.passkeys")}
                description={t("users.mfa.methods.passkeysDescription")}
                enabled={data.is_webauthn_enabled}
                actions={resetAction("webauthn", t("users.mfa.methods.passkeys"))}
              />
              <MethodRow
                icon={RefreshCw}
                title={t("users.mfa.methods.backupCodes")}
                description={
                  data.backup_codes_count > 0
                    ? t("users.mfa.methods.backupCodesRemaining", { count: data.backup_codes_count })
                    : t("users.mfa.methods.backupCodesDescription")
                }
                enabled={data.backup_codes_count > 0}
                actions={resetAction("backup_code", t("users.mfa.methods.backupCodes"))}
              />
            </div>
          </section>

          {/* Registered passkeys */}
          {passkeys.length > 0 && (
            <section className="space-y-3">
              <div className="flex items-center gap-2">
                <SectionLabel>{t("users.mfa.registeredPasskeys")}</SectionLabel>
                <span className="inline-flex h-5 min-w-5 items-center justify-center rounded-full bg-muted px-1.5 text-xs font-medium text-muted-foreground">
                  {passkeys.length}
                </span>
              </div>
              <div className="space-y-3">
                {passkeys.map((key: UserMFAWebAuthnKey) => (
                  <div
                    data-md-listing-item
                    key={key.credential_id}
                    className="flex items-start gap-3 rounded-lg border p-4"
                  >
                    <div data-md-listing-icon className="flex size-9 shrink-0 items-center justify-center rounded-lg bg-muted text-muted-foreground">
                      <Key className="size-4" />
                    </div>
                      <div className="min-w-0 space-y-1">
                        <p className="break-words text-sm font-medium">{key.name}</p>
                      <div data-md-listing-meta className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
                        {key.transport && key.transport.length > 0 && (
                          <span className="capitalize">{key.transport.split(",").join(", ")}</span>
                        )}
                        <span className="inline-flex items-center gap-1">
                          <Clock className="size-3" />
                          {t("users.mfa.lastUsed", { date: formatDate(key.last_used_at) })}
                        </span>
                        <span className="inline-flex items-center gap-1">
                          <Calendar className="size-3" />
                          {t("users.mfa.added", { date: formatDate(key.created_at) })}
                        </span>
                      </div>
                    </div>
                  </div>
                ))}
              </div>
            </section>
          )}

          {data.mfa_enabled_at && (
            <p className="flex items-center gap-1.5 border-t pt-4 text-xs text-muted-foreground">
              <Calendar className="size-3" />
              {t("users.mfa.enabledOn", { date: formatDate(data.mfa_enabled_at) })}
            </p>
          )}
        </div>
      )}

    </InformationCard>
  )
}
