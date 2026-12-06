import type { CSSProperties } from "react"
import { useTranslation } from "react-i18next"
import { Check } from "lucide-react"
import { cn } from "@maintainerd/maintainerd-ui"
import { STATUS_BADGE_TYPES, BADGE_GROUP_MEMBERS } from "../themeTokens"
import { styleForComponent, componentValue, badgeSizeStyle } from "./previewStyles"

export function SwitchPreview({ tokens }: { tokens: Record<string, string> }) {
  const { t } = useTranslation()
  const switchStyle = styleForComponent(tokens, "switch")
  const uncheckedStyle: CSSProperties = {
    ...switchStyle,
    backgroundColor: componentValue(tokens, "switch", "uncheckedBackground"),
  }
  const thumbStyle: CSSProperties = {
    backgroundColor: componentValue(tokens, "switch", "thumbColor"),
  }

  return (
    <div
      className="grid gap-4 rounded-md border p-4 sm:grid-cols-2"
      style={{
        backgroundColor: tokens["colors.appBackground"],
        borderColor: tokens["colors.border"],
        color: tokens["colors.textPrimary"],
        fontFamily: tokens["font.family"],
      }}
    >
      <SwitchStatePreview label={t("branding.themes.previews.switch.enabled")} checked style={switchStyle} thumbStyle={thumbStyle} />
      <SwitchStatePreview label={t("branding.themes.previews.switch.disabled")} style={uncheckedStyle} thumbStyle={thumbStyle} />
    </div>
  )
}

export function SwitchSubContainerPreview({ tokens }: { tokens: Record<string, string> }) {
  const { t } = useTranslation()
  const boxStyle = styleForComponent(tokens, "switchSubContainer")
  const switchStyle = styleForComponent(tokens, "switch")
  const thumbStyle: CSSProperties = {
    backgroundColor: componentValue(tokens, "switch", "thumbColor"),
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
      <div className="space-y-4 rounded-md border p-4" style={boxStyle}>
        <div className="flex items-center justify-between gap-3">
          <div className="min-w-0 space-y-0.5">
            <p className="text-sm font-medium">{t("branding.themes.previews.switchBox.title")}</p>
            <p className="text-xs" style={{ color: tokens["colors.textMuted"] }}>
              {t("branding.themes.previews.switchBox.description")}
            </p>
          </div>
          <SwitchStatePreview label="" checked style={switchStyle} thumbStyle={thumbStyle} />
        </div>
      </div>
      <p className="text-xs" style={{ color: tokens["colors.textMuted"] }}>
        {t("branding.themes.previews.switchBox.note")}
      </p>
    </div>
  )
}

export function CheckboxSubContainerPreview({ tokens }: { tokens: Record<string, string> }) {
  const { t } = useTranslation()
  const boxStyle = styleForComponent(tokens, "checkboxSubContainer")
  const rowHoverStyle: CSSProperties = {
    backgroundColor: componentValue(tokens, "checkboxSubContainer", "hoverColor"),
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
      <div className="max-h-64 overflow-y-auto rounded-md border divide-y" style={boxStyle}>
        {[
          ["admin", t("branding.themes.previews.checkboxList.admin")],
          ["editor", t("branding.themes.previews.checkboxList.editor")],
          ["viewer", t("branding.themes.previews.checkboxList.viewer")],
        ].map(([title, description], index) => (
          <div
            key={title}
            className="flex items-start gap-3 p-3"
            style={index === 1 ? rowHoverStyle : undefined}
          >
            <span
              aria-hidden
              className={cn(
                "mt-0.5 flex size-4 shrink-0 items-center justify-center rounded-[3px] border",
                index === 0
                  ? "border-primary bg-primary text-primary-foreground"
                  : "border-input",
              )}
            >
              {index === 0 && <Check className="size-3.5" />}
            </span>
            <div className="min-w-0 space-y-0.5">
              <p className="text-sm font-medium">{title}</p>
              <p className="break-words text-xs" style={{ color: tokens["colors.textMuted"] }}>
                {description}
              </p>
            </div>
          </div>
        ))}
      </div>
      <p className="text-xs" style={{ color: tokens["colors.textMuted"] }}>
        {t("branding.themes.previews.checkboxList.note")}
      </p>
    </div>
  )
}

export function BadgeGroupPreview({
  group,
  tokens,
}: {
  group: string
  tokens: Record<string, string>
}) {
  const statuses = BADGE_GROUP_MEMBERS[group] ?? []

  return (
    <div
      className="flex flex-wrap gap-2 rounded-md border p-4"
      style={{
        backgroundColor: tokens["colors.appBackground"],
        borderColor: tokens["colors.border"],
        color: tokens["colors.textPrimary"],
        fontFamily: tokens["font.family"],
      }}
    >
      {statuses.map((status) => (
        <BadgePreviewBadge key={status} status={status} group={group} tokens={tokens} />
      ))}
    </div>
  )
}

export function BadgePreviewBadge({
  status,
  group,
  tokens,
}: {
  status: (typeof STATUS_BADGE_TYPES)[number]
  group: string
  tokens: Record<string, string>
}) {
  const prefix = `components.badges.${group}.`
  const style: CSSProperties = {
    backgroundColor: tokens[`${prefix}background`],
    borderColor: tokens[`${prefix}borderColor`],
    borderStyle: "solid",
    borderWidth: tokens[`${prefix}borderThickness`],
    borderRadius: tokens[`${prefix}borderRadius`],
    color: tokens[`${prefix}textColor`],
    ...badgeSizeStyle(tokens[`${prefix}size`]),
  }

  return (
    <span className="inline-flex items-center gap-1.5 font-medium capitalize" style={style}>
      <span className="size-1.5 rounded-full" style={{ backgroundColor: tokens[`${prefix}dotColor`] }} />
      {status}
    </span>
  )
}

function SwitchStatePreview({
  label,
  checked,
  style,
  thumbStyle,
}: {
  label: string
  checked?: boolean
  style: CSSProperties
  thumbStyle: CSSProperties
}) {
  return (
    <div className="flex items-center gap-3">
      <span
        className="relative inline-flex h-[1.15rem] w-8 shrink-0 items-center shadow-xs"
        style={{
          ...style,
          minHeight: "1.15rem",
          width: "2rem",
        }}
      >
        <span
          className="absolute block size-4 rounded-full"
          style={{
            ...thumbStyle,
            left: 0,
            transform: checked ? "translateX(calc(100% - 2px))" : "translateX(0)",
          }}
        />
      </span>
      <span className="text-sm">{label}</span>
    </div>
  )
}
