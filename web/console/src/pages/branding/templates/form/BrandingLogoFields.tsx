import { useState } from "react"
import { Controller, useFormContext } from "react-hook-form"
import { useTranslation } from "react-i18next"
import { Separator } from "@maintainerd/maintainerd-ui"
import { FormCheckboxField, FormInputField } from "@/components/form"
import { FormFileUploadField, FormUrlField } from "@/components/inputs"
import type { BrandingFormData } from "@/lib/validations"
import { DEFAULT_CONSOLE_LOGO_LABEL, uploadedLogoUrl } from "./previewStyles"

// A sample URL: a value, not copy.
const LOGO_URL_SAMPLE = "https://…/logo.svg"
const LOGO_TYPES = ["image/png", "image/jpeg", "image/webp"]
const LOGO_MAX_BYTES = 262144

/** The logo (by URL or upload) and the console and identity logo labels of the branding form (UIX-016). */
export function BrandingLogoFields({ disabled }: { disabled: boolean }) {
  const { t } = useTranslation()
  const { register, control, watch, setValue, formState: { errors } } = useFormContext<BrandingFormData>()
  // A rejected file is reported on the upload field; it never reaches the form values.
  const [logoFileError, setLogoFileError] = useState<string | null>(null)
  const logoMode = watch("logo_mode")
  const presentation = watch("presentation")
  const logoPreview = uploadedLogoUrl(watch("logo_data"), watch("logo_content_type"))
  const setLogoMode = (mode: "url" | "file") => setValue("logo_mode", mode, { shouldDirty: true })

  const handleLogoFile = async (file: File | null) => {
    if (!file) return
    setLogoFileError(null)
    if (!LOGO_TYPES.includes(file.type)) {
      setLogoFileError(t("branding.themes.form.logoFileType"))
      return
    }
    if (file.size > LOGO_MAX_BYTES) {
      setLogoFileError(t("branding.themes.form.logoFileSize"))
      return
    }
    setValue("logo_data", await toBase64(file), { shouldDirty: true })
    setValue("logo_content_type", file.type, { shouldDirty: true })
  }

  return (
    <>
      <div className="space-y-4">
        <div className="flex items-center justify-between gap-3">
          <div>
            <span className="text-sm font-medium leading-none">{t("branding.themes.form.logo")}</span>
            <p className="mt-1 text-xs text-muted-foreground">
              {t("branding.themes.form.logoDescription")}
            </p>
          </div>
          <div className="flex shrink-0 rounded-md border text-xs overflow-hidden" role="group" aria-label={t("branding.themes.form.logo")}>
            <button
              type="button"
              className={`px-3 py-1.5 transition-colors ${logoMode === 'url' ? 'bg-primary text-primary-foreground' : 'bg-background text-muted-foreground hover:text-foreground'}`}
              aria-pressed={logoMode === 'url'}
              onClick={() => setLogoMode('url')}
              disabled={disabled}
            >
              URL
            </button>
            <button
              type="button"
              className={`px-3 py-1.5 transition-colors ${logoMode === 'file' ? 'bg-primary text-primary-foreground' : 'bg-background text-muted-foreground hover:text-foreground'}`}
              aria-pressed={logoMode === 'file'}
              onClick={() => setLogoMode('file')}
              disabled={disabled}
            >
              {t("branding.themes.form.logoModeUpload")}
            </button>
          </div>
        </div>
        {logoMode === 'url' ? (
          <FormUrlField
            label={t("branding.themes.form.logoUrl")}
            placeholder={LOGO_URL_SAMPLE}
            disabled={disabled}
            error={errors.logo_url?.message}
            {...register("logo_url")}
          />
        ) : (
          <div className="flex flex-col gap-2">
            <FormFileUploadField
              label={t("branding.themes.form.logoFile")}
              description={t("branding.themes.form.logoFileHint")}
              accept="image/png,image/jpeg,image/webp"
              disabled={disabled}
              error={logoFileError ?? undefined}
              onChange={handleLogoFile}
            />
            {logoPreview && (
              <img
                src={logoPreview}
                alt={t("branding.themes.form.logoPreview")}
                className="mt-1 h-12 w-auto rounded-md border object-contain"
              />
            )}
            <p className="text-xs text-muted-foreground">{t("branding.themes.form.logoFileHint")}</p>
          </div>
        )}
      </div>

      <Separator />

      <div className="space-y-4">
        <div>
          <h3 className="text-sm font-semibold">{t("branding.themes.form.consoleTitle")}</h3>
          <p className="text-xs text-muted-foreground">
            {t("branding.themes.form.consoleDescription")}
          </p>
        </div>
        <div className="flex flex-col gap-4">
          <div className="grid gap-4 sm:grid-cols-[1fr_auto]">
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
                <FormCheckboxField
                  label={t("branding.themes.form.showLabel")}
                  checked={field.value ?? true}
                  onCheckedChange={field.onChange}
                  disabled={disabled}
                  containerClassName="self-end pb-2"
                />
              )}
            />
          </div>
          <FormInputField
            label={t("branding.themes.form.logoDetail")}
            placeholder={t("branding.themes.form.logoDetailPlaceholder")}
            disabled={disabled}
            error={errors.logo_detail?.message}
            description={t("branding.themes.form.consoleLogoDetailDescription")}
            {...register("logo_detail")}
          />
        </div>
      </div>

      <Separator />

      <div className="space-y-4">
        <div>
          <h3 className="text-sm font-semibold">{t("branding.themes.form.identityTitle")}</h3>
          <p className="text-xs text-muted-foreground">
            {t("branding.themes.form.identityDescription")}
          </p>
        </div>
        <div className="flex flex-col gap-4">
          <div className="grid gap-4 sm:grid-cols-[1fr_auto]">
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
                <FormCheckboxField
                  id="identity-show-label"
                  label={t("branding.themes.form.showLabel")}
                  checked={field.value ?? true}
                  onCheckedChange={field.onChange}
                  disabled={disabled}
                  containerClassName="self-end pb-2"
                />
              )}
            />
          </div>
          <FormInputField
            id="identity-logo-detail"
            label={t("branding.themes.form.logoDetail")}
            value={presentation.logoDetail}
            onChange={(event) =>
              setValue("presentation", { ...presentation, logoDetail: event.target.value }, { shouldDirty: true })}
            disabled={disabled}
            placeholder={t("branding.themes.form.logoDetailPlaceholder")}
            description={t("branding.themes.form.identityLogoDetailDescription")}
          />
        </div>
      </div>
    </>
  )
}

function toBase64(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve((reader.result as string).split(',')[1])
    reader.onerror = reject
    reader.readAsDataURL(file)
  })
}
