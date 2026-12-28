import { type ReactNode, useState } from "react"
import { useTranslation } from "react-i18next"
import { ChevronDown, Lock } from "lucide-react"
import { Card, CardContent, Input } from "@maintainerd/maintainerd-ui"
import { CardTitle } from "@/components/card/CardTitle"
import { tokenId, tokenLabel, hexToColorInputValue, isCssColor, type ThemeSection, type ThemeToken } from "../themeTokens"
import type { AuthUiTemplatePresentation, AuthUiTemplate } from "@/lib/branding/authUiTemplates"
import type { LoginPagePreview } from "@/lib/branding/loginPageContent"
import { ButtonTypePreview, ListingPreview, SubContainerPreview, OptionCardPreview, CardComponentPreview, AlertPreview } from "./ComponentPreviews"
import { SwitchPreview, SwitchSubContainerPreview, CheckboxSubContainerPreview, BadgeGroupPreview } from "./ControlPreviews"
import { InputsPreview, TextareaPreview } from "./InputPreviews"
import { ThemeSectionPreview } from "./ThemeSectionPreview"
import type { TopPanelPreviewBranding } from "./previewStyles"
import { SECTION_GROUPS } from "./themeSectionGroups"

// Sample CSS values shown as placeholders; values, not copy.
const COLOR_SAMPLE = "#000000"
const FONT_FAMILY_SAMPLE = "Inter, system-ui, sans-serif"
const SIZE_SAMPLE = "1px"

export function ThemeSectionEditor({
  section,
  tokens,
  previewBranding,
  loginPreviewBranding,
  selectedTemplate,
  selectedLoginPage,
  loginTemplatePresentation,
  loginTemplateSelector,
  disabled,
  onTokenChange,
}: {
  section: ThemeSection
  tokens: Record<string, string>
  previewBranding: TopPanelPreviewBranding
  loginPreviewBranding: TopPanelPreviewBranding
  selectedTemplate: AuthUiTemplate
  selectedLoginPage: LoginPagePreview
  loginTemplatePresentation: AuthUiTemplatePresentation
  loginTemplateSelector?: ReactNode
  disabled?: boolean
  onTokenChange: (id: string, value: string) => void
}) {
  const { t } = useTranslation()
  const sideBySide = section.id === "side-panel"
  const groups = SECTION_GROUPS[section.id]
  const [isOpen, setIsOpen] = useState(false)
  const sectionContentId = `theme-section-${section.id}`

  return (
    <Card className="gap-0 overflow-hidden !py-0">
      <button
        type="button"
        className="flex w-full items-center justify-between gap-4 px-6 py-3 text-left transition-colors hover:bg-muted/30 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2"
        aria-expanded={isOpen}
        aria-controls={sectionContentId}
        onClick={() => setIsOpen((open) => !open)}
      >
        <span className="min-w-0 space-y-1">
          <CardTitle className="text-base">{t(section.titleKey)}</CardTitle>
          <span className="block text-sm font-normal text-muted-foreground">{t(section.descriptionKey)}</span>
        </span>
        <span className="flex shrink-0 items-center gap-2 text-xs font-medium text-muted-foreground">
          {t("branding.themes.editor.settingsCount", { count: section.tokens.length })}
          <ChevronDown
            className={`size-4 transition-transform ${isOpen ? "rotate-180" : ""}`}
            aria-hidden
          />
        </span>
      </button>
      {isOpen &&
         (groups ? (
          <CardContent id={sectionContentId} className="space-y-10 border-t py-6">
            {section.id === "top-panel" && (
              <ThemeSectionPreview
                sectionId={section.id}
                tokens={tokens}
                previewBranding={previewBranding}
                loginPreviewBranding={loginPreviewBranding}
                selectedTemplate={selectedTemplate}
                selectedLoginPage={selectedLoginPage}
                loginTemplatePresentation={loginTemplatePresentation}
              />
            )}
            {section.id === "side-panel" && (
              <ThemeSectionPreview
                sectionId={section.id}
                tokens={tokens}
                previewBranding={previewBranding}
                loginPreviewBranding={loginPreviewBranding}
                selectedTemplate={selectedTemplate}
                selectedLoginPage={selectedLoginPage}
                loginTemplatePresentation={loginTemplatePresentation}
              />
            )}
            {groups.map((group) => {
              const groupTokens = section.tokens.filter((token) => token.group === group.component)
              return (
                <div key={group.component} className="space-y-4">
                  <div className="flex items-baseline justify-between gap-4">
                    <div>
                      <h3 className="text-sm font-semibold">{t(group.titleKey)}</h3>
                      <p className="text-xs text-muted-foreground">{t(group.descriptionKey)}</p>
                    </div>
                    <span className="shrink-0 text-xs font-medium text-muted-foreground">
                      {t("branding.themes.editor.settingsCount", { count: groupTokens.length })}
                    </span>
                  </div>
                  {section.id === "badges" ? (
                    <BadgeGroupPreview group={group.component} tokens={tokens} />
                  ) : section.id === "top-panel" || section.id === "side-panel" ? null : section.id === "card" ? (
                    group.component === "listing-card" ? (
                      <ListingPreview tokens={tokens} />
                    ) : group.component === "sub-container" ? (
                      <SubContainerPreview tokens={tokens} />
                    ) : group.component === "option-card" ? (
                      <OptionCardPreview tokens={tokens} />
                    ) : group.component === "alert" ? (
                      <AlertPreview tokens={tokens} />
                    ) : (
                      <CardComponentPreview tokens={tokens} />
                    )
                  ) : section.id === "inputs" ? (
                    group.component === "switch" ? (
                      <SwitchPreview tokens={tokens} />
                    ) : group.component === "switch-sub-container" ? (
                      <SwitchSubContainerPreview tokens={tokens} />
                    ) : group.component === "checkbox-sub-container" ? (
                      <CheckboxSubContainerPreview tokens={tokens} />
                    ) : group.component === "textarea" ? (
                      <TextareaPreview tokens={tokens} />
                    ) : (
                      <InputsPreview tokens={tokens} />
                    )
                  ) : (
                    <ButtonTypePreview component={group.component} label={t(group.labelKey)} tokens={tokens} />
                  )}
                  <div className="divide-y rounded-md border bg-background/40 px-4">
                    {groupTokens.map((token) => (
                      <ThemeTokenRow
                        key={tokenId(token)}
                        token={token}
                        value={tokens[tokenId(token)] ?? ""}
                        disabled={disabled}
                        onChange={(v) => onTokenChange(tokenId(token), v)}
                      />
                    ))}
                  </div>
                </div>
              )
            })}
          </CardContent>
        ) : (
          <CardContent
            id={sectionContentId}
            className={sideBySide ? "grid gap-6 border-t py-6 lg:grid-cols-[minmax(280px,0.9fr)_minmax(0,1.1fr)]" : "space-y-6 border-t py-6"}
          >
            <div className={sideBySide ? "self-start lg:sticky lg:top-20" : undefined}>
              {loginTemplateSelector && (
                <div className="mb-4 rounded-md border bg-background/40 p-4">
                  {loginTemplateSelector}
                </div>
              )}
              <ThemeSectionPreview
                sectionId={section.id}
                tokens={tokens}
                previewBranding={previewBranding}
                loginPreviewBranding={loginPreviewBranding}
                selectedTemplate={selectedTemplate}
                selectedLoginPage={selectedLoginPage}
                loginTemplatePresentation={loginTemplatePresentation}
              />
            </div>
            <div className="divide-y rounded-md border bg-background/40 px-4">
              {section.tokens.map((token) => (
                <ThemeTokenRow
                  key={tokenId(token)}
                  token={token}
                  value={tokens[tokenId(token)] ?? ""}
                  disabled={disabled}
                  onChange={(v) => onTokenChange(tokenId(token), v)}
                />
              ))}
            </div>
          </CardContent>
        ))}
    </Card>
  )
}

