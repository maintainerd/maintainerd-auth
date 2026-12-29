import type { ComponentProps } from "react"
import { ExternalLink } from "lucide-react"
import { useTranslation } from "react-i18next"
import { Link } from "react-router-dom"
import { Button, SidePanel } from "@maintainerd/maintainerd-ui"

/** A log entry beside its list (UIX-379). The full page is one click further. */
export function EntryPanel({ href, ...props }: Omit<ComponentProps<typeof SidePanel>, "action"> & { href: string }) {
  const { t } = useTranslation()
  return (
    <SidePanel
      {...props}
      action={
        <Button asChild variant="outline" className="w-full">
          <Link to={href}>
            <ExternalLink className="size-4" />
            {t("components.entryPanel.openFull")}
          </Link>
        </Button>
      }
    />
  )
}
