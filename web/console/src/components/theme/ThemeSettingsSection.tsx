import * as React from "react"
import { RotateCcw } from "lucide-react"
import type { ParseKeys } from "i18next"
import { useTranslation } from "react-i18next"
import {
  Button,
  Input,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
  SettingsSection,
  cn,
} from "@maintainerd/maintainerd-ui"
import type { ThemeMode, ThemeSetting, ThemeSettingSection } from "@maintainerd/auth-platform/theme/settings"
import { changedSettings, isThemeColor, setThemeValue, type ThemeValues } from "@maintainerd/auth-platform/theme/theme"
import { settingLabelKey } from "./settingLabel"

type ThemeSettingsSectionProps = {
  /** One of THEME_SECTIONS. */
  section: ThemeSettingSection
  values: ThemeValues
  mode: ThemeMode
  onChange: (values: ThemeValues) => void
  open: boolean
  onOpenChange: (open: boolean) => void
  disabled?: boolean
}

/** One part of the theme editor: its settings, which of them were changed, and the way back (UIX-387). */
export function ThemeSettingsSection({ section, values, mode, onChange, open, onOpenChange, disabled }: ThemeSettingsSectionProps) {
  const { t } = useTranslation()
  const changed = new Set(changedSettings(values, mode))
  const count = section.groups.flatMap((group) => group.settings).filter(({ id }) => changed.has(id)).length
  return (
    <SettingsSection
      id={`theme-${section.id}`}
      title={t(`branding.themes.look.sections.${section.id}.title` as ParseKeys)}
      description={t(`branding.themes.look.sections.${section.id}.description` as ParseKeys)}
      meta={t("branding.themes.look.editor.changed", { count })}
      open={open}
      onOpenChange={onOpenChange}
    >
      <div className="flex flex-col gap-6">
        {section.groups.map((group) => {
          const title = t(`branding.themes.look.groups.${group.id}` as ParseKeys)
          return (
            <fieldset key={group.id} className="min-w-0">
              <legend className="mb-1 text-sm font-semibold">{title}</legend>
              <div className="divide-y">
                {group.settings.map((setting) => (
                  <SettingRow
                    key={setting.id}
                    setting={setting}
                    group={title}
                    value={values[setting.id] ?? ""}
                    isChanged={changed.has(setting.id)}
                    disabled={disabled}
                    onChange={(value) => onChange(setThemeValue(values, mode, setting.id, value))}
                  />
                ))}
              </div>
            </fieldset>
          )
        })}
      </div>
    </SettingsSection>
  )
}

type SettingRowProps = {
  setting: ThemeSetting
  group: string
  value: string
  isChanged: boolean
  disabled?: boolean
  onChange: (value: string) => void
}

function SettingRow({ setting, group, value, isChanged, disabled, onChange }: SettingRowProps) {
  const { t } = useTranslation()
  const label = t(settingLabelKey(setting.id))
  // While it is typed a value can be empty or half a colour; the theme keeps what was there.
  const [draft, setDraft] = React.useState<string | null>(null)
  const shown = draft ?? value
  const isWrong = setting.kind === "color" && !isThemeColor(shown)
  const name = `${group}: ${label}`
  const errorId = React.useId()

  const type = (next: string) => {
    setDraft(next)
    if (next.trim()) onChange(next)
  }
  const reset = () => {
    setDraft(null)
    onChange("")
  }

  return (
    <div className="flex flex-wrap items-center gap-x-3 gap-y-1.5 py-2" data-slot="theme-setting">
      <span className={cn("min-w-28 flex-1 text-sm", isChanged && "font-semibold")}>{label}</span>
      <span className="flex w-full items-center gap-2 sm:w-56">
        {setting.kind === "color" && (
          <span className="relative size-9 shrink-0 overflow-hidden rounded-md border" style={{ backgroundColor: isWrong ? undefined : shown }}>
            <input
              type="color"
              aria-label={`${name}, ${t("branding.themes.look.editor.pick")}`}
              value={/^#[0-9a-f]{6}$/i.test(shown) ? shown : "#000000"}
              disabled={disabled}
              onChange={(event) => { setDraft(null); onChange(event.target.value) }}
              className="absolute inset-0 size-full cursor-pointer opacity-0"
            />
          </span>
        )}
        {setting.kind === "size" ? (
          <Select value={value} disabled={disabled} onValueChange={onChange}>
            <SelectTrigger aria-label={name} className="w-full"><SelectValue /></SelectTrigger>
            <SelectContent>
              <SelectItem value="sm">{t("branding.themes.look.editor.small")}</SelectItem>
              <SelectItem value="md">{t("branding.themes.look.editor.medium")}</SelectItem>
              <SelectItem value="lg">{t("branding.themes.look.editor.large")}</SelectItem>
            </SelectContent>
          </Select>
        ) : (
          <Input
            aria-label={name}
            aria-invalid={isWrong || undefined}
            aria-describedby={isWrong ? errorId : undefined}
            value={shown}
            disabled={disabled}
            spellCheck={false}
            className="min-w-0 font-mono text-xs"
            onChange={(event) => type(event.target.value)}
            onBlur={() => { if (draft !== null && !draft.trim()) reset(); else if (!isWrong) setDraft(null) }}
          />
        )}
        <Button
          type="button"
          variant="ghost"
          size="icon"
          className={cn("size-9 shrink-0", !isChanged && "invisible")}
          disabled={disabled || !isChanged}
          aria-label={`${name}, ${t("branding.themes.look.editor.reset")}`}
          title={t("branding.themes.look.editor.reset")}
          onClick={reset}
        >
          <RotateCcw className="size-4" />
        </Button>
      </span>
      {isWrong && <p id={errorId} role="alert" className="w-full text-xs text-destructive-text">{t("branding.themes.look.editor.wrongColor")}</p>}
    </div>
  )
}
