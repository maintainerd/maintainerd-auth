import { useFormContext } from "react-hook-form"
import { useTranslation } from "react-i18next"
import { FormUrlField } from "@/components/inputs"
import type { BrandingFormData } from "@/lib/validations"

// Sample URLs: values, not copy.
const URL_SAMPLES = {
  favicon: "https://…/favicon.ico",
  support: "https://…/support",
  privacy: "https://…/privacy",
  terms: "https://…/terms",
}

/** The favicon, support and legal links of the branding form (UIX-016). */
export function BrandingLinkFields({ disabled }: { disabled: boolean }) {
  const { t } = useTranslation()
  const { register, formState: { errors } } = useFormContext<BrandingFormData>()

  return (
    <div className="space-y-4">
      <div>
        <h4 className="text-sm font-semibold">{t("branding.themes.form.linksTitle")}</h4>
        <p className="text-xs text-muted-foreground">
          {t("branding.themes.form.linksDescription")}
        </p>
      </div>
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <FormUrlField
          label={t("branding.themes.form.faviconUrl")}
          placeholder={URL_SAMPLES.favicon}
          disabled={disabled}
          error={errors.favicon_url?.message}
          {...register("favicon_url")}
        />
        <FormUrlField
          label={t("branding.themes.form.supportUrl")}
          placeholder={URL_SAMPLES.support}
          disabled={disabled}
          error={errors.support_url?.message}
          {...register("support_url")}
        />
        <FormUrlField
          label={t("branding.themes.form.privacyPolicyUrl")}
          placeholder={URL_SAMPLES.privacy}
          disabled={disabled}
          error={errors.privacy_policy_url?.message}
          {...register("privacy_policy_url")}
        />
        <FormUrlField
          label={t("branding.themes.form.termsOfServiceUrl")}
          placeholder={URL_SAMPLES.terms}
          disabled={disabled}
          error={errors.terms_of_service_url?.message}
          containerClassName="sm:col-span-2"
          {...register("terms_of_service_url")}
        />
      </div>
    </div>
  )
}
