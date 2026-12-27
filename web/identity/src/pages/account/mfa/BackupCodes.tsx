import { useState } from "react"
import { useTranslation } from "react-i18next"
import { Check, Copy, Download, EyeOff, RefreshCw } from "lucide-react"
import {
  Button,
  Card,
  CardDescription,
  CardHeader,
  CardTitle,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@maintainerd/maintainerd-ui"
import { ListingItemIcon } from "@/components/details"
import { useRegenerateBackupCodes } from "@/hooks/useMfa"
import { useMutateOnce } from "@maintainerd/auth-platform/hooks/useSubmitOnce"
import { useToast } from "@/hooks/useToast"

/** Shows new codes once. `codes` empty keeps it closed. */
export function BackupCodesDialog({ codes, onClose }: { codes: string[]; onClose: () => void }) {
  const { t } = useTranslation()
  const { showError } = useToast()
  // Codes start hidden. They are shown on a page the user may have open in a
  // shared or screen-shared window, and unlike a password they cannot be
  // re-displayed later — so revealing is a deliberate act, matching the console.
  const [revealed, setRevealed] = useState(false)
  const [copied, setCopied] = useState(false)

  const close = () => {
    setRevealed(false)
    onClose()
  }

  const copyCodes = async () => {
    try {
      await navigator.clipboard.writeText(codes.join("\n"))
      setCopied(true)
      setTimeout(() => setCopied(false), 2000)
    } catch {
      showError(new Error(t("mfa.totp.copyFailed")))
    }
  }

  const downloadCodes = () => {
    const blob = new Blob([codes.join("\n")], { type: "text/plain" })
    const href = URL.createObjectURL(blob)
    const a = document.createElement("a")
    a.href = href
    a.download = "backup-codes.txt"
    a.click()
    // Release the blob: without this the codes stay reachable through a live
    // object URL for the lifetime of the document.
    URL.revokeObjectURL(href)
  }

  return (
    <Dialog open={codes.length > 0} onOpenChange={(open) => { if (!open) close() }}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{t("mfa.totp.codesTitle")}</DialogTitle>
          <DialogDescription>
            {t("mfa.totp.codesDescription")}
          </DialogDescription>
        </DialogHeader>
        {!revealed ? (
          <div className="flex flex-col items-center gap-4 py-6">
            <EyeOff className="size-12 text-muted-foreground" />
            <p className="text-center text-sm text-muted-foreground">
              {t("mfa.totp.codesHidden")}
            </p>
            <Button onClick={() => setRevealed(true)}>{t("mfa.totp.revealCodes")}</Button>
          </div>
        ) : (
          <div className="grid max-h-48 grid-cols-2 gap-2 overflow-y-auto rounded-lg bg-muted p-4 font-mono text-sm">
            {codes.map((c, i) => <span key={i}>{c}</span>)}
          </div>
        )}
        {revealed && (
          <DialogFooter className="flex-col gap-2 sm:flex-row sm:justify-between">
            <div className="flex gap-2">
              <Button variant="outline" size="sm" onClick={copyCodes}>
                {copied ? <Check className="mr-2 size-4" /> : <Copy className="mr-2 size-4" />}
                {copied ? t("mfa.totp.copied") : t("mfa.totp.copyAll")}
              </Button>
              <Button variant="outline" size="sm" onClick={downloadCodes}>
                <Download className="mr-2 size-4" />{t("mfa.totp.download")}
              </Button>
            </div>
            <Button size="sm" onClick={() => close()}>{t("common.actions.done")}</Button>
          </DialogFooter>
        )}
      </DialogContent>
    </Dialog>
  )
}

/** How many codes are left, and new ones. For whoever has any second factor (AUN-038). */
export function BackupCodesCard({ count }: { count: number }) {
  const { t } = useTranslation()
  const { showError } = useToast()
  const [codes, setCodes] = useState<string[]>([])
  const regenerateMutation = useRegenerateBackupCodes({
    onSuccess: (res) => setCodes(res.codes),
    onError: (e) => showError(e),
  })
  // A second click while a request is in flight is ignored (UIX-306).
  const regenerate = useMutateOnce(regenerateMutation.mutateAsync)

  return (
    <>
      <Card>
        <CardHeader>
          <div className="flex items-center justify-between gap-3">
            <div className="flex items-center gap-3">
              <ListingItemIcon className="size-10">
                <RefreshCw className="size-5 text-muted-foreground" />
              </ListingItemIcon>
              <div>
                <CardTitle className="text-base">{t("mfa.totp.backupCodesTitle")}</CardTitle>
                <CardDescription>
                  {count > 0 ? t("mfa.totp.backupCodesRemaining", { count: count }) : t("mfa.totp.noBackupCodes")}
                </CardDescription>
              </div>
            </div>
            <Button variant="outline" size="sm" onClick={() => void regenerate()} disabled={regenerateMutation.isPending}>
              {regenerateMutation.isPending ? t("mfa.totp.generating") : count > 0 ? t("mfa.totp.regenerate") : t("mfa.totp.generate")}
            </Button>
          </div>
        </CardHeader>
      </Card>
      <BackupCodesDialog codes={codes} onClose={() => setCodes([])} />
    </>
  )
}
