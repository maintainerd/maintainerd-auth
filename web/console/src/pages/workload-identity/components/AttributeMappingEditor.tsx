import { Plus, Trash2 } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Trans, useTranslation } from "react-i18next"

const MAPS_TO = "\u2192"

export interface AttributeMappingRow {
  id: string
  externalClaim: string
  tokenClaim: string
}

interface AttributeMappingEditorProps {
  rows: AttributeMappingRow[]
  error?: string
  disabled?: boolean
  onAdd: () => void
  onUpdate: (id: string, patch: Partial<Omit<AttributeMappingRow, "id">>) => void
  onRemove: (id: string) => void
}

/**
 * Structured editor for the external-claim → token-claim mapping.
 *
 * Deliberately NOT the shared MetadataFieldEditor: that component sanitizes keys
 * against `[a-z0-9_-]`, which silently strips the dots out of a nested claim path
 * like `github.repository`. The exchange path resolves dotted paths, so using it
 * here would quietly corrupt a legitimate mapping.
 *
 * A structured editor also makes the previous failure mode impossible: the mapping
 * used to be a raw JSON textarea whose parse failure was swallowed, so a typo
 * silently erased a saved mapping and still reported success.
 */
export function AttributeMappingEditor({
  rows,
  error,
  disabled = false,
  onAdd,
  onUpdate,
  onRemove,
}: AttributeMappingEditorProps) {
  const { t } = useTranslation()
  return (
    <div className="space-y-3">
      <div className="flex items-center justify-between">
        <div className="space-y-1">
          <Label>{t("workloadIdentity.mapping.label")}</Label>
          <p className="text-sm text-muted-foreground">
            <Trans
              i18nKey="workloadIdentity.mapping.description"
              components={{ code: <code className="text-xs" /> }}
            />
          </p>
        </div>
        <Button
          type="button"
          variant="outline"
          size="sm"
          onClick={onAdd}
          disabled={disabled}
        >
          <Plus className="size-4 mr-1" />
          {t("workloadIdentity.mapping.add")}
        </Button>
      </div>

      {rows.length === 0 ? (
        <p className="text-sm text-muted-foreground rounded-md border border-dashed p-4">
          {t("workloadIdentity.mapping.empty")}
        </p>
      ) : (
        <div className="space-y-2">
          {rows.map((row) => (
            <div key={row.id} className="flex items-start gap-2">
              <Input
                aria-label={t("workloadIdentity.mapping.sourceLabel")}
                placeholder="repository"
                value={row.externalClaim}
                onChange={(e) => onUpdate(row.id, { externalClaim: e.target.value })}
                disabled={disabled}
                className="font-mono text-sm"
              />
              <span className="pt-2 text-muted-foreground" aria-hidden="true">
                {MAPS_TO}
              </span>
              <Input
                aria-label={t("workloadIdentity.mapping.targetLabel")}
                placeholder="repository"
                value={row.tokenClaim}
                onChange={(e) => onUpdate(row.id, { tokenClaim: e.target.value })}
                disabled={disabled}
                className="font-mono text-sm"
              />
              <Button
                type="button"
                variant="ghost"
                size="icon"
                aria-label={t("workloadIdentity.mapping.remove")}
                onClick={() => onRemove(row.id)}
                disabled={disabled}
              >
                <Trash2 className="size-4" />
              </Button>
            </div>
          ))}
        </div>
      )}

      {error && (
        <p role="alert" className="text-sm text-destructive-text">
          {error}
        </p>
      )}
    </div>
  )
}
