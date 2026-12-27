import { useEffect, useRef, useState } from "react"
import { useNavigate } from "react-router-dom"
import QRCode from "qrcode"
import { useTranslation } from "react-i18next"
import { Smartphone, ShieldCheck, Trash2 } from "lucide-react"
import {
  Button,
  Label,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  CardDescription,
} from "@maintainerd/maintainerd-ui"
import { LoadFailed } from "@/components/LoadFailed"
import { FormCodeField } from "@/components/inputs"
import { ListingItemIcon } from "@/components/details/ListingItemCard"
import { useToast } from "@/hooks/useToast"
import { useMutateOnce } from "@maintainerd/auth-platform/hooks/useSubmitOnce"
import {
  useMfaStatus, useBeginTotpEnrollment, useFinishTotpEnrollment, useDisableTotp,
} from "@/hooks/useMfa"
import { BackupCodesCard, BackupCodesDialog } from "./BackupCodes"
import { MFASetupShell, ConfirmRemoveDialog, MfaSetupSkeleton, MFA_HUB_ROUTE } from "./MfaShell"

/**
 * Renders the enrolment QR from the otpauth:// URI the server returns.
 *
 * The URI is a DEEP LINK, not an image: `qr_code_url` carries
 * `otpauth://totp/...`, which a browser cannot load as an <img> source — it
 * silently renders a broken image, leaving manual key entry as the only way to
 * enrol. The QR has to be drawn client-side from that URI, which is what the
 * console has always done.
 */
function QRCodeImage({ url }: { url: string }) {
  const { t } = useTranslation()
  const canvasRef = useRef<HTMLCanvasElement>(null)
  const [failed, setFailed] = useState(false)

  useEffect(() => {
    if (!canvasRef.current || !url) return
    setFailed(false)
    QRCode.toCanvas(canvasRef.current, url, { width: 200, margin: 2 }, (err) => {
      if (err) {
        // Say so rather than leaving a blank square: the manual key below still
        // works, and a user staring at nothing has no way to know that.
        console.warn("QR render failed:", err)
        setFailed(true)
      }
    })
  }, [url])

  if (failed) {
    return (
      <p className="text-sm text-muted-foreground">
        {t("mfa.totp.qrFailed")}
      </p>
    )
  }
  return <canvas ref={canvasRef} aria-label={t("mfa.totp.qrAlt")} role="img" />
}

