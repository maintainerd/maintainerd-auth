import { AppWindow } from "lucide-react"
import { cn } from "@maintainerd/maintainerd-ui"
import { resolveBrandingLogoUrl } from "@/utils/branding"

/** Uploaded here, or served over https: a plain-http picture would be blocked by the browser anyway. */
function usableLogo(logoUri: string | null | undefined): string | null {
  return logoUri && (logoUri.startsWith("/public/branding/") || logoUri.startsWith("https://")) ? resolveBrandingLogoUrl(logoUri) : null
}

/** The application's own logo, or the sign for an application while it has none (UIX-386). */
export function ClientLogo({ logoUri, className }: { logoUri?: string | null; className?: string }) {
  const url = usableLogo(logoUri)
  return (
    <span aria-hidden data-slot="client-logo" className={cn("flex size-10 shrink-0 items-center justify-center overflow-hidden rounded-lg [&>svg]:size-5", url ? "border bg-card" : "bg-muted text-muted-foreground", className)}>
      {url ? <img src={url} alt="" className="size-full object-contain p-1" referrerPolicy="no-referrer" /> : <AppWindow />}
    </span>
  )
}
