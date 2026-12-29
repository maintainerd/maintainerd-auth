import { useState } from "react"
import { useFormContext } from "react-hook-form"
import { useTranslation } from "react-i18next"
import { FormInputField, FormSelectField } from "@/components/form"
import { FormSlugField } from "@/components/inputs"
import { useBrandings } from "@/hooks/useBranding"
import type { ClientFormData } from "@/lib/validations"
import { nameFromDisplayName } from "@/lib/nameFromDisplayName"
import { ClientLogoField } from "../form/ClientLogoField"
import { NO_BRANDING, useSetClientField } from "../form/useClientForm"

/** The name, the logo and the look people see when they sign in to it. */
export function NewClientAbout({ isInteractive, disabled }: { isInteractive: boolean; disabled: boolean }) {
  const { t } = useTranslation()
  const { register, watch, getValues, formState: { errors } } = useFormContext<ClientFormData>()
  const set = useSetClientField()
  const { data: brandings } = useBrandings()
  // The technical name follows the display name until someone types their own.
  const [isOwnName, setIsOwnName] = useState(() => getValues("name") !== nameFromDisplayName(getValues("displayName")))
  const displayName = register("displayName", {
    onChange: (event: { target: { value: string } }) => {
      if (!isOwnName) set("name", nameFromDisplayName(event.target.value))
    },
  })
  const name = register("name", { onChange: () => setIsOwnName(true) })

  return (
    <div className="grid items-start gap-x-4.5 gap-y-5.5 sm:grid-cols-2">
      <FormInputField label={t("clients.form.displayNameLabel")} placeholder={t("clients.form.displayNamePlaceholder")} error={errors.displayName?.message} disabled={disabled} required {...displayName} />
      <FormSlugField label={t("clients.form.nameLabel")} description={t("clients.wizard.about.nameDescription")} error={errors.name?.message} disabled={disabled} required {...name} />
      <div className="sm:col-span-2"><ClientLogoField disabled={disabled} /></div>
      <FormInputField label={t("clients.header.domain")} placeholder={t("clients.form.domainPlaceholder")} description={t("clients.form.domainDescription")} error={errors.domain?.message} disabled={disabled} {...register("domain")} />
      {isInteractive && (
        <FormSelectField
          label={t("clients.wizard.about.look")}
          options={[{ value: NO_BRANDING, label: t("clients.form.brandingDefault") }, ...(brandings ?? []).map((theme) => ({ value: theme.branding_id, label: theme.is_active ? t("clients.form.brandingActive", { name: theme.name }) : theme.name }))]}
          value={watch("brandingId")}
          onValueChange={(value) => set("brandingId", value)}
          disabled={disabled}
        />
      )}
    </div>
  )
}
