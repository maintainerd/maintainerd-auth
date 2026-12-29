import type { ComponentProps } from "react"
import { useTranslation } from "react-i18next"
import { useFormContext, type FieldPath } from "react-hook-form"
import { LayeredShield } from "@maintainerd/maintainerd-ui"
import type { BrandingFormData } from "@/lib/validations"
import { ImageUploadField } from "@/components/inputs"
import { resolveBrandingLogoUrl } from "@/utils/branding"

/**
 * Every picture of an organization in one place (UIX-386). An empty one is the
 * Maintainerd picture. The logo of one application is set on the application.
 */
export function BrandingImages({ disabled }: { disabled: boolean }) {
  const { t } = useTranslation()
  const { watch, setValue, getValues, formState: { errors } } = useFormContext<BrandingFormData>()
  const logo = watch("logo_url") || ""
  const presentation = watch("presentation")
  const hasPicture = presentation.splitShowcaseVisualStyle === "image"
  const ours = <img src="/logo.png" alt="" className="size-7 object-contain" />
  const shield = <span className="relative size-full"><LayeredShield side="band" /></span>

  const set = (name: FieldPath<BrandingFormData>, value: string) =>
    setValue(name, value, { shouldDirty: true, shouldValidate: true })

  return (
    <div className="flex flex-col gap-5">
      <BrandImage id="branding-logo" name="logo" value={logo} onChange={(url) => set("logo_url", url)} error={errors.logo_url?.message} fallback={ours} disabled={disabled} />
      <BrandImage id="branding-logo-dark" name="logoDark" value={watch("logo_dark_url") || ""} onChange={(url) => set("logo_dark_url", url)} error={errors.logo_dark_url?.message} fallback={logo ? <Picture url={logo} /> : ours} previewClassName="bg-ink" disabled={disabled} />
      <BrandImage id="branding-favicon" name="favicon" value={watch("favicon_url") || ""} onChange={(url) => set("favicon_url", url)} error={errors.favicon_url?.message} fallback={logo ? <Picture url={logo} /> : ours} disabled={disabled} />
      <BrandImage
        id="branding-sign-in-picture"
        name="signInPicture"
        value={hasPicture ? presentation.splitShowcaseImageUrl : ""}
        onChange={(url) =>
          setValue("presentation", {
            ...getValues("presentation"),
            splitShowcaseImageUrl: url,
            splitShowcaseVisualStyle: url ? "image" : "layered-shield",
          }, { shouldDirty: true })}
        fallback={shield}
        isWide
        disabled={disabled}
      />
      <BrandImage id="branding-user-card" name="userCard" value={watch("user_card_image_url") || ""} onChange={(url) => set("user_card_image_url", url)} error={errors.user_card_image_url?.message} fallback={shield} isWide disabled={disabled} />
      <p className="border-t pt-4 text-xs leading-relaxed text-muted-foreground">{t("branding.themes.images.note")}</p>
    </div>
  )
}

const Picture = ({ url }: { url: string }) => <img src={resolveBrandingLogoUrl(url) ?? url} alt="" className="size-full object-contain p-1.5" />

type BrandImageProps = Omit<ComponentProps<typeof ImageUploadField>, "label" | "description"> & {
  name: "logo" | "logoDark" | "favicon" | "signInPicture" | "userCard"
}

function BrandImage({ name, ...props }: BrandImageProps) {
  const { t } = useTranslation()
  return (
    <ImageUploadField
      label={t(`branding.themes.images.${name}.label`)}
      description={t(`branding.themes.images.${name}.description`)}
      {...props}
    />
  )
}
