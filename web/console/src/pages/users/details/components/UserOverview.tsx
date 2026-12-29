import type { ComponentType, ReactNode } from "react"
import { Key, KeyRound, Mail, MessageSquare, Monitor, RefreshCw, Shield, Smartphone } from "lucide-react"
import { useTranslation } from "react-i18next"
import { Link } from "react-router-dom"
import { Card, CardContent, ListSkeleton } from "@maintainerd/maintainerd-ui"
import { formatUserAgent } from "@maintainerd/auth-platform/lib/userAgent"
import { InlineAction, type RowActionItem } from "@/components/data-table"
import { useForcePasswordChange, useUserIdentities, useUserMFA, useUserRoles, useUserSessions } from "@/hooks/useUsers"
import { useUserAccess } from "@/hooks/useAccess"
import { useToast } from "@/hooks/useToast"
import { formatDateTime } from "@/lib/format"
import type { User } from "@/services/api/users/types"
import { useMfaActions } from "./useMfaActions"
import { useSessionActions } from "./useSessionActions"
import { useUserName } from "./useUserName"

/** The provider name of accounts that sign in here with a password. */
const LOCAL_PROVIDER = "maintainerd"
/** More than this is a list to work with, which is what the tab is for. */
const SHOWN = 5

function Section({ title, action, isLoading, failed, children }: {
  title: string
  action?: ReactNode
  isLoading: boolean
  /** Set when the section could not be read; the message to show. */
  failed?: string
  children: ReactNode
}) {
  const { t } = useTranslation()
  return (
    <Card>
      <CardContent>
        <div className="mb-3.5 flex min-h-9 flex-wrap items-center justify-between gap-3">
          <h2 className="text-base font-semibold">{title}</h2>
          {action}
        </div>
        {isLoading ? <ListSkeleton label={t("components.loadingScreen.loading")} /> : failed ? <p className="py-4 text-sm text-destructive">{failed}</p> : children}
      </CardContent>
    </Card>
  )
}

function Line({ icon: Icon, title, description, action }: {
  icon: ComponentType<{ className?: string }>
  title: ReactNode
  description?: ReactNode
  action?: ReactNode
}) {
  return (
    <li className="flex flex-wrap items-center gap-x-4 gap-y-1.5 border-t py-3.5 last:pb-0 sm:flex-nowrap">
      <div data-md-listing-icon className="flex size-9 shrink-0 items-center justify-center rounded-lg bg-muted text-muted-foreground">
        <Icon className="size-4" />
      </div>
      <div className="min-w-[calc(100%-3.5rem)] flex-1 sm:min-w-0">
        <p className="text-sm font-medium [overflow-wrap:anywhere]">{title}</p>
        {description && <p className="text-xs text-muted-foreground [overflow-wrap:anywhere]">{description}</p>}
      </div>
      {action && <div className="ml-13 sm:ml-0">{action}</div>}
    </li>
  )
}

