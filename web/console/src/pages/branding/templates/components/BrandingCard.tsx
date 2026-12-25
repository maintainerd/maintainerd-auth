import { Link } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { Card } from "@maintainerd/maintainerd-ui"
import { EMPTY_VALUE } from "@/lib/format"
import { StatusBadge } from "@/components/details"
import { SystemBadge } from "@/components/badges"
import { BrandingActions } from "./BrandingActions"
import { tokensFromMetadata, isHex } from "../themeTokens"
import type { Branding } from "@/services/api/branding/types"
import { authUiTemplateIdFromMetadata, getAuthUiTemplate } from "@/lib/branding/authUiTemplates"
import { brandingThemesBackState } from "../brandingNavigation"

// The swatches shown in the card's preview band — a representative slice of the
// theme's palette.
const PREVIEW_KEYS = [
  "colors.primary",
  "colors.secondary",
  "colors.accent",
  "colors.appBackground",
  "colors.cardBackground",
  "colors.sidePanelBackground",
] as const

export function BrandingCard({ branding }: { branding: Branding }) {
  const { t } = useTranslation()

  const tokens = tokensFromMetadata(branding.metadata)
  const uiTemplate = getAuthUiTemplate(authUiTemplateIdFromMetadata(branding.metadata, branding.layout))
  const palette = PREVIEW_KEYS.map((k) => tokens[k]).filter(isHex)

  return (
    <Card
      // The name link covers the whole card (stretched link), so the card is one
      // link and the menu is a sibling control, never nested (UIX-302).
      className="relative cursor-pointer gap-0 overflow-hidden py-0 transition-colors hover:border-primary/40 has-[a:focus-visible]:ring-2 has-[a:focus-visible]:ring-ring"
    >
      {/* Palette preview band */}
      <div className="flex h-20 w-full border-b" aria-hidden>
        {palette.length > 0 ? (
          palette.map((color, i) => (
            <span key={i} className="flex-1" style={{ backgroundColor: color }} />
          ))
        ) : (
          <span className="flex-1 bg-muted" />
        )}
      </div>

      <div className="flex items-start justify-between gap-3 p-4">
        <div className="min-w-0 space-y-1">
          <div className="flex items-center gap-2">
            <Link
              to={`/branding/templates/${branding.branding_id}`}
              state={brandingThemesBackState()}
              className="truncate font-medium after:absolute after:inset-0 focus-visible:outline-none"
            >
              {branding.name || t("branding.themes.card.untitled")}
            </Link>
            <SystemBadge isSystem={branding.is_system} />
          </div>
          <p className="truncate text-sm text-muted-foreground">{branding.company_name || EMPTY_VALUE}</p>
          <p className="truncate text-xs text-muted-foreground">{uiTemplate.label}</p>
          <div className="pt-1">
            <StatusBadge status={branding.is_active ? "active" : "inactive"} />
          </div>
        </div>

        <div className="relative z-10">
          <BrandingActions branding={branding} />
        </div>
      </div>
    </Card>
  )
}
