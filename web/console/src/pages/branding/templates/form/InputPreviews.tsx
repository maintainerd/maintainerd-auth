import type { CSSProperties, ReactNode } from "react"
import { useTranslation } from "react-i18next"
import {
  CalendarDays,
  Check,
  ChevronDown,
  ChevronsUpDown,
  Eye,
  Globe2,
  Hash,
  Lock,
  Mail,
  Phone,
  Search,
  Upload,
} from "lucide-react"
import { inputControlStyle, joinedPhoneSegmentStyle, tokensFallback, withAlpha, styleForComponent, componentValue } from "./previewStyles"

// Sample field values: data, not copy.
const SAMPLE_PHONE = "(555) 123-4567"
const SAMPLE_SCOPES = "openid, profile, email"

export function InputsPreview({ tokens }: { tokens: Record<string, string> }) {
  const { t } = useTranslation()
  const inputStyle = styleForComponent(tokens, "input")
  const datePickerStyle = styleForComponent(tokens, "datePicker")
  const selectStyle: CSSProperties = {
    ...inputStyle,
    paddingLeft: "0.75rem",
    paddingRight: "0.75rem",
  }
  const secondaryButtonStyle = styleForComponent(tokens, "secondaryButton")
  const errorStyle: CSSProperties = {
    ...inputStyle,
    borderColor: "#ef4444",
    boxShadow: "0 0 0 3px rgba(239,68,68,0.14)",
  }
  const hoverStyle: CSSProperties = {
    ...inputStyle,
    backgroundColor: componentValue(tokens, "input", "hoverColor"),
  }

  return (
    <div
      className="space-y-5 rounded-md border p-4"
      style={{
        backgroundColor: tokens["colors.appBackground"],
        borderColor: tokens["colors.border"],
        color: tokens["colors.textPrimary"],
        fontFamily: tokens["font.family"],
      }}
    >
      <div className="grid gap-4 md:grid-cols-2">
        <InputPreviewField label={t("branding.themes.previews.inputs.text")} value="Maintainerd Console" style={inputStyle} />
        <InputPreviewField label={t("branding.themes.previews.inputs.search")} value={t("branding.themes.previews.inputs.searchValue")} icon={<Search className="size-4" />} style={hoverStyle} />
        <InputPreviewField label={t("branding.themes.previews.inputs.email")} value="admin@example.com" icon={<Mail className="size-4" />} style={inputStyle} />
        <InputPreviewField label="URL" value="https://auth.example.com" icon={<Globe2 className="size-4" />} style={inputStyle} />
        <InputPreviewField
          label={t("branding.themes.previews.inputs.password")}
          value="************"
          icon={<Lock className="size-4" />}
          rightIcon={<Eye className="size-4" />}
          style={inputStyle}
        />
        <InputPreviewField label={t("branding.themes.previews.inputs.number")} value="300" icon={<Hash className="size-4" />} style={inputStyle} />
        <InputPreviewField label={t("branding.themes.previews.inputs.phone")} value="+1 555 123 4567" icon={<Phone className="size-4" />} style={inputStyle} />
        <InputPreviewSelect label={t("branding.themes.previews.inputs.select")} value={t("branding.themes.previews.inputs.systemTenant")} style={selectStyle} />
        <InputPreviewField
          label={t("branding.themes.previews.inputs.datePicker")}
          value="08/02/2026"
          rightIcon={<CalendarDays className="size-4" />}
          style={{
            ...datePickerStyle,
            borderColor: tokens["colors.primary"],
            boxShadow: `0 0 0 3px ${withAlpha(tokens["colors.primary"], 0.2)}`,
          }}
        />
        <InputPreviewField label={t("branding.themes.previews.inputs.disabled")} value={t("branding.themes.previews.inputs.lockedValue")} style={{ ...inputStyle, opacity: 0.5 }} />
      </div>

      <div className="grid gap-4 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
        <InputPreviewPhoneWithCountry inputStyle={inputStyle} />
        <InputPreviewScope inputStyle={inputStyle} buttonStyle={secondaryButtonStyle} />
      </div>

      <div className="grid gap-4 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
        <InputPreviewTextarea style={inputStyle} />
        <InputPreviewFileUpload tokens={tokens} inputStyle={inputStyle} buttonStyle={secondaryButtonStyle} />
      </div>

      <InputPreviewField
        label={t("branding.themes.previews.inputs.validationError")}
        value="missing-domain"
        description={t("branding.themes.previews.inputs.validationErrorDescription")}
        error={t("branding.themes.previews.inputs.validationErrorMessage")}
        style={errorStyle}
      />
    </div>
  )
}