export default function TOTPSetupPage() {
  const navigate = useNavigate()
  const { t } = useTranslation()
  const { showSuccess, showError } = useToast()

  const { data, isLoading, isError, refetch } = useMfaStatus({ retry: false })
  const enabled = data?.is_totp_enabled ?? false
  const backupCount = data?.backup_codes_count ?? 0

  const [step, setStep] = useState<"idle" | "scan" | "verify">("idle")
  const [secret, setSecret] = useState("")
  const [qrUrl, setQrUrl] = useState("")
  // Sized from the server, never assumed. A tenant on totp_digits=8 gets an
  // authenticator showing 8 digits; hardcoding 6 caps the input below the code
  // length and makes enrolment impossible to complete.
  const [digits, setDigits] = useState(6)
  const [code, setCode] = useState("")
  const [backupCodes, setBackupCodes] = useState<string[]>([])
  const [showDisable, setShowDisable] = useState(false)

  // Each step replaces the last one, so the control that had focus is gone and
  // focus would fall to <body>: move it to the new step's heading (UIX-307).
  const stepHeading = useRef<HTMLDivElement>(null)
  const stepChanged = useRef(false)
  useEffect(() => {
    if (stepChanged.current) stepHeading.current?.focus()
    stepChanged.current = true
  }, [step])
  const stepHeadingProps = {
    ref: stepHeading, role: "heading", "aria-level": 2, tabIndex: -1, className: "text-base outline-none",
  } as const

  const enrollMutation = useBeginTotpEnrollment({
    onSuccess: (res) => {
      setSecret(res.secret)
      setQrUrl(res.qr_code_url)
      setDigits(res.digits ?? 6)
      setStep("scan")
    },
    onError: (e) => showError(e),
  })

  const finish = () => {
    // Back can return before this page has gone: it must not find the codes again.
    setBackupCodes([])
    showSuccess(t("mfa.totp.enabled"))
    navigate(MFA_HUB_ROUTE)
  }

  const verifyMutation = useFinishTotpEnrollment({
    onSuccess: (res) => {
      if (res.codes?.length) {
        setBackupCodes(res.codes)
      } else {
        finish()
      }
    },
    // A wrong code shows on the code field, not as a toast (UIX-111).
  })

  const disableMutation = useDisableTotp({
    onSuccess: () => {
      showSuccess(t("mfa.totp.removed"))
      navigate(MFA_HUB_ROUTE)
    },
    onError: (e) => showError(e),
  })

  // A second click while a request is in flight is ignored (UIX-306).
  const enroll = useMutateOnce(enrollMutation.mutateAsync)
  const verify = useMutateOnce(verifyMutation.mutateAsync)
  const disable = useMutateOnce(disableMutation.mutateAsync)

  if (isLoading) {
    return <MFASetupShell><MfaSetupSkeleton /></MFASetupShell>
  }
  // Unread, every factor would look switched off.
  if (isError) {
    return <MFASetupShell><LoadFailed onRetry={() => void refetch()} /></MFASetupShell>
  }

  // ── Manage (already enabled) ──────────────────────────────────────────────
  // Not while new codes are on screen: the status is read again right after
  // enrolment, and swapping the view would close the only sight of them.
  if (enabled && backupCodes.length === 0) {
    return (
      <MFASetupShell>
        <div className="space-y-6">
          <Card>
            <CardHeader>
              <div className="flex items-center gap-3">
                <ListingItemIcon className="size-10 text-success-text">
                  <ShieldCheck className="size-5" />
                </ListingItemIcon>
                <div>
                  <CardTitle className="text-base">{t("mfa.totp.activeTitle")}</CardTitle>
                  <CardDescription>{t("mfa.totp.activeDescription")}</CardDescription>
                </div>
              </div>
            </CardHeader>
            <CardContent>
              <Button
                variant="outline"
                className="text-destructive hover:text-destructive"
                onClick={() => setShowDisable(true)}
                disabled={disableMutation.isPending}
              >
                <Trash2 className="mr-2 size-4" /> {t("mfa.totp.remove")}
              </Button>
            </CardContent>
          </Card>

          <BackupCodesCard count={backupCount} />
        </div>

        <ConfirmRemoveDialog
          open={showDisable}
          onOpenChange={setShowDisable}
          onConfirm={() => void disable()}
          title={t("mfa.totp.remove")}
          description={t("mfa.totp.removeDescription")}
          isLoading={disableMutation.isPending}
        />
      </MFASetupShell>
    )
  }

  // ── Setup wizard ──────────────────────────────────────────────────────────
  return (
    <MFASetupShell>
      {step === "idle" && (
        <Card>
          <CardHeader>
            <div className="flex items-center gap-3">
              <ListingItemIcon className="size-10">
                <Smartphone className="size-5 text-muted-foreground" />
              </ListingItemIcon>
              <div>
                <CardTitle {...stepHeadingProps}>{t("mfa.totp.setupTitle")}</CardTitle>
                <CardDescription>{t("mfa.totp.setupDescription")}</CardDescription>
              </div>
            </div>
          </CardHeader>
          <CardContent className="space-y-4">
            <ol className="list-decimal space-y-2 pl-5 text-sm text-muted-foreground">
              <li>{t("mfa.totp.stepInstall")}</li>
              <li>{t("mfa.totp.stepScan")}</li>
              <li>{t("mfa.totp.stepEnter", { digits })}</li>
            </ol>
            <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
              <Button variant="outline" onClick={() => navigate(MFA_HUB_ROUTE)}>{t("common.actions.cancel")}</Button>
              <Button onClick={() => void enroll()} disabled={enrollMutation.isPending}>
                {enrollMutation.isPending ? t("mfa.totp.preparing") : t("mfa.totp.beginSetup")}
              </Button>
            </div>
          </CardContent>
        </Card>
      )}

      {step === "scan" && (
        <Card>
          <CardHeader>
            <CardTitle {...stepHeadingProps}>{t("mfa.totp.scanTitle")}</CardTitle>
            <CardDescription>{t("mfa.totp.scanDescription")}</CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            <div className="flex justify-center">
              <div className="rounded-lg border bg-white p-4">
                <QRCodeImage url={qrUrl} />
              </div>
            </div>
            <div className="space-y-2">
              <Label>{t("mfa.totp.manualKey")}</Label>
              <div className="select-all break-all rounded-md bg-muted px-3 py-2 font-mono text-sm">{secret}</div>
            </div>
            <div className="flex flex-wrap justify-between gap-2">
              <Button variant="ghost" onClick={() => setStep("idle")}>{t("common.actions.back")}</Button>
              <Button onClick={() => setStep("verify")}>{t("mfa.totp.scanned")}</Button>
            </div>
          </CardContent>
        </Card>
      )}

      {step === "verify" && (
        <Card>
          <CardHeader>
            <CardTitle {...stepHeadingProps}>{t("mfa.totp.verifyTitle")}</CardTitle>
          <CardDescription>{t("mfa.totp.verifyDescription", { digits })}</CardDescription>
          </CardHeader>
          <CardContent>
            {/* A form, so that Enter sends it. */}
            <form
              noValidate
              className="space-y-4"
              onSubmit={(e) => { e.preventDefault(); if (code.length === digits) void verify(code) }}
            >
            <FormCodeField
              id="totp-code"
              label={t("mfa.totp.codeLabel")}
              numeric
              placeholder="000000"
              maxLength={digits}
              value={code}
              error={verifyMutation.error?.message}
              onChange={(e) => setCode(e.target.value.replace(/\D/g, "").slice(0, digits))}
            />
            <div className="flex flex-wrap justify-between gap-2">
              <Button type="button" variant="ghost" onClick={() => { setStep("scan"); setCode("") }}>{t("common.actions.back")}</Button>
              <Button disabled={code.length !== digits || verifyMutation.isPending} type="submit">
                {verifyMutation.isPending ? t("mfa.totp.verifying") : t("mfa.totp.verifyAndEnable")}
              </Button>
            </div>
            </form>
          </CardContent>
        </Card>
      )}

      <BackupCodesDialog codes={backupCodes} onClose={finish} />
    </MFASetupShell>
  )
}
