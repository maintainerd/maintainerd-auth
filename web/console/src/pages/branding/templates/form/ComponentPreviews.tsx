import type { CSSProperties } from "react"
import { useTranslation } from "react-i18next"
import { ChevronRight, MoreHorizontal, Settings, Shield, Smartphone, UserRound, type LucideIcon } from "lucide-react"
import { BadgePreviewBadge } from "./ControlPreviews"
import { styleForComponent, componentValue } from "./previewStyles"

export function ButtonTypePreview({
  component,
  label,
  tokens,
}: {
  component: string
  label: string
  tokens: Record<string, string>
}) {
  const { t } = useTranslation()
  const buttonStyle = styleForComponent(tokens, component)

  return (
    <div
      className="space-y-4 rounded-md border p-4"
      style={{
        backgroundColor: tokens["colors.appBackground"],
        borderColor: tokens["colors.border"],
        fontFamily: tokens["font.family"],
      }}
    >
      <div className="flex flex-wrap gap-3">
        <button type="button" className="flex h-10 items-center gap-2 px-5 text-sm font-medium" style={buttonStyle}>
          {label}
        </button>
        <button
          type="button"
          className="flex h-10 items-center gap-2 px-5 text-sm font-medium"
          style={{ ...buttonStyle, backgroundColor: componentValue(tokens, component, "hoverColor") }}
        >
          {t("branding.themes.previews.buttons.hover", { label })}
        </button>
      </div>
    </div>
  )
}

export function TablePreview({ tokens }: { tokens: Record<string, string> }) {
  const { t } = useTranslation()
  const containerStyle = styleForComponent(tokens, "tableContainer")
  const headerStyle = styleForComponent(tokens, "tableHeader")
  const rowStyle = styleForComponent(tokens, "tableRow")
  const rowHoverStyle = { ...rowStyle, backgroundColor: componentValue(tokens, "tableRow", "hoverColor") }
  const cellStyle = styleForComponent(tokens, "tableCell")

  // Mirrors the console exactly: the wrapper rounds all four corners, the
  // header only its top corners, and only the last body row rounds its bottom
  // corners. Row borders come from the theme tokens, not hardcoded classes.
  const headerRadius = componentValue(tokens, "tableHeader", "borderRadius")
  const rowRadius = componentValue(tokens, "tableRow", "borderRadius")
  const rowBorderWidth = componentValue(tokens, "tableRow", "borderThickness")
  const rowBorderColor = componentValue(tokens, "tableRow", "borderColor")
  const headerBorderColor = componentValue(tokens, "tableHeader", "borderColor")

  const headerCorners: CSSProperties = {
    ...headerStyle,
    minHeight: 0,
    borderRadius: `${headerRadius} ${headerRadius} 0 0`,
    borderBottom: `${rowBorderWidth} solid ${headerBorderColor}`,
  }
  const baseRow: CSSProperties = { ...rowStyle, minHeight: 0, borderRadius: 0, borderBottom: `${rowBorderWidth} solid ${rowBorderColor}` }
  const lastRowCorners: CSSProperties = {
    ...rowHoverStyle,
    minHeight: 0,
    borderBottom: `${rowBorderWidth} solid ${rowBorderColor}`,
    borderRadius: `0 0 ${rowRadius} ${rowRadius}`,
  }
  const headCellStyle: CSSProperties = { color: headerStyle.color, fontSize: headerStyle.fontSize }
  const bodyCellStyle: CSSProperties = { color: cellStyle.color, fontSize: cellStyle.fontSize }

  return (
    <div
      className="rounded-md border p-4"
      style={{
        backgroundColor: tokens["colors.appBackground"],
        borderColor: tokens["colors.border"],
        color: tokens["colors.textPrimary"],
        fontFamily: tokens["font.family"],
      }}
    >
      <div className="overflow-hidden" style={containerStyle}>
        <div className="grid grid-cols-[1.2fr_0.8fr_0.8fr]" style={headerCorners}>
          {[t("branding.themes.previews.table.name"), t("branding.themes.previews.table.status"), t("branding.themes.previews.table.updated")].map((header) => (
            <div key={header} className="flex h-10 items-center px-2 text-left font-medium whitespace-nowrap" style={headCellStyle}>
              {header}
            </div>
          ))}
        </div>
        {[
          [t("branding.themes.previews.table.row1Name"), t("branding.themes.previews.table.active"), t("branding.themes.previews.table.today")],
          [t("branding.themes.previews.table.row2Name"), t("branding.themes.previews.table.pending"), t("branding.themes.previews.table.yesterday")],
        ].map((row, index) => (
          <div key={row[0]} className="grid grid-cols-[1.2fr_0.8fr_0.8fr]" style={index === 0 ? baseRow : lastRowCorners}>
            {row.map((cell) => (
              <div key={cell} className="flex min-h-10 items-center px-2 text-left align-middle whitespace-nowrap" style={bodyCellStyle}>
                {cell}
              </div>
            ))}
          </div>
        ))}
      </div>
    </div>
  )
}