export function InputPreviewField({
  label,
  value,
  icon,
  rightIcon,
  description,
  error,
  labelAction,
  style,
}: {
  label: string
  value: string
  icon?: ReactNode
  rightIcon?: ReactNode
  description?: string
  error?: string
  labelAction?: string
  style: CSSProperties
}) {
  return (
    // space-y-3 matches the shared <Field> primitive's gap-3, so the preview
    // reproduces the label→input distance the real apps actually render.
    <div className="space-y-3">
      {labelAction ? (
        <div className="flex items-center justify-between gap-2">
          <InputPreviewLabel>{label}</InputPreviewLabel>
          <span className="text-sm font-medium text-primary underline-offset-4">{labelAction}</span>
        </div>
      ) : (
        <InputPreviewLabel>{label}</InputPreviewLabel>
      )}
      <div
        className="flex h-10 w-full min-w-0 items-center gap-2 px-3.5 py-2 text-base transition-[color,box-shadow] outline-none md:text-sm"
        style={inputControlStyle(style)}
      >
        {icon && <span className="shrink-0 opacity-60">{icon}</span>}
        <span className="min-w-0 flex-1 truncate">{value}</span>
        {rightIcon && (
          <span className="flex h-full shrink-0 items-center px-0.5 opacity-60">
            {rightIcon}
          </span>
        )}
      </div>
      {description && !error && (
        <p className="text-sm leading-normal text-muted-foreground">{description}</p>
      )}
      {error && <p className="text-sm leading-normal text-destructive-text">{error}</p>}
    </div>
  )
}

function InputPreviewSelect({
  label,
  value,
  style,
}: {
  label: string
  value: string
  style: CSSProperties
}) {
  const { t } = useTranslation()
  return (
    <div className="space-y-1.5">
      <InputPreviewLabel>{label}</InputPreviewLabel>
      <div className="relative">
        <div
          className="flex h-10 w-full min-w-0 items-center justify-between gap-2 px-3 py-2 text-base transition-[color,box-shadow] outline-none md:text-sm"
          style={inputControlStyle(style)}
        >
          <span className="min-w-0 flex-1 truncate">{value}</span>
          <ChevronDown className="size-4 shrink-0 opacity-50" />
        </div>
        <div
          className="absolute left-0 top-11 z-10 hidden w-full rounded-md border p-1 shadow-md sm:block"
          style={{
            backgroundColor: tokensFallback(style.backgroundColor, "#ffffff"),
            borderColor: style.borderColor,
            color: style.color,
          }}
        >
          {[t("branding.themes.previews.inputs.systemTenant"), t("branding.themes.previews.inputs.acmeTenant"), t("branding.themes.previews.inputs.disabledOption")].map((item, index) => (
            <div
              key={item}
              className="flex items-center gap-2 rounded-sm px-2 py-1.5 text-sm"
              style={{ backgroundColor: index === 1 ? "rgba(148,163,184,0.16)" : "transparent", opacity: index === 2 ? 0.5 : 1 }}
            >
              <span className="min-w-0 flex-1 truncate">{item}</span>
              {index === 0 && <Check className="size-3.5" />}
            </div>
          ))}
        </div>
      </div>
    </div>
  )
}

function InputPreviewPhoneWithCountry({
  inputStyle,
}: {
  inputStyle: CSSProperties
}) {
  const { t } = useTranslation()
  const countrySegmentStyle = joinedPhoneSegmentStyle(inputStyle, "left")
  const phoneSegmentStyle = joinedPhoneSegmentStyle(inputStyle, "right")

  return (
    <div className="space-y-1.5">
      <InputPreviewLabel>{t("branding.themes.previews.inputs.phoneWithCountry")}</InputPreviewLabel>
      <div className="flex">
        <div
          className="flex h-10 w-[100px] shrink-0 items-center justify-between gap-1.5 px-3 text-base transition-[color,box-shadow] outline-none md:text-sm"
          style={countrySegmentStyle}
        >
          <span className="text-sm font-medium">US</span>
          <span>+1</span>
          <ChevronsUpDown className="size-3 shrink-0 opacity-50" />
        </div>
        <div
          className="flex h-10 min-w-0 flex-1 items-center px-3.5 py-2 text-base transition-[color,box-shadow] outline-none md:text-sm"
          style={phoneSegmentStyle}
        >
          <span className="truncate">{SAMPLE_PHONE}</span>
        </div>
      </div>
    </div>
  )
}

