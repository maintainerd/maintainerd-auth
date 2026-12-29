import { useEffect, useRef } from "react"
import { Check, LoaderCircle, RotateCw, UserRound, X } from "lucide-react"
import { useFormContext } from "react-hook-form"
import { useTranslation } from "react-i18next"
import { Button, IconTile } from "@maintainerd/maintainerd-ui"
import { useTestIdentityProviderConnection } from "@/hooks/useIdentityProviders"
import type { IdentityProviderFormData } from "@/lib/validations"
import { connectionTestRequest } from "../form/useProviderForm"

/** What each check of the server is about, in plain words. */
const CHECK_NAMES: Record<string, "discovery" | "settings" | "keys"> = {
  "OIDC discovery": "discovery",
  "Parse discovery JSON": "settings",
  "JWKS endpoint": "keys",
  "JWKS probe": "keys",
}

/** Asks the provider at its address, so a wrong value shows before anyone tries to sign in. */
export function NewProviderTest({ label, canTest }: { label: string; canTest: boolean }) {
  const { t } = useTranslation()
  const { getValues } = useFormContext<IdentityProviderFormData>()
  const { mutate, data, error, isPending } = useTestIdentityProviderConnection()
  const run = () => mutate(connectionTestRequest(getValues()))
  const hasRun = useRef(false)
  useEffect(() => {
    if (!canTest || hasRun.current) return
    hasRun.current = true
    run()
  })

  const checks = data?.checks ?? []
  const hasFailed = Boolean(error) || data?.success === false

  return (
    <>
      <ul className="divide-y rounded-lg border" aria-live="polite" aria-busy={isPending}>
        {!canTest && <li className="px-5 py-4 text-sm text-muted-foreground">{t("identityProviders.wizard.test.cannotTest", { provider: label })}</li>}
        {isPending && (
          <li className="flex items-center gap-3 px-5 py-4 text-sm">
            <LoaderCircle className="size-5 animate-spin text-muted-foreground" aria-hidden />
            {t("identityProviders.wizard.test.running", { provider: label })}
          </li>
        )}
        {!isPending && checks.map(({ step, ok, error: reason }) => (
          <li key={step} className="flex items-center gap-3 px-5 py-3.5 text-sm">
            <IconTile icon={ok ? Check : X} size="sm" tone={ok ? "success" : "danger"} />
            <span className="min-w-0 flex-1">
              <span className="font-medium">{CHECK_NAMES[step] ? t(`identityProviders.wizard.checks.${CHECK_NAMES[step]}`, { provider: label }) : step}</span>
              {reason && <span className="block text-[13px] text-muted-foreground [overflow-wrap:anywhere]">{reason}</span>}
            </span>
            <span className={ok ? "text-[13px] text-muted-foreground" : "text-[13px] font-medium text-destructive"}>{ok ? t("identityProviders.wizard.test.passed") : t("identityProviders.wizard.test.failed")}</span>
          </li>
        ))}
        {!isPending && error && <li className="px-5 py-4 text-sm text-destructive" role="alert">{error instanceof Error ? error.message : t("identityProviders.form.test.failed")}</li>}
        <li className="flex items-center gap-3 px-5 py-3.5 text-sm">
          <IconTile icon={UserRound} size="sm" className="bg-muted text-muted-foreground" />
          <span className="flex-1 font-medium">{t("identityProviders.wizard.test.own", { provider: label })}</span>
          <span className="text-[13px] text-muted-foreground">{t("identityProviders.wizard.test.ownHint")}</span>
        </li>
      </ul>
      {canTest && !isPending && (hasFailed || checks.length > 0) && (
        <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
          <Button type="button" variant="outline" size="sm" className="h-9 gap-2" onClick={run}>
            <RotateCw className="size-4" />
            {t("identityProviders.wizard.test.again")}
          </Button>
          {hasFailed && <p className="text-[13px] text-muted-foreground">{t("identityProviders.wizard.test.failedHint")}</p>}
        </div>
      )}
    </>
  )
}
