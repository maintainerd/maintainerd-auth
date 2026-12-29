import { Copy } from "lucide-react"
import { useTranslation } from "react-i18next"
import { useToast } from "@/hooks/useToast"

interface PasteIntoAppProps {
  issuer: string
  clientId: string
  /** The application has a secret that is not known here. */
  hasSecret?: boolean
  /** The secret itself, right after it was issued. */
  secret?: string
  redirectUri?: string
}

/**
 * The settings of an application, ready to paste into its environment (UIX-377).
 * The secret is only known right after it was issued; later its line holds a
 * placeholder. The block is dark in both modes, so its colours are fixed.
 */
export function PasteIntoApp({ issuer, clientId, hasSecret, secret, redirectUri }: PasteIntoAppProps) {
  const { t } = useTranslation()
  const { showSuccess, showError } = useToast()
  const lines: [name: string, value: string][] = [
    ["AUTH_ISSUER", issuer],
    ["AUTH_CLIENT_ID", clientId],
    ...(secret || hasSecret ? [["AUTH_CLIENT_SECRET", secret ?? "your-secret"] as [string, string]] : []),
    ...(redirectUri ? [["AUTH_REDIRECT_URI", redirectUri] as [string, string]] : []),
  ]

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(lines.map(([name, value]) => `${name}=${value}`).join("\n"))
      showSuccess(t("clients.credentials.paste.copied"))
    } catch (error) {
      showError(error)
    }
  }

  return (
    <section aria-labelledby="paste-into-app" className="rounded-lg bg-[#0f172a] px-6 pb-6 pt-5 text-white">
      <div className="flex items-center justify-between gap-3">
        <h2 id="paste-into-app" className="text-base font-semibold">{t("clients.credentials.paste.title")}</h2>
        <button
          type="button"
          onClick={() => void copy()}
          aria-label={t("clients.credentials.paste.copy")}
          className="inline-flex h-8.5 items-center gap-1.5 rounded-md bg-[#2563eb] px-3.5 text-[13px] font-medium text-white transition-colors hover:bg-[#1e4bc8] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white"
        >
          <Copy className="size-3.5" aria-hidden />
          {t("clients.credentials.copy")}
        </button>
      </div>
      <pre className="mt-3.5 whitespace-pre-wrap border-t border-[#2b3851] pt-4 font-mono text-[12.5px] leading-7 [overflow-wrap:anywhere]">
        {lines.map(([name, value], i) => (
          <span key={name}>
            {i > 0 && "\n"}
            <span className="text-[#93b4fd]">{name}</span>={value}
          </span>
        ))}
      </pre>
    </section>
  )
}
