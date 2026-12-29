import { useFormContext } from "react-hook-form"
import type { ClientFormData } from "@/lib/validations"
import type { UriEntry } from "./UriListField"
import { useSetClientField } from "./useClientForm"

/** Add, remove and edit handlers for a repeatable URI list of the client form. */
export function useClientUriList() {
  const { watch } = useFormContext<ClientFormData>()
  const set = useSetClientField()
  return (name: "redirectUris" | "allowedLogoutUrls" | "corsAllowedOrigins") => {
    const items: UriEntry[] = watch(name)
    return {
      items,
      onAdd: () => set(name, [...items, { uri: "" }]),
      onRemove: (index: number) => set(name, items.filter((_, i) => i !== index)),
      onChange: (index: number, value: string) =>
        set(name, items.map((item, i) => (i === index ? { ...item, uri: value } : item))),
    }
  }
}
