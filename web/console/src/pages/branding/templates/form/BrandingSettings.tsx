import type { ReactNode } from "react"
import { useFormContext } from "react-hook-form"
import { useTranslation } from "react-i18next"
import { SegmentedControl, SettingsSection, SettingsSections } from "@maintainerd/maintainerd-ui"
import { THEME_SECTIONS, type ThemeMode } from "@maintainerd/auth-platform/theme/settings"
import { setThemeMode } from "@maintainerd/auth-platform/theme/theme"
import { ThemeSettingsSection } from "@/components/theme/ThemeSettingsSection"
import { FormInputField } from "@/components/form"
import type { BrandingFormData } from "@/lib/validations"
import { BrandingImages } from "./BrandingImages"
import { BrandingLinkFields } from "./BrandingLinkFields"
import { ConsoleNameFields, IdentityNameFields } from "./BrandingNames"

type BrandingSettingsProps = {
  isSystem: boolean
  disabled: boolean
  /** The section that is open; one at a time, so the panel stays short. */
  open: string | null
  onOpen: (section: string | null) => void
  loginTemplate: ReactNode
}

/** Everything a theme can change, in one panel (UIX-386). The fields stay mounted, so closing a section keeps them. */
export function BrandingSettings({ isSystem, disabled, open, onOpen, loginTemplate }: BrandingSettingsProps) {
  const { t } = useTranslation()
  const { register, watch, setValue, formState: { errors } } = useFormContext<BrandingFormData>()
  const [theme, mode] = watch(["theme", "mode"])
  const toggle = (id: string) => (isOpen: boolean) => onOpen(isOpen ? id : null)

  const sections = [
    {
      id: "basic",
      content: (
        <div className="flex flex-col gap-4">
          <FormInputField
            label={t("branding.themes.form.name")}
            placeholder={t("branding.themes.form.namePlaceholder")}
            disabled={disabled || isSystem}
            description={isSystem ? t("branding.themes.form.systemNameDescription") : undefined}
            required
            error={errors.name?.message}
            {...register("name")}
          />
          <FormInputField
            label={t("branding.themes.form.companyName")}
            placeholder={t("branding.themes.form.companyPlaceholder")}
            description={t("branding.themes.form.companyDescription")}
            disabled={disabled}
            error={errors.company_name?.message}
            {...register("company_name")}
          />
        </div>
      ),
    },
    { id: "images", content: <BrandingImages disabled={disabled} /> },
    { id: "consoleApp", content: <ConsoleNameFields disabled={disabled} /> },
    { id: "identityApp", content: <IdentityNameFields disabled={disabled} /> },
    { id: "links", content: <BrandingLinkFields disabled={disabled} /> },
    { id: "loginTemplate", content: loginTemplate },
  ] as const

  return (
    <SettingsSections>
      <PanelHeading title={t("branding.themes.panel.brand")} />
      {sections.map(({ id, content }) => (
        <SettingsSection
          key={id}
          id={`branding-${id}`}
          title={t(`branding.themes.panel.${id}.title`)}
          description={t(`branding.themes.panel.${id}.description`)}
          open={open === id}
          onOpenChange={toggle(id)}
          keepMounted
        >
          {content}
        </SettingsSection>
      ))}
      <PanelHeading title={t("branding.themes.panel.colors")}>
        <SegmentedControl
          label={t("branding.themes.panel.startFrom")}
          value={mode}
          disabled={disabled}
          onChange={(next: ThemeMode) => {
            setValue("theme", setThemeMode(theme, mode, next), { shouldDirty: true })
            setValue("mode", next, { shouldDirty: true })
          }}
          options={[
            { value: "light", label: t("branding.themes.panel.light") },
            { value: "dark", label: t("branding.themes.panel.dark") },
          ]}
        />
      </PanelHeading>
      {THEME_SECTIONS.map((section) => (
        <ThemeSettingsSection
          key={section.id}
          section={section}
          values={theme}
          mode={mode}
          onChange={(next) => setValue("theme", next, { shouldDirty: true })}
          open={open === section.id}
          onOpenChange={toggle(section.id)}
          disabled={disabled}
        />
      ))}
    </SettingsSections>
  )
}

function PanelHeading({ title, children }: { title: string; children?: ReactNode }) {
  return (
    <div className="flex min-h-12 items-center justify-between gap-3 bg-muted/40 px-5 py-2">
      <h2 className="text-xs font-semibold text-muted-foreground">{title}</h2>
      {children}
    </div>
  )
}
