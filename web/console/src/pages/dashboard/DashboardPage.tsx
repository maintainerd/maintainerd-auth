import type { LucideIcon } from "lucide-react"
import { useTranslation } from "react-i18next"
import {
  Button,
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  Alert,
  AlertDescription,
  Skeleton,
} from "@maintainerd/maintainerd-ui"
import { CardTitle } from "@/components/card/CardTitle"
import {
  Users,
  Shield,
  ShieldCheck,
  ShieldAlert,
  Server,
  KeyRound,
  Layers,
  Settings,
  Lock,
  Clock,
  Globe,
  Activity,
  CheckCircle,
  BookOpen,
  ChevronRight,
} from "lucide-react"
import { useNavigate } from "react-router-dom"
import { useTenant } from "@/hooks/useTenant"
import { openIdentityAccount } from "@/lib/identityAccountUrl"
import { useMfaStatus } from "@/hooks/useMfaStatus"
import { DetailsContainer } from "@/components/container"
import { RecentActivityCard } from "./components/RecentActivityCard"
import { useDashboardSummary } from "@/hooks/useDashboard"
import { useAuthEventCount } from "@/hooks/useAuthEvents"
import { useCan, useCanAccess } from "@/hooks/useAccess"
import { formatNumber } from "@/lib/format"

const fmt = (n: number) => formatNumber(n)

const QUICK_ACTIONS = [
  { icon: Users, key: "usersRoles", to: "/users" },
  { icon: Shield, key: "securityPolicies", to: "/security" },
  { icon: Server, key: "servicesApis", to: "/services" },
  { icon: KeyRound, key: "identityProviders", to: "/providers/identity" },
] as const

// Security areas that exist in the backend (/security-settings/*, /ip-restriction-rules)
// AND have a built console page.
const SECURITY_LINKS = [
  { key: "mfa", icon: ShieldCheck, to: "/security?tab=mfa" },
  { key: "password", icon: Lock, to: "/security?tab=password" },
  { key: "sessions", icon: Clock, to: "/security?tab=sessions" },
  { key: "threat", icon: ShieldAlert, to: "/security?tab=threat" },
  { key: "ipRestrictions", icon: Globe, to: "/security?tab=ip-restrictions" },
] as const

// Shared icon-tile + chevron row used by both Quick Actions and Security, so the
// two sections stay visually identical.
function NavRow({
  icon: Icon,
  title,
  desc,
  onClick,
}: {
  icon: LucideIcon
  title: string
  desc: string
  onClick: () => void
}) {
  return (
    <button
      type="button"
      data-md-option-card
      onClick={onClick}
      className="flex items-center justify-between rounded-lg border bg-card p-3 text-left transition-colors hover:border-border hover:bg-accent"
    >
      <div className="flex items-center gap-3">
        <div className="flex size-9 shrink-0 items-center justify-center rounded-lg bg-muted text-muted-foreground">
          <Icon className="size-5" />
        </div>
        <div className="space-y-0.5">
          <div className="font-medium">{title}</div>
          <div className="text-sm text-muted-foreground">{desc}</div>
        </div>
      </div>
      <ChevronRight className="size-4 shrink-0 text-muted-foreground" />
    </button>
  )
}

// Reflects the account's MFA posture on the dashboard. When no second factor is
// active it shows an action-oriented amber prompt (securing the account reads as
// a required onboarding step); once a factor is enrolled it collapses to a quiet
// green confirmation rather than a loud banner, so the "secure" state stays calm
// and the prompt only shouts when action is actually needed.
function MfaStatusBanner({ onSetup }: { onSetup: () => void }) {
  const { t } = useTranslation()
  const { data, isLoading, isError } = useMfaStatus()
  if (isLoading || isError || !data) return null

  const active = (data.is_totp_enabled ? 1 : 0) + (data.is_sms_available ? 1 : 0) + ((data.webauthn_keys?.length ?? 0) > 0 ? 1 : 0)

  if (active > 0) {
    return (
      <Alert>
        <ShieldCheck className="size-4" style={{ color: "#10b981" }} />
        <AlertDescription>
          <p className="text-sm font-medium">{t("dashboard.mfaBanner.enabled")}</p>
        </AlertDescription>
      </Alert>
    )
  }

  return (
    <Card className="border-warning/30 bg-warning-subtle">
      <CardContent className="flex flex-col gap-4 p-5 sm:flex-row sm:items-center sm:justify-between">
        <div className="flex items-start gap-3">
          <div className="flex size-10 shrink-0 items-center justify-center rounded-lg bg-warning-subtle text-warning-text">
            <ShieldAlert className="size-5" />
          </div>
          <div className="space-y-0.5">
            <p className="font-medium">{t("dashboard.mfaBanner.title")}</p>
            <p className="text-sm text-muted-foreground">
              {t("dashboard.mfaBanner.description")}
            </p>
          </div>
        </div>
        <Button onClick={onSetup} className="shrink-0 self-start sm:self-auto">
          <ShieldCheck className="mr-2 size-4" />
          {t("dashboard.mfaBanner.setup")}
        </Button>
      </CardContent>
    </Card>
  )
}