function ThemeTokenRow({
  token,
  value,
  disabled,
  onChange,
}: {
  token: ThemeToken
  value: string
  disabled?: boolean
  onChange: (v: string) => void
}) {
  const { t } = useTranslation()
  const label = tokenLabel(token)
  if (token.kind === "heading") {
    return (
      <div className="py-2 first:pt-0">
        <h3 className="text-sm font-semibold">{label}</h3>
      </div>
    )
  }

  const isColor = token.kind === "color"
  const notAColor = isColor && !isCssColor(value)
  const errorId = `${tokenId(token)}-error`

  return (
    <div className="grid grid-cols-1 items-center gap-2 py-3 sm:grid-cols-[1fr_300px]">
      <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5">
        <Lock className="size-3 shrink-0 text-muted-foreground/60" aria-hidden />
        <span className="text-sm font-medium">{label}</span>
        <code className="text-[11px] text-muted-foreground">
          {token.path.join(".")}
        </code>
      </div>
      {isColor ? (
        <div className="flex items-center gap-2">
          <span
            className="size-8 shrink-0 border bg-[linear-gradient(45deg,#e5e7eb_25%,transparent_25%),linear-gradient(-45deg,#e5e7eb_25%,transparent_25%),linear-gradient(45deg,transparent_75%,#e5e7eb_75%),linear-gradient(-45deg,transparent_75%,#e5e7eb_75%)] bg-[length:8px_8px] bg-[position:0_0,0_4px,4px_-4px,-4px_0px]"
            aria-hidden
          >
            <span
              className="block size-full rounded-[inherit]"
              style={{ backgroundColor: value || "transparent" }}
            />
          </span>
          <Input
            type="color"
            value={hexToColorInputValue(value)}
            onChange={(e) => onChange(e.target.value)}
            disabled={disabled}
            className="h-9 w-12 shrink-0 cursor-pointer rounded-none p-0"
            aria-label={t("branding.themes.editor.colorPicker", { label })}
          />
          <Input
            value={value}
            onChange={(e) => onChange(e.target.value)}
            disabled={disabled}
            placeholder={COLOR_SAMPLE}
            className="font-mono text-sm"
            aria-label={t("branding.themes.editor.value", { label })}
            aria-invalid={notAColor || undefined}
            aria-describedby={notAColor ? errorId : undefined}
          />
        </div>
      ) : token.kind === "select" ? (
        <select
          value={value}
          onChange={(e) => onChange(e.target.value)}
          disabled={disabled}
          className="border-input h-10 w-full rounded-md border bg-transparent px-3.5 py-2 text-sm outline-none transition-[color,box-shadow] focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background disabled:pointer-events-none disabled:cursor-not-allowed disabled:opacity-50"
          aria-label={t("branding.themes.editor.value", { label })}
        >
          {(token.options ?? []).map((option) => (
            <option key={option} value={option}>
              {option.toUpperCase()}
            </option>
          ))}
        </select>
      ) : (
        <Input
          value={value}
          onChange={(e) => onChange(e.target.value)}
          disabled={disabled}
          placeholder={token.path.join(".") === "font.family" ? FONT_FAMILY_SAMPLE : SIZE_SAMPLE}
          aria-label={t("branding.themes.editor.value", { label })}
        />
      )}
      {notAColor && (
        <p id={errorId} role="alert" className="text-sm text-destructive sm:col-start-2">{t("branding.themes.editor.notAColor")}</p>
      )}
    </div>
  )
}
