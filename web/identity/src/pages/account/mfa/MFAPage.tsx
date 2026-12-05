import { useState } from "react"
import { useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import type { LucideIcon } from "lucide-react"
import {
  ShieldCheck, ShieldAlert, ShieldOff, Smartphone, MessageSquare, Mail, Key, KeyRound, ChevronRight,
} from "lucide-react"
import { Button } from "@/components/ui/button"
import { Card, CardContent } from "@/components/ui/card"
import { ListingItemIcon } from "@/components/details/ListingItemCard"
import { Separator } from "@/components/ui/separator"
import AccountLayout from "@/components/layout/AccountLayout"
import { useToast } from "@/hooks/useToast"
import { cn } from "@/lib/utils"
import { fetchMFAStatus, resetAllMFA } from "@/services/api/mfa"
import { ConfirmRemoveDialog } from "./MfaShell"
import { Skeleton } from "@/components/ui/skeleton"

export default function MFAPage() {
  const navigate = useNavigate()
  const { t } = useTranslation()
  const { data, isLoading, isError } = useQuery({ queryKey: ["mfa", "status"], queryFn: fetchMFAStatus })

  if (isLoading) {
    return (
      <AccountLayout title={t("mfa.shell.title")}>
        <MFAHubSkeleton />
      </AccountLayout>
    )
  }

  // Without this, a failed status fetch falls through with every flag defaulting
  // to false — the page then states as fact that the account has no protection,
  // which is a security claim we have not actually verified.
  if (isError) {
    return (
      <AccountLayout title={t("mfa.shell.title")}>
        <p className="py-12 text-center text-sm text-destructive">
          {t("mfa.overview.loadError")}
        </p>
      </AccountLayout>
    )
  }

  const totpOn = data?.is_totp_enabled ?? false
  const smsOn = data?.is_sms_available ?? false
  const emailOn = data?.is_email_otp_available ?? false
  const passkeyCount = data?.webauthn_keys?.length ?? 0
  const passkeyOn = (data?.is_webauthn_enabled ?? false) || passkeyCount > 0
  const activeCount = [totpOn, smsOn, emailOn, passkeyOn].filter(Boolean).length
  const isProtected = activeCount > 0
  const backupCount = data?.backup_codes_count ?? 0

  // Which factors this tenant permits. A method the tenant disabled is hidden
  // rather than shown-and-refused: walking someone through an enrolment that
  // fails at the last step reads as a bug, not a policy.
  //
  // A factor the user has ALREADY enrolled stays visible even if the tenant has
  // since disabled it — otherwise the row they need in order to remove it
  // disappears, stranding a credential on their account with no way to reach it.
  const allowed = new Set(data?.allowed_methods ?? [])
  const canShow = (method: string, enrolled: boolean) => allowed.has(method) || enrolled

  return (
    <AccountLayout title={t("mfa.shell.title")}>
      <p className="-mt-4 mb-6 text-muted-foreground">
        {t("mfa.overview.intro")}
      </p>

      <div className="space-y-6">
        {/* Security status */}
        <Card data-md-listing-item className="auth-security-panel">
          <CardContent className="flex items-center gap-4">
            <ListingItemIcon className="size-11 rounded-full">
              {isProtected
                ? <ShieldCheck className="size-6 text-success-text" />
                : <ShieldAlert className="size-6 text-warning-text" />}
            </ListingItemIcon>
            <div className="min-w-0 flex-1">
              <p className="text-sm font-semibold">
                {isProtected ? t("mfa.overview.protected") : t("mfa.overview.notProtected")}
              </p>
              <p className="mt-0.5 text-sm text-muted-foreground">
                {isProtected
                  ? t("mfa.overview.activeMethods", { count: activeCount })
                  : t("mfa.overview.enableOne")}
              </p>
            </div>
          </CardContent>
        </Card>

        {/* Authentication methods */}
        <div>
          <h2 className="mb-2 px-1 text-sm font-medium text-muted-foreground">{t("mfa.overview.methodsHeading")}</h2>
          <Card className="overflow-hidden py-0">
            <CardContent className="p-0">
              {canShow("totp", totpOn) && (
              <MethodRow
                icon={Smartphone}
                title={t("mfa.overview.totpTitle")}
                description={t("mfa.overview.totpDescription")}
                active={totpOn}
                onClick={() => navigate("/account/mfa/totp")}
              />
              )}
              {canShow("sms", smsOn) && (<>
              <Separator />
              <MethodRow
                icon={MessageSquare}
                title={t("mfa.overview.smsTitle")}
                description={t("mfa.overview.smsDescription")}
                active={smsOn}
                onClick={() => navigate("/account/mfa/sms")}
              />
              </>)}
              {canShow("email_otp", emailOn) && (<>
              <Separator />
              <MethodRow
                icon={Mail}
                title={t("mfa.overview.emailOtpTitle")}
                description={t("mfa.overview.emailOtpDescription")}
                active={emailOn}
                onClick={() => navigate("/account/mfa/email-otp")}
              />
              </>)}
              {canShow("webauthn", passkeyOn) && (<>
              <Separator />
              <MethodRow
                icon={Key}
                title={t("mfa.overview.passkeysTitle")}
                description={t("mfa.overview.passkeysDescription")}
                active={passkeyOn}
                activeLabel={passkeyOn ? t("mfa.overview.passkeysRegistered", { count: passkeyCount }) : undefined}
                onClick={() => navigate("/account/mfa/passkeys")}
              />
              </>)}
            </CardContent>
          </Card>
        </div>

        {/* Recovery */}
        {totpOn && canShow("backup_code", backupCount > 0) && (
          <div>
            <h2 className="mb-2 px-1 text-sm font-medium text-muted-foreground">{t("mfa.overview.recoveryHeading")}</h2>
            <Card className="overflow-hidden py-0">
              <CardContent className="p-0">
                <MethodRow
                  icon={KeyRound}
                  title={t("mfa.overview.backupCodesTitle")}
                  description={t("mfa.overview.backupCodesDescription")}
                  active={backupCount > 0}
                  activeLabel={backupCount > 0 ? t("mfa.overview.backupCodesRemaining", { count: backupCount }) : undefined}
                  onClick={() => navigate("/account/mfa/totp")}
                />
              </CardContent>
            </Card>
          </div>
        )}

        {/* Reset (self-service) */}
        {isProtected && <ResetAllMFA />}
      </div>
    </AccountLayout>
  )
}

// Lets the account owner clear all of their own MFA at once. Self-scoped on the
// server (no target param), so this only ever resets the signed-in user's MFA.
function ResetAllMFA() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const { showSuccess, showError } = useToast()
  const [open, setOpen] = useState(false)

  const mutation = useMutation({
    mutationFn: resetAllMFA,
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["mfa", "status"] })
      showSuccess(t("mfa.overview.reset.success"))
      setOpen(false)
    },
    onError: (e) => { showError(e); setOpen(false) },
  })

  return (
    <div>
      <h2 className="mb-2 px-1 text-sm font-medium text-muted-foreground">{t("mfa.overview.reset.heading")}</h2>
      <Card className="border-destructive/30">
        <CardContent className="flex items-center justify-between gap-4">
          <div className="min-w-0">
            <p className="text-sm font-medium">{t("mfa.overview.reset.title")}</p>
            <p className="mt-0.5 text-sm text-muted-foreground">
              {t("mfa.overview.reset.description")}
            </p>
          </div>
          <Button variant="outline" className="shrink-0" onClick={() => setOpen(true)}>
            <ShieldOff className="mr-2 size-4" /> {t("mfa.overview.reset.button")}
          </Button>
        </CardContent>
      </Card>

      <ConfirmRemoveDialog
        open={open}
        onOpenChange={setOpen}
        onConfirm={() => mutation.mutate()}
        title={t("mfa.overview.reset.confirmTitle")}
        description={t("mfa.overview.reset.confirmDescription")}
        confirmText={t("mfa.overview.reset.button")}
        loadingText={t("mfa.overview.reset.resetting")}
        isLoading={mutation.isPending}
      />
    </div>
  )
}

