import { Plus, Trash2 } from "lucide-react"
import { useTranslation } from "react-i18next"
import { Button, Label } from "@maintainerd/maintainerd-ui"
import { FormUrlField } from "@/components/inputs"

/** A single URI row. */
export interface UriEntry {
  uri: string
}

interface UriListFieldProps {
  label: string
  description: string
  placeholder: string
  addLabel: string
  items: UriEntry[]
  onAdd: () => void
  onRemove: (index: number) => void
  onChange: (index: number, value: string) => void
  disabled?: boolean
}

/**
 * A repeatable list of URI inputs with add/remove controls. Used for redirect
 * URIs, allowed origins, logout URLs, and CORS origins on the client form so
 * each list shares one consistent, accessible layout.
 */
export function UriListField({
  label,
  description,
  placeholder,
  addLabel,
  items,
  onAdd,
  onRemove,
  onChange,
  disabled,
}: UriListFieldProps) {
  const { t } = useTranslation()
  return (
    <div className="space-y-2">
      <Label>{label}</Label>
      <p className="text-xs text-muted-foreground">{description}</p>
      {items.map((item, index) => (
        <div key={index} className="flex gap-2">
          <FormUrlField
            label={t("clients.form.uriItemLabel", { label, index: index + 1 })}
            labelClassName="sr-only"
            containerClassName="flex-1"
            value={item.uri}
            onChange={(event) => onChange(index, event.target.value)}
            placeholder={placeholder}
            disabled={disabled}
          />
          {items.length > 1 && (
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => onRemove(index)}
              disabled={disabled}
              aria-label={t("clients.form.uriRemoveLabel", { label, index: index + 1 })}
            >
              <Trash2 className="h-4 w-4" aria-hidden="true" />
            </Button>
          )}
        </div>
      ))}
      <Button
        type="button"
        variant="outline"
        size="sm"
        onClick={onAdd}
        disabled={disabled}
        className="gap-2"
      >
        <Plus className="h-4 w-4" />
        {addLabel}
      </Button>
    </div>
  )
}