export function ListingPreview({ tokens }: { tokens: Record<string, string> }) {
  const { t } = useTranslation()
  const itemStyle = styleForComponent(tokens, "listingItem")
  const iconStyle = styleForComponent(tokens, "iconContainer")
  const metaStyle = styleForComponent(tokens, "listingItemMeta")

  return (
    <div
      className="space-y-3 rounded-md border p-4"
      style={{
        backgroundColor: tokens["colors.appBackground"],
        borderColor: tokens["colors.border"],
        color: tokens["colors.textPrimary"],
        fontFamily: tokens["font.family"],
      }}
    >
      <div className="flex items-start justify-between gap-3 p-4" style={itemStyle}>
        <div className="flex min-w-0 items-start gap-3">
          <span className="flex size-9 items-center justify-center" style={iconStyle}>
            <Shield className="size-4" />
          </span>
          <div className="min-w-0 space-y-2">
            <div className="flex flex-wrap items-center gap-2">
              <p className="text-sm font-semibold">{t("branding.themes.previews.listing.title")}</p>
              <BadgePreviewBadge status="active" group="positive" tokens={tokens} />
            </div>
            <p className="text-sm" style={{ color: tokens["colors.textMuted"] }}>
              {t("branding.themes.previews.listing.description")}
            </p>
            <div className="flex flex-wrap items-center gap-3 text-xs" style={metaStyle}>
              <span>{t("branding.themes.previews.listing.added")}</span>
              <span>{t("branding.themes.previews.listing.tenant")}</span>
            </div>
          </div>
        </div>
        <MoreHorizontal className="size-4 opacity-60" />
      </div>
      <p className="text-xs" style={{ color: tokens["colors.textMuted"] }}>
        {t("branding.themes.previews.listing.note")}
      </p>
    </div>
  )
}

export function IconContainersPreview({ tokens }: { tokens: Record<string, string> }) {
  const { t } = useTranslation()
  const iconStyle = styleForComponent(tokens, "iconContainer")
  const rows: Array<{ icon: LucideIcon; title: string; description: string }> = [
    { icon: Shield, title: t("branding.themes.previews.iconContainers.roleTitle"), description: t("branding.themes.previews.iconContainers.roleDescription") },
    { icon: UserRound, title: t("branding.themes.previews.iconContainers.userTitle"), description: t("branding.themes.previews.iconContainers.userDescription") },
    { icon: Smartphone, title: t("branding.themes.previews.iconContainers.mfaTitle"), description: t("branding.themes.previews.iconContainers.mfaDescription") },
  ]

  return (
    <div
      className="space-y-3 rounded-md border p-4"
      style={{
        backgroundColor: tokens["colors.appBackground"],
        borderColor: tokens["colors.border"],
        color: tokens["colors.textPrimary"],
        fontFamily: tokens["font.family"],
      }}
    >
      {rows.map(({ icon: Icon, title, description }) => (
        <div
          key={title}
          className="flex items-center gap-3 rounded-md border p-3"
          style={{
            backgroundColor: tokens["components.listingItem.background"],
            borderColor: tokens["components.listingItem.borderColor"],
          }}
        >
          <span className="flex size-9 shrink-0 items-center justify-center" style={iconStyle}>
            <Icon className="size-4" />
          </span>
          <span className="min-w-0">
            <span className="block text-sm font-medium">{title}</span>
            <span className="block text-xs" style={{ color: tokens["colors.textMuted"] }}>
              {description}
            </span>
          </span>
        </div>
      ))}
    </div>
  )
}

export function SubContainerPreview({ tokens }: { tokens: Record<string, string> }) {
  const { t } = useTranslation()
  const subStyle = styleForComponent(tokens, "listingSubContainer")
  const subRadius = componentValue(tokens, "listingSubContainer", "borderRadius")

  // Mirrors the console: the sub-container's own radius rounds all four corners
  // of the box, the first row rounds its top corners, and the last row its
  // bottom corners.
  const firstRowCorners: CSSProperties = { borderRadius: `${subRadius} ${subRadius} 0 0` }
  const lastRowCorners: CSSProperties = { borderRadius: `0 0 ${subRadius} ${subRadius}` }

  return (
    <div
      className="space-y-3 rounded-md border p-4"
      style={{
        backgroundColor: tokens["colors.appBackground"],
        borderColor: tokens["colors.border"],
        color: tokens["colors.textPrimary"],
        fontFamily: tokens["font.family"],
      }}
    >
      <div className="overflow-hidden p-1" style={subStyle}>
        <div className="divide-y">
          {[
            ["environment", "production"],
            ["region", "us-east-1"],
            ["owner", "platform-team"],
          ].map(([key, value], index) => (
            <div
              key={key}
              className="grid grid-cols-[minmax(0,1fr)_minmax(0,2fr)] gap-4 px-3 py-2.5"
              style={index === 0 ? firstRowCorners : index === 2 ? lastRowCorners : undefined}
            >
              <span className="text-sm font-medium">{key}</span>
              <span className="font-mono text-sm" style={{ color: tokens["colors.textMuted"] }}>
                {value}
              </span>
            </div>
          ))}
        </div>
      </div>
      <p className="text-xs" style={{ color: tokens["colors.textMuted"] }}>
        {t("branding.themes.previews.subContainer.note")}
      </p>
    </div>
  )
}

