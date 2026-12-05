import { Controller, type Control, type FieldErrors } from "react-hook-form"
import { useTranslation } from "react-i18next"
import { X, Plus } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import type { PolicyFormData } from "@/lib/validations"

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
        <Label>{t("policies.statementField.effectLabel")} *</Label>
        <Controller
          name={`document.statement.${statementIndex}.effect` as const}
          control={control}
          render={({ field }) => (
            <Select
              value={field.value}
              onValueChange={field.onChange}
              disabled={isLoading}
            >
              <SelectTrigger>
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
              <Label>{t("policies.statementField.resourcesLabel")} *</Label>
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
                    >
                      <X className="h-4 w-4" />
                    </Button>
                  )}
                </div>
              ))}
            </div>
            <p className="text-xs text-muted-foreground">
              {t("policies.statementField.resourceHint")}
            </p>
            {statementErrors?.resource && (
              <p className="text-sm text-destructive">{statementErrors.resource.message}</p>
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
              <Label>{t("policies.statementField.actionsLabel")} *</Label>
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
                    >
                      <X className="h-4 w-4" />
                    </Button>
                  )}
                </div>
              ))}
            </div>
            <p className="text-xs text-muted-foreground">
              {t("policies.statementField.actionHint")}
            </p>
            {statementErrors?.action && (
              <p className="text-sm text-destructive">{statementErrors.action.message}</p>
            )}
          </div>
        )}
      />
    </div>
  )
}