function StatusBadge({ active }: { active: boolean }) {
  const { t } = useTranslation()
  return (
    <span className="inline-flex items-center gap-1.5 rounded-md border bg-background px-2 py-0.5 text-xs font-medium">
      <span className={cn("size-1.5 rounded-full", active ? "bg-success" : "bg-muted-foreground")} />
      {active ? t("mfa.overview.active") : t("mfa.overview.inactive")}
    </span>
  )
}

interface MethodRowProps {
  icon: LucideIcon
  title: string
  description: string
  active: boolean
  activeLabel?: string
  onClick: () => void
}

function MethodRow({ icon: Icon, title, description, active, activeLabel, onClick }: MethodRowProps) {
  const { t } = useTranslation()
  return (
    <button
      type="button"
      onClick={onClick}
      className="flex w-full items-center gap-4 px-4 py-4 text-left transition-colors hover:bg-accent/50 focus-visible:bg-accent/50 focus-visible:outline-none first:rounded-t-xl last:rounded-b-xl"
    >
      <ListingItemIcon className="size-10">
        <Icon className="size-5" />
      </ListingItemIcon>
      <div className="min-w-0 flex-1">
        <div className="flex items-center gap-2">
          <p className="text-sm font-medium">{title}</p>
          <StatusBadge active={active} />
          {active && activeLabel && <span className="text-xs text-muted-foreground">{t("mfa.overview.activeLabel", { label: activeLabel })}</span>}
        </div>
        <p className="mt-0.5 truncate text-sm text-muted-foreground">{description}</p>
      </div>
      <div className="flex shrink-0 items-center gap-2 text-sm text-muted-foreground">
        <span className="hidden sm:inline">{active ? t("mfa.overview.manage") : t("mfa.overview.setUp")}</span>
        <ChevronRight className="size-4" />
      </div>
    </button>
  )
}

function MFAHubSkeleton() {
  return (
    <div className="space-y-6">
      <Skeleton className="h-20 w-full" />
      <div className="space-y-2">
        <Skeleton className="h-4 w-40" />
        <Card className="overflow-hidden py-0">
          <CardContent className="p-0">
            {[0, 1, 2].map((i) => (
              <div key={i} className="flex items-center gap-4 px-4 py-4">
                <Skeleton className="size-10 shrink-0" />
                <div className="flex-1 space-y-2">
                  <Skeleton className="h-4 w-48" />
                  <Skeleton className="h-3 w-64" />
                </div>
              </div>
            ))}
          </CardContent>
        </Card>
      </div>
    </div>
  )
}