export function OptionCardPreview({ tokens }: { tokens: Record<string, string> }) {
  const { t } = useTranslation()
  const optionStyle = styleForComponent(tokens, "optionCard")
  const hoverStyle: CSSProperties = {
    ...optionStyle,
    backgroundColor: componentValue(tokens, "optionCard", "hoverColor"),
  }

  return (
    <div
      className="space-y-3 rounded-md border p-4"
      style={{
        backgroundColor: tokens["colors.appBackground"],
        borderColor: tokens["colors.border"],
        color: tokens["colors.textPrimary"],
        fontFamily: tokens["font.family"],
      }}
    >
      <div className="flex items-center justify-between gap-3 px-3 py-2.5" style={optionStyle}>
        <div className="flex min-w-0 items-center gap-3">
          <span className="flex size-9 shrink-0 items-center justify-center rounded-md bg-muted text-muted-foreground">
            <Settings className="size-4" />
          </span>
          <div className="min-w-0 space-y-0.5">
            <p className="truncate text-sm font-medium">{t("branding.themes.previews.optionCard.shortcutsTitle")}</p>
            <p className="truncate text-xs" style={{ color: tokens["colors.textMuted"] }}>
              {t("branding.themes.previews.optionCard.shortcutsDescription")}
            </p>
          </div>
        </div>
        <ChevronRight className="size-4 shrink-0 opacity-60" />
      </div>
      <div className="flex items-center justify-between gap-3 px-3 py-2.5" style={hoverStyle}>
        <div className="flex min-w-0 items-center gap-3">
          <span className="flex size-9 shrink-0 items-center justify-center rounded-md bg-muted text-muted-foreground">
            <Shield className="size-4" />
          </span>
          <div className="min-w-0 space-y-0.5">
            <p className="truncate text-sm font-medium">{t("branding.themes.previews.optionCard.securityTitle")}</p>
            <p className="truncate text-xs" style={{ color: tokens["colors.textMuted"] }}>
              {t("branding.themes.previews.optionCard.securityDescription")}
            </p>
          </div>
        </div>
        <ChevronRight className="size-4 shrink-0 opacity-60" />
      </div>
      <p className="text-xs" style={{ color: tokens["colors.textMuted"] }}>
        {t("branding.themes.previews.optionCard.note")}
      </p>
    </div>
  )
}

export function CardComponentPreview({ tokens }: { tokens: Record<string, string> }) {
  const { t } = useTranslation()
  const cardStyle = styleForComponent(tokens, "card")

  return (
    <div
      className="rounded-md border p-4"
      style={{
        backgroundColor: tokens["colors.appBackground"],
        borderColor: tokens["colors.border"],
        color: tokens["colors.textPrimary"],
        fontFamily: tokens["font.family"],
      }}
    >
      <div className="space-y-3 p-4 shadow-xs" style={cardStyle}>
        <p className="text-sm font-semibold">{t("branding.themes.previews.card.title")}</p>
        <p className="text-xs" style={{ color: tokens["colors.textMuted"] }}>
          {t("branding.themes.previews.card.description")}
        </p>
      </div>
    </div>
  )
}

export function AlertPreview({ tokens }: { tokens: Record<string, string> }) {
  const { t } = useTranslation()
  const alertStyle = styleForComponent(tokens, "alert")

  return (
    <div
      className="space-y-3 rounded-md border p-4"
      style={{
        backgroundColor: tokens["colors.appBackground"],
        borderColor: tokens["colors.border"],
        color: tokens["colors.textPrimary"],
        fontFamily: tokens["font.family"],
      }}
    >
      <div className="flex items-start gap-3 px-4 py-3 text-sm" style={alertStyle}>
        <Shield className="mt-0.5 size-4 shrink-0" aria-hidden />
        <div className="min-w-0 space-y-0.5">
          <p className="font-medium">{t("branding.themes.previews.alert.title")}</p>
          <p>{t("branding.themes.previews.alert.description")}</p>
        </div>
      </div>
      <p className="text-xs" style={{ color: tokens["colors.textMuted"] }}>
        {t("branding.themes.previews.alert.note")}
      </p>
    </div>
  )
}