function InputPreviewScope({
  inputStyle,
  buttonStyle,
}: {
  inputStyle: CSSProperties
  buttonStyle: CSSProperties
}) {
  const { t } = useTranslation()
  return (
    <div className="space-y-1.5">
      <InputPreviewLabel>{t("branding.themes.previews.inputs.scopePicker")}</InputPreviewLabel>
      <div className="flex gap-2">
        <div className="flex h-10 min-w-0 flex-1 items-center px-3.5 py-2 text-sm" style={inputControlStyle(inputStyle)}>
          <span className="truncate">{SAMPLE_SCOPES}</span>
        </div>
        <div className="flex h-10 shrink-0 items-center gap-1.5 px-3 text-sm font-medium" style={inputControlStyle(buttonStyle)}>
          {t("branding.themes.previews.inputs.browse")}
          <ChevronsUpDown className="size-3.5 opacity-60" />
        </div>
      </div>
    </div>
  )
}

function InputPreviewTextarea({ style }: { style: CSSProperties }) {
  const { t } = useTranslation()
  return (
    <div className="space-y-1.5">
      <InputPreviewLabel>{t("branding.themes.previews.inputs.textarea")}</InputPreviewLabel>
      <div className="min-h-16 w-full px-3 py-2 text-base shadow-xs transition-[color,box-shadow] outline-none md:text-sm" style={inputControlStyle(style)}>
        <p>{t("branding.themes.previews.inputs.textareaValue")}</p>
      </div>
    </div>
  )
}

function InputPreviewFileUpload({
  tokens,
  inputStyle,
  buttonStyle,
}: {
  tokens: Record<string, string>
  inputStyle: CSSProperties
  buttonStyle: CSSProperties
}) {
  const { t } = useTranslation()
  return (
    <div className="space-y-1.5">
      <InputPreviewLabel>{t("branding.themes.previews.inputs.fileUpload")}</InputPreviewLabel>
      <div
        className="relative flex min-h-[8.5rem] flex-col items-center justify-center rounded-lg border border-dashed p-6 text-center transition-colors"
        style={{
          backgroundColor: inputStyle.backgroundColor,
          borderColor: inputStyle.borderColor ?? tokens["colors.textMuted"],
          borderRadius: inputStyle.borderRadius,
          color: inputStyle.color,
        }}
      >
        <Upload className="mb-3 size-9 opacity-60" />
        <p className="text-sm font-medium">{t("branding.themes.previews.inputs.fileUploadPrompt")}</p>
        <p className="mt-1 text-xs" style={{ color: tokens["colors.textMuted"] }}>
          {t("branding.themes.previews.inputs.fileUploadHint")}
        </p>
        <span className="mt-3 inline-flex h-9 items-center px-3 text-sm font-medium" style={inputControlStyle(buttonStyle)}>
          {t("branding.themes.previews.inputs.chooseFile")}
        </span>
      </div>
    </div>
  )
}

function InputPreviewLabel({ children }: { children: ReactNode }) {
  return <div className="flex w-fit gap-2 text-sm font-medium leading-snug">{children}</div>
}

export function TextareaPreview({ tokens }: { tokens: Record<string, string> }) {
  const { t } = useTranslation()
  const textareaStyle = styleForComponent(tokens, "textarea")
  const hoverStyle: CSSProperties = {
    ...textareaStyle,
    backgroundColor: componentValue(tokens, "textarea", "hoverColor"),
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
      <div className="grid gap-4 lg:grid-cols-2">
        <div className="space-y-1.5">
          <p className="text-sm font-medium">{t("branding.themes.previews.inputs.textarea")}</p>
          <div className="min-h-16 w-full px-3 py-2 text-base outline-none md:text-sm" style={inputControlStyle(textareaStyle)}>
            <p>{t("branding.themes.previews.inputs.textareaValue")}</p>
          </div>
        </div>
        <div className="space-y-1.5">
          <p className="text-sm font-medium">{t("branding.themes.previews.inputs.textareaHover")}</p>
          <div className="min-h-16 w-full px-3 py-2 text-base outline-none md:text-sm" style={inputControlStyle(hoverStyle)}>
            <p>{t("branding.themes.previews.inputs.textareaHoverValue")}</p>
          </div>
        </div>
      </div>
      <p className="text-xs" style={{ color: tokens["colors.textMuted"] }}>
        {t("branding.themes.previews.inputs.textareaNote")}
      </p>
    </div>
  )
}
