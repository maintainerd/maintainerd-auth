import { AppWindow } from "lucide-react"
import { useTranslation } from "react-i18next"
import { useFormContext } from "react-hook-form"
import { ImageUploadField } from "@/components/inputs"
import type { ClientFormData } from "@/lib/validations"
import { useSetClientField } from "./useClientForm"

/** The application's own logo (UIX-386). The rest of the pictures belong to the branding theme. */
export function ClientLogoField({ disabled }: { disabled: boolean }) {
  const { t } = useTranslation()
  const { watch, formState: { errors } } = useFormContext<ClientFormData>()
  const set = useSetClientField()
  return (
    <ImageUploadField
      id="client-logo"
      label={t("clients.form.logo.label")}
      description={t("clients.form.logo.description")}
      value={watch("logoUri")}
      onChange={(url) => set("logoUri", url)}
      error={errors.logoUri?.message}
      fallback={<AppWindow className="size-6 text-tint-foreground" aria-hidden />}
      previewClassName="bg-tint"
      disabled={disabled}
    />
  )
}