/** The first tab of a user: how they sign in, where they are signed in, and what they may do (UIX-378). */
export function UserOverview({ user, userId, onOpenTab }: { user: User; userId: string; onOpenTab: (tab: string) => void }) {
  const { t } = useTranslation()
  const { showSuccess, showError } = useToast()
  const { canUpdate } = useUserAccess(userId)
  const identities = useUserIdentities(userId, { page: 1, limit: 10 })
  const mfa = useUserMFA(userId)
  const sessions = useUserSessions(userId)
  const roles = useUserRoles(userId, { page: 1, limit: 10 })
  const { resetAction } = useMfaActions(userId)
  const { revokeAllActions, sessionActions } = useSessionActions(userId)
  const forcePassword = useForcePasswordChange()

  const { first: name } = useUserName(user, userId)
  const forcePasswordAction: RowActionItem | undefined = canUpdate
    ? {
        key: "force-password",
        label: t("users.header.forcePasswordChange"),
        icon: KeyRound,
        onSelect: async () => {
          try {
            await forcePassword.mutateAsync(userId)
            showSuccess(t("users.header.passwordChangeForced"))
          } catch (error) {
            showError(error)
          }
        },
        confirm: {
          title: t("users.header.forcePasswordChange"),
          description: t("users.header.forcePasswordDescription"),
          confirmText: t("users.header.forcePasswordConfirm"),
        },
      }
    : undefined

  const methods = mfa.data
    ? ([
        { key: "totp", on: mfa.data.is_totp_enabled, icon: Smartphone, title: t("users.mfa.methods.totp"), description: t("users.mfa.methods.totpDescription") },
        { key: "sms", on: mfa.data.is_sms_enabled, icon: MessageSquare, title: t("users.mfa.methods.sms"), description: t("users.mfa.methods.smsDescription") },
        { key: "email_otp", on: mfa.data.is_email_otp_enabled, icon: Mail, title: t("users.mfa.methods.emailOtp"), description: t("users.mfa.methods.emailOtpDescription") },
        { key: "webauthn", on: mfa.data.is_webauthn_enabled, icon: Key, title: t("users.mfa.methods.passkeys"), description: (mfa.data.webauthn_keys ?? []).map((key) => key.name).join(", ") || t("users.mfa.methods.passkeysDescription") },
        { key: "backup_code", on: mfa.data.backup_codes_count > 0, icon: RefreshCw, title: t("users.mfa.methods.backupCodes"), description: t("users.mfa.methods.backupCodesRemaining", { count: mfa.data.backup_codes_count }) },
      ] as const).filter((method) => method.on)
    : []
  const identityRows = identities.data?.rows ?? []
  const sessionRows = sessions.data ?? []
  const roleRows = roles.data?.rows ?? []

  return (
    <div className="flex flex-col gap-5">
      <Section
        title={t("users.overview.signsIn", { name })}
        isLoading={identities.isLoading || mfa.isLoading}
        failed={identities.isError && mfa.isError ? t("users.identities.loadFailed") : undefined}
      >
        <ul>
          {identityRows.map((identity) =>
            identity.provider === LOCAL_PROVIDER ? (
              <Line
                key={identity.user_identity_id}
                icon={KeyRound}
                title={t("users.overview.password")}
                description={t("users.overview.passwordDescription")}
                action={<InlineAction item={forcePasswordAction} />}
              />
            ) : (
              <Line
                key={identity.user_identity_id}
                icon={KeyRound}
                title={identity.identity_provider_name || <span className="capitalize">{identity.provider}</span>}
                description={t("users.identities.connected", { date: formatDateTime(identity.created_at, "dateTime") })}
              />
            ),
          )}
          {methods.map((method) => (
            <Line
              key={method.key}
              icon={method.icon}
              title={method.title}
              description={method.description}
              action={<InlineAction item={resetAction(method.key, method.title)[0]} label={t("users.overview.reset")} />}
            />
          ))}
          {mfa.data && methods.length === 0 && (
            <Line icon={Smartphone} title={t("users.overview.noSecondFactor")} description={t("users.overview.noSecondFactorDescription")} />
          )}
        </ul>
      </Section>

      <Section
        title={sessions.data ? t("users.overview.signedInOn", { count: sessionRows.length }) : t("users.sessions.title")}
        isLoading={sessions.isLoading}
        failed={sessions.isError ? t("users.sessions.loadFailed") : undefined}
        action={sessionRows.length > 0 ? <InlineAction variant="outline" item={revokeAllActions[0]} label={t("users.overview.signOutEverywhere")} /> : undefined}
      >
        <ul>
          {sessionRows.slice(0, SHOWN).map((session) => {
            const device = session.user_agent ? formatUserAgent(session.user_agent) : t("users.sessions.unknownDevice")
            return (
              <Line
                key={session.session_id}
                icon={/iPhone|iPad|Android/.test(session.user_agent ?? "") ? Smartphone : Monitor}
                title={device}
                description={t("users.overview.sessionDescription", { address: session.ip_address || t("users.overview.unknownAddress"), date: formatDateTime(session.created_at, "dateTime") })}
                action={<InlineAction item={sessionActions(session)[0]} label={t("users.overview.signOut")} />}
              />
            )
          })}
        </ul>
        {sessionRows.length > SHOWN && (
          <button type="button" onClick={() => onOpenTab("sessions")} className="mt-3 text-sm font-medium text-primary hover:underline">
            {t("users.overview.showAll", { count: sessionRows.length })}
          </button>
        )}
      </Section>

      <Section
        title={t("users.details.tabs.roles")}
        isLoading={roles.isLoading}
        failed={roles.isError ? t("users.roles.loadFailed") : undefined}
        action={
          <button type="button" onClick={() => onOpenTab("roles")} className="text-sm font-medium text-primary hover:underline">
            {t("users.overview.openRoles")}
          </button>
        }
      >
        {roleRows.length === 0 ? (
          <p className="text-sm text-muted-foreground">{t("users.roles.emptyDescription")}</p>
        ) : (
          <ul>
            {roleRows.map((role) => (
              <Line
                key={role.role_id}
                icon={Shield}
                title={<Link to={`/roles/${role.role_id}`} className="hover:underline">{role.name}</Link>}
                description={role.description}
              />
            ))}
          </ul>
        )}
      </Section>
    </div>
  )
}
