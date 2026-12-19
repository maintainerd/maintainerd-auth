import { Controller, type Control, type FieldErrors } from "react-hook-form"
import { useTranslation } from "react-i18next"
import { X, Plus } from "lucide-react"
import {
  Button,
  Input,
  Label,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@maintainerd/maintainerd-ui"
import type { PolicyFormData } from "@/lib/validations"

/** Messages of the entry errors yup reports at `action[i]` / `resource[i]` (UIX-242). */
function entryMessages(error: unknown): { index: number; message: string }[] {
  if (!Array.isArray(error)) return []
  return error.flatMap((entry, index) => {
    const message = (entry as { message?: string } | undefined)?.message
    return message ? [{ index, message }] : []
  })
}

interface StatementFieldProps {
  statementIndex: number
  control: Control<PolicyFormData>
  errors: FieldErrors<PolicyFormData>
  isLoading: boolean
  canRemove: boolean
  onRemove: () => void
}

export function StatementField({
  statementIndex,
  control,
  errors,
  isLoading,
  canRemove,
  onRemove
}: StatementFieldProps) {
  const { t } = useTranslation()
  const statementErrors = errors.document?.statement?.[statementIndex]
  const resourceErrors = entryMessages(statementErrors?.resource)
  const actionErrors = entryMessages(statementErrors?.action)

  return (
    <div className="space-y-4 rounded-lg border bg-background p-4">
      <div className="flex items-center justify-between">
        <div>
          <h4 className="text-sm font-medium">{t("policies.statementField.title", { number: statementIndex + 1 })}</h4>
          <p className="text-sm text-muted-foreground">
            {t("policies.statementField.description")}
          </p>
        </div>
        {canRemove && (
          <Button
            type="button"
            variant="ghost"
            size="sm"
            onClick={onRemove}
            className="gap-2 text-destructive hover:text-destructive"
            disabled={isLoading}
          >
            <X className="h-4 w-4" />
            {t("common.actions.remove")}
          </Button>
        )}
      </div>

      <div className="space-y-2">
        <Label htmlFor={`statement-${statementIndex}-sid`}>{t("policies.statementField.sidLabel")}</Label>
        <Controller
          name={`document.statement.${statementIndex}.sid` as const}
          control={control}
          render={({ field }) => (
            <Input
              id={`statement-${statementIndex}-sid`}
              placeholder={t("policies.statementField.sidPlaceholder")}
              value={field.value ?? ""}
              onChange={field.onChange}
              onBlur={field.onBlur}
              disabled={isLoading}
            />
          )}
        />
        {statementErrors?.sid ? (
          <p className="text-sm text-destructive">{statementErrors.sid.message}</p>
        ) : (
          <p className="text-xs text-muted-foreground">{t("policies.statementField.sidHint")}</p>
        )}
      </div>

      <div className="space-y-2">
        <Label htmlFor={`statement-${statementIndex}-effect`}>{t("policies.statementField.effectLabel")} *</Label>
        <Controller
          name={`document.statement.${statementIndex}.effect` as const}
          control={control}
          render={({ field }) => (
            <Select
              value={field.value}
              onValueChange={field.onChange}
              disabled={isLoading}
            >
              <SelectTrigger id={`statement-${statementIndex}-effect`}>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="allow">{t("policies.statementField.allow")}</SelectItem>
                <SelectItem value="deny">{t("policies.statementField.deny")}</SelectItem>
              </SelectContent>
            </Select>
          )}
        />
        {statementErrors?.effect && (
          <p className="text-sm text-destructive">{statementErrors.effect.message}</p>
        )}
      </div>

      <Controller
        name={`document.statement.${statementIndex}.resource` as const}
        control={control}
        render={({ field }) => (
          <div className="space-y-2">
            <div className="flex items-center justify-between">
              <Label id={`statement-${statementIndex}-resource-label`}>{t("policies.statementField.resourcesLabel")} *</Label>
              <Button
                type="button"
                variant="ghost"
                size="sm"
                onClick={() => field.onChange([...field.value, ""])}
                className="gap-1 text-xs"
                disabled={isLoading}
              >
                <Plus className="h-3 w-3" />
                {t("policies.statementField.addResource")}
              </Button>
            </div>
            <div className="space-y-2">
              {field.value.map((resource, resourceIndex) => (
                <div key={resourceIndex} className="flex gap-2">
                  <Input
                    value={resource}
                    onChange={(e) => {
                      const newResources = [...field.value]
                      newResources[resourceIndex] = e.target.value
                      field.onChange(newResources)
                    }}
                    placeholder={t("policies.statementField.resourcePlaceholder")}
                    className="flex-1"
                    disabled={isLoading}
                    aria-invalid={resourceErrors.some((e) => e.index === resourceIndex) || undefined}
                    aria-describedby={resourceErrors.length > 0 ? `statement-${statementIndex}-resource-errors` : undefined}
                  />
                  {field.value.length > 1 && (
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      onClick={() => {
                        const newResources = field.value.filter((_, i) => i !== resourceIndex)
                        field.onChange(newResources)
                      }}
                      className="px-2"
                      disabled={isLoading}
                      aria-label={t("policies.statementField.removeResourceEntry", { number: resourceIndex + 1 })}
                    >
                      <X className="h-4 w-4" aria-hidden="true" />
                    </Button>
                  )}
                </div>
              ))}
            </div>
            <p className="text-xs text-muted-foreground">
              {t("policies.statementField.resourceHint")}
            </p>
            {(statementErrors?.resource?.message || resourceErrors.length > 0) && (
              <div id={`statement-${statementIndex}-resource-errors`} className="space-y-1">
                {statementErrors?.resource?.message && (
                  <p className="text-sm text-destructive">{statementErrors.resource.message}</p>
                )}
                {resourceErrors.map(({ index, message }) => (
                  <p key={index} className="text-sm text-destructive">{message}</p>
                ))}
              </div>
            )}
          </div>
        )}
      />

      <Controller
        name={`document.statement.${statementIndex}.action` as const}
        control={control}
        render={({ field }) => (
          <div className="space-y-2">
            <div className="flex items-center justify-between">
              <Label id={`statement-${statementIndex}-action-label`}>{t("policies.statementField.actionsLabel")} *</Label>
              <Button
                type="button"
                variant="ghost"
                size="sm"
                onClick={() => field.onChange([...field.value, ""])}
                className="gap-1 text-xs"
                disabled={isLoading}
              >
                <Plus className="h-3 w-3" />
                {t("policies.statementField.addAction")}
              </Button>
            </div>
            <div className="space-y-2">
              {field.value.map((action, actionIndex) => (
                <div key={actionIndex} className="flex gap-2">
                  <Input
                    value={action}
                    onChange={(e) => {
                      const newActions = [...field.value]
                      newActions[actionIndex] = e.target.value
                      field.onChange(newActions)
                    }}
                    placeholder={t("policies.statementField.actionPlaceholder")}
                    className="flex-1"
                    disabled={isLoading}
                    aria-invalid={actionErrors.some((e) => e.index === actionIndex) || undefined}
                    aria-describedby={actionErrors.length > 0 ? `statement-${statementIndex}-action-errors` : undefined}
                  />
                  {field.value.length > 1 && (
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      onClick={() => {
                        const newActions = field.value.filter((_, i) => i !== actionIndex)
                        field.onChange(newActions)
                      }}
                      className="px-2"
                      disabled={isLoading}
                      aria-label={t("policies.statementField.removeActionEntry", { number: actionIndex + 1 })}
                    >
                      <X className="h-4 w-4" aria-hidden="true" />
                    </Button>
                  )}
                </div>
              ))}
            </div>
            <p className="text-xs text-muted-foreground">
              {t("policies.statementField.actionHint")}
            </p>
            {(statementErrors?.action?.message || actionErrors.length > 0) && (
              <div id={`statement-${statementIndex}-action-errors`} className="space-y-1">
                {statementErrors?.action?.message && (
                  <p className="text-sm text-destructive">{statementErrors.action.message}</p>
                )}
                {actionErrors.map(({ index, message }) => (
                  <p key={index} className="text-sm text-destructive">{message}</p>
                ))}
              </div>
            )}
          </div>
        )}
      />
    </div>
  )
}