const DashboardPage = () => {
  const { t } = useTranslation()
  const navigate = useNavigate()
  // The tiles come from GET /dashboard/summary (tenant:read) and the feed from
  // GET /auth-events (auth_event:read): a role without the permission is not asked,
  // and not shown an error for data it was never meant to see (UIX-258).
  const canReadSummary = useCan("tenant:read")
  const { data: summary, isLoading, isError } = useDashboardSummary(canReadSummary)
  // Lockouts to date, beside the 24h failures (GET /auth-events/count). An
  // empty type keeps the query off for an admin who cannot read auth events.
  const canReadAuthEvents = useCan("auth_event:read")
  const { data: lockouts } = useAuthEventCount(canReadAuthEvents ? "authn_login_lock" : "")

  // Links to pages the role cannot open are left out, like in the sidebar (UIX-337).
  const canOpen = useCanAccess()
  const quickActions = QUICK_ACTIONS.filter((action) => canOpen(action.to))
  const canCreateClient = canOpen("/clients/create")
  const canOpenSecurity = canOpen("/security")

  const to = (path: string) => navigate(`${path}`)
  const tenantIdentityUrl = useTenant().identityUrl

  const stats = [
    {
      label: t("dashboard.stats.users.label"),
      value: summary ? fmt(summary.users.total) : undefined,
      detail: summary ? t("dashboard.stats.users.detail", { active: fmt(summary.users.active), pending: fmt(summary.users.pending) }) : undefined,
      icon: Users,
    },
    {
      label: t("dashboard.stats.applications.label"),
      value: summary ? fmt(summary.clients.total) : undefined,
      detail: summary ? t("dashboard.stats.applications.detail", { active: fmt(summary.clients.active) }) : undefined,
      icon: Layers,
    },
    {
      label: t("dashboard.stats.signIns.label"),
      value: summary ? fmt(summary.recent_logins_24h) : undefined,
      detail: summary ? t("dashboard.stats.signIns.detail") : undefined,
      icon: Activity,
    },
    {
      label: t("dashboard.stats.failedSignIns.label"),
      value: summary ? fmt(summary.failed_logins_24h) : undefined,
      detail: summary
        ? lockouts !== undefined
          ? t("dashboard.stats.failedSignIns.lockouts", { count: lockouts })
          : t("dashboard.stats.failedSignIns.detail")
        : undefined,
      icon: ShieldAlert,
    },
  ]

  return (
    <DetailsContainer>
      <div className="flex flex-col gap-6">
      {/* Header */}
      <div className="flex flex-col gap-1">
        <h1 className="text-2xl font-semibold tracking-tight">{t("dashboard.page.title")}</h1>
        <p className="text-sm text-muted-foreground">
          {t("dashboard.page.description")}
        </p>
      </div>

      {/* MFA status — amber prompt until a factor is enrolled, then a quiet green confirmation */}
      {/* MFA enrolment lives in the identity app; this banner sends the admin
          there rather than to a second copy of the same screens. */}
      <MfaStatusBanner onSetup={() => openIdentityAccount(tenantIdentityUrl, "mfa")} />

      {/* KPI stats */}
      {canReadSummary && (
      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        {stats.map((stat) => (
          <Card key={stat.label} className="py-0">
            <CardContent className="flex items-center justify-between p-5">
              <div className="space-y-1">
                <p className="text-sm text-muted-foreground">{stat.label}</p>
                {/* Without the isError arm these tiles spin forever on a failed fetch:
                  retries exhaust, isLoading goes false, but summary stays
                  undefined so stat.value never resolves. */}
              {isError ? (
                <span className="text-sm text-destructive">{t("dashboard.stats.unavailable")}</span>
              ) : isLoading || stat.value === undefined ? (
                  <Skeleton className="h-8 w-16" />
                ) : (
                  <p className="text-2xl font-semibold tracking-tight">{stat.value}</p>
                )}
                {stat.detail && (
                  <p className="text-xs text-muted-foreground">{stat.detail}</p>
                )}
              </div>
              <div className="flex size-10 items-center justify-center rounded-xl bg-muted text-muted-foreground">
                <stat.icon className="size-5" />
              </div>
            </CardContent>
          </Card>
        ))}
      </div>
      )}

      {/* Quick Actions */}
      {quickActions.length > 0 && (
      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-base">
            <Settings className="h-4 w-4" />
            {t("dashboard.quickActions.title")}
          </CardTitle>
          <CardDescription>
            {t("dashboard.quickActions.description")}
          </CardDescription>
        </CardHeader>
        <CardContent>
          <div className="grid gap-3 sm:grid-cols-2">
            {quickActions.map((action) => (
              <NavRow
                key={action.key}
                icon={action.icon}
                title={t(`dashboard.quickActions.items.${action.key}.title`)}
                desc={t(`dashboard.quickActions.items.${action.key}.description`)}
                onClick={() => to(action.to)}
              />
            ))}
          </div>
        </CardContent>
      </Card>
      )}

      {/* Integration Guide */}
      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-base">
            <BookOpen className="h-4 w-4" />
            {t("dashboard.applicationAccess.title")}
          </CardTitle>
          <CardDescription>
            {t("dashboard.applicationAccess.description")}
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="grid gap-3 sm:grid-cols-2">
            <div data-md-listing-nested className="flex items-center justify-between rounded-lg border p-3">
              <div className="space-y-1">
                <div className="font-medium">{t("dashboard.applicationAccess.oidc.title")}</div>
                <div className="text-sm text-muted-foreground">{t("dashboard.applicationAccess.oidc.description")}</div>
              </div>
              <CheckCircle className="h-5 w-5 text-muted-foreground" />
            </div>

            <div data-md-listing-nested className="flex items-center justify-between rounded-lg border p-3">
              <div className="space-y-1">
                <div className="font-medium">{t("dashboard.applicationAccess.rest.title")}</div>
                <div className="text-sm text-muted-foreground">{t("dashboard.applicationAccess.rest.description")}</div>
              </div>
              <CheckCircle className="h-5 w-5 text-muted-foreground" />
            </div>
          </div>

          {canCreateClient && (
            <div className="flex flex-wrap gap-3 pt-2">
              <Button onClick={() => to("/clients/create")}>
                {t("dashboard.applicationAccess.createClient")}
              </Button>
            </div>
          )}
        </CardContent>
      </Card>

      {/* Security */}
      {canOpenSecurity && (
      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-base">
            <Shield className="h-4 w-4" />
            {t("dashboard.security.title")}
          </CardTitle>
          <CardDescription>
            {t("dashboard.security.description")}
          </CardDescription>
        </CardHeader>
        <CardContent>
          <div className="grid gap-3 sm:grid-cols-2">
            {SECURITY_LINKS.map((item) => (
              <NavRow
                key={item.key}
                icon={item.icon}
                title={t(`dashboard.security.items.${item.key}.title`)}
                desc={t(`dashboard.security.items.${item.key}.description`)}
                onClick={() => to(item.to)}
              />
            ))}
          </div>
        </CardContent>
      </Card>
      )}

      {/* Recent activity — latest tenant auth-events; supporting context, kept below the setup actions */}
      {canReadAuthEvents && <RecentActivityCard onViewAll={() => to("/monitoring?tab=logs")} />}
      </div>
    </DetailsContainer>
  )
}

export default DashboardPage
