import { useFormContext } from "react-hook-form"
import { useTranslation } from "react-i18next"
import { FormUrlField } from "@/components/inputs"
import type { BrandingFormData } from "@/lib/validations"

// Sample URLs: values, not copy.
const URL_SAMPLES = {
  support: "https://…/support",
  privacy: "https://…/privacy",
  terms: "https://…/terms",
}

/** The support and legal links of the branding form (UIX-016). */
export function BrandingLinkFields({ disabled }: { disabled: boolean }) {
  const { t } = useTranslation()
  const { register, formState: { errors } } = useFormContext<BrandingFormData>()

  return (
    <div className="flex flex-col gap-4">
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
  )
}
