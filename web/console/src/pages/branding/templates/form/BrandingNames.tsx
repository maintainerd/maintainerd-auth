import { Controller, useFormContext } from "react-hook-form"
import { useTranslation } from "react-i18next"
import { FormCheckboxField, FormInputField } from "@/components/form"
import type { BrandingFormData } from "@/lib/validations"

// The product name, shown when a theme sets none: a value, not copy.
export const DEFAULT_CONSOLE_LOGO_LABEL = "Maintainerd-Auth"

/** The name beside the logo in the console. */
export function ConsoleNameFields({ disabled }: { disabled: boolean }) {
  const { t } = useTranslation()
  const { register, control, formState: { errors } } = useFormContext<BrandingFormData>()
  return (
    <div className="flex flex-col gap-4">
      <FormInputField
        label={t("branding.themes.form.logoLabel")}
        placeholder={DEFAULT_CONSOLE_LOGO_LABEL}
        disabled={disabled}
        error={errors.logo_label?.message}
        description={t("branding.themes.form.consoleLogoLabelDescription")}
        {...register("logo_label")}
      />
      <Controller
        name="show_logo_label"
        control={control}
        render={({ field }) => (
          <FormCheckboxField label={t("branding.themes.form.showLabel")} checked={field.value ?? true} onCheckedChange={field.onChange} disabled={disabled} />
        )}
      />
      <FormInputField
        label={t("branding.themes.form.logoDetail")}
        placeholder={t("branding.themes.form.logoDetailPlaceholder")}
        disabled={disabled}
        error={errors.logo_detail?.message}
        description={t("branding.themes.form.consoleLogoDetailDescription")}
        {...register("logo_detail")}
      />
    </div>
  )
}

/** The name beside the logo on the sign-in and account pages. */
export function IdentityNameFields({ disabled }: { disabled: boolean }) {
  const { t } = useTranslation()
  const { register, control, watch, setValue, formState: { errors } } = useFormContext<BrandingFormData>()
  const presentation = watch("presentation")
  return (
    <div className="flex flex-col gap-4">
      <FormInputField
        id="identity-logo-label"
        label={t("branding.themes.form.logoLabel")}
        placeholder={t("branding.themes.form.companyPlaceholder")}
        disabled={disabled}
        error={errors.identity_logo_label?.message}
        description={t("branding.themes.form.identityLogoLabelDescription")}
        {...register("identity_logo_label")}
      />
      <Controller
        name="identity_show_logo_label"
        control={control}
        render={({ field }) => (
          <FormCheckboxField id="identity-show-label" label={t("branding.themes.form.showLabel")} checked={field.value ?? true} onCheckedChange={field.onChange} disabled={disabled} />
        )}
      />
      <FormInputField
        id="identity-logo-detail"
        label={t("branding.themes.form.logoDetail")}
        value={presentation.logoDetail}
        onChange={(event) => setValue("presentation", { ...presentation, logoDetail: event.target.value }, { shouldDirty: true })}
        disabled={disabled}
        placeholder={t("branding.themes.form.logoDetailPlaceholder")}
        description={t("branding.themes.form.identityLogoDetailDescription")}
      />
    </div>
  )
}
