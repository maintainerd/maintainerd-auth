import { Server, Smartphone, AppWindow, Workflow, type LucideIcon } from "lucide-react"
import { useController, useFormContext } from "react-hook-form"
import { useTranslation } from "react-i18next"
import { ChoiceCards } from "@maintainerd/maintainerd-ui"
import type { ClientFormData } from "@/lib/validations"
import type { ClientType } from "@/services/api/clients/types"

const TYPES: [ClientType, LucideIcon][] = [["spa", AppWindow], ["traditional", Server], ["mobile", Smartphone], ["m2m", Workflow]]

/** What kind of application it is. The choice also sets the safe settings for that kind. */
export function NewClientType({ onChange }: { onChange: (type: ClientType) => void }) {
  const { t } = useTranslation()
  const { control } = useFormContext<ClientFormData>()
  const { field, fieldState } = useController({ name: "clientType", control })
  return (
    <ChoiceCards
      name="client-type"
      label={t("clients.wizard.type.title")}
      value={field.value as ClientType}
      onChange={(type) => {
        onChange(type)
        field.onChange(type)
      }}
      choices={TYPES.map(([value, icon]) => ({ value, icon, label: t(`clients.wizard.types.${value}.title`), description: t(`clients.wizard.types.${value}.description`) }))}
      invalid={fieldState.invalid}
      inputRef={field.ref}
      required
    />
  )
}
