import { type ReactNode, useState } from "react"
import { ChevronDown, Lock } from "lucide-react"
import { Card, CardContent, CardTitle } from "@/components/ui/card"
import { Input } from "@/components/ui/input"
import { tokenId, hexToColorInputValue, type ThemeSection, type ThemeToken } from "../themeTokens"
import type { AuthUiTemplatePresentation, AuthUiTemplate } from "@/lib/branding/authUiTemplates"
import type { LoginPagePreview } from "@/lib/branding/loginPageContent"
import { ButtonTypePreview, ListingPreview, SubContainerPreview, OptionCardPreview, CardComponentPreview, AlertPreview } from "./ComponentPreviews"
import { SwitchPreview, SwitchSubContainerPreview, CheckboxSubContainerPreview, BadgeGroupPreview } from "./ControlPreviews"
import { InputsPreview, TextareaPreview } from "./InputPreviews"
import { ThemeSectionPreview } from "./ThemeSectionPreview"
import type { TopPanelPreviewBranding } from "./previewStyles"
import { SECTION_GROUPS } from "./themeSectionGroups"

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
          <CardTitle className="text-base">{section.title}</CardTitle>
          <span className="block text-sm font-normal text-muted-foreground">{section.description}</span>
        </span>
        <span className="flex shrink-0 items-center gap-2 text-xs font-medium text-muted-foreground">
          {section.tokens.length} settings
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
              const groupTokens = section.tokens.filter((t) => t.group === group.component)
              return (
                <div key={group.component} className="space-y-4">
                  <div className="flex items-baseline justify-between gap-4">
                    <div>
                      <h4 className="text-sm font-semibold">{group.title}</h4>
                      <p className="text-xs text-muted-foreground">{group.description}</p>
                    </div>
                    <span className="shrink-0 text-xs font-medium text-muted-foreground">
                      {groupTokens.length} settings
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
                    <ButtonTypePreview component={group.component} label={group.label} tokens={tokens} />
                  )}
                  <div className="divide-y rounded-md border bg-background/40 px-4">
                    {groupTokens.map((t) => (
                      <ThemeTokenRow
                        key={tokenId(t)}
                        token={t}
                        value={tokens[tokenId(t)] ?? ""}
                        disabled={disabled}
                        onChange={(v) => onTokenChange(tokenId(t), v)}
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
              {section.tokens.map((t) => (
                <ThemeTokenRow
                  key={tokenId(t)}
                  token={t}
                  value={tokens[tokenId(t)] ?? ""}
                  disabled={disabled}
                  onChange={(v) => onTokenChange(tokenId(t), v)}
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
  if (token.kind === "heading") {
    return (
      <div className="py-2 first:pt-0">
        <h4 className="text-sm font-semibold">{token.label}</h4>
      </div>
    )
  }

  const isColor = token.kind === "color"

  return (
    <div className="grid grid-cols-1 items-center gap-2 py-3 sm:grid-cols-[1fr_300px]">
      <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5">
        <Lock className="size-3 shrink-0 text-muted-foreground/60" aria-hidden />
        <span className="text-sm font-medium">{token.label}</span>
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
            aria-label={`${token.label} color picker`}
          />
          <Input
            value={value}
            onChange={(e) => onChange(e.target.value)}
            disabled={disabled}
            placeholder="#000000"
            className="font-mono text-sm"
            aria-label={`${token.label} value`}
          />
        </div>
      ) : token.kind === "select" ? (
        <select
          value={value}
          onChange={(e) => onChange(e.target.value)}
          disabled={disabled}
          className="border-input h-10 w-full rounded-md border bg-transparent px-3.5 py-2 text-sm outline-none transition-[color,box-shadow] focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background disabled:pointer-events-none disabled:cursor-not-allowed disabled:opacity-50"
          aria-label={`${token.label} value`}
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
          placeholder={token.path.join(".") === "font.family" ? "Inter, system-ui, sans-serif" : "1px"}
          aria-label={`${token.label} value`}
        />
      )}
    </div>
  )
}
