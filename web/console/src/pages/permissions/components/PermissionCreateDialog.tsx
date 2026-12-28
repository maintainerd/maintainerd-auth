import { useEffect, useState } from "react"
import { useTranslation } from "react-i18next"
import { useForm, Controller } from "react-hook-form"
import { yupResolver } from "@hookform/resolvers/yup"
import { Key } from "lucide-react"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  Button,
} from "@maintainerd/maintainerd-ui"
import { FormInputField, FormTextareaField, FormSelectField, applyServerErrors, hintsFromFieldMap, type SelectOption } from "@/components/form"
import { FormSearchableSelectField, type SearchableSelectOption } from "@/components/inputs"
import { permissionWithApiSchema, type PermissionWithApiFormData } from "@/lib/validations"
import { useCreatePermission } from "@/hooks/usePermissions"
import { useApis } from "@/hooks/useApis"
import { useToast } from "@/hooks/useToast"

interface PermissionCreateDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  onSuccess?: () => void
}


const PERMISSION_FIELDS = ["name", "description", "status"] as const

const EMPTY_VALUES: PermissionWithApiFormData = {
  name: "",
  description: "",
  status: "active",
  apiId: "",
}

/**
 * Create a permission from the permissions listing, where — unlike the API
 * details Permissions tab — there is no owning API in context. `api_id` is
 * Required on the server's PermissionCreateRequestDTO, so this form picks it
 * explicitly rather than offering a create button that could never submit.
 *
 * The API picker is server-searched (the list endpoint ILIKEs `display_name`)
 * so it does not degrade once a tenant has more APIs than one page.
 */
export function PermissionCreateDialog({
  open,
  onOpenChange,
  onSuccess,
}: PermissionCreateDialogProps) {
  const { t } = useTranslation()
  const statusOptions: SelectOption[] = [
    { value: "active", label: t("permissions.createDialog.statusActive") },
    { value: "inactive", label: t("permissions.createDialog.statusInactive") },
  ]
  const { showSuccess, showError, parseError } = useToast()
  const createPermissionMutation = useCreatePermission()
  const [apiSearch, setApiSearch] = useState("")

  const { data: apisData, isLoading: isFetchingApis } = useApis({
    display_name: apiSearch || undefined,
    page: 1,
    limit: 20,
    sort_by: "display_name",
    sort_order: "asc",
  })

  const apiOptions: SearchableSelectOption[] = (apisData?.rows ?? []).map((api) => ({
    value: api.api_id,
    label: api.display_name,
    description: api.name,
    keywords: api.name,
  }))

  const {
    register,
    handleSubmit,
    control,
    reset,
    setError,
    formState: { errors, isSubmitting },
  } = useForm<PermissionWithApiFormData>({
    resolver: yupResolver(permissionWithApiSchema),
    defaultValues: EMPTY_VALUES,
    mode: "onTouched",
    reValidateMode: "onChange",
  })

  // Reopening must not show the previous attempt's values or errors.
  useEffect(() => {
    if (open) {
      reset(EMPTY_VALUES)
      setApiSearch("")
    }
  }, [open, reset])

  const isLoading = createPermissionMutation.isPending || isSubmitting

  const onSubmit = async (data: PermissionWithApiFormData) => {
    try {
      await createPermissionMutation.mutateAsync({
        name: data.name,
        description: data.description,
        status: data.status,
        api_id: data.apiId,
      })
      showSuccess(t("permissions.createDialog.created"))
      onOpenChange(false)
      onSuccess?.()
    } catch (error) {
      const fields = Object.fromEntries(PERMISSION_FIELDS.map((field) => [field, field]))
      applyServerErrors(parseError(error), setError, { ...fields, api_id: "apiId" }, hintsFromFieldMap(fields), "name")
      showError(error)
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-2xl">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            <Key className="h-5 w-5" />
            {t("permissions.createDialog.title")}
          </DialogTitle>
          <DialogDescription>
            {t("permissions.createDialog.description")}
          </DialogDescription>
        </DialogHeader>

        <form noValidate onSubmit={handleSubmit(onSubmit)} className="space-y-4">
          <Controller
            name="apiId"
            control={control}
            render={({ field }) => (
              <FormSearchableSelectField
                id="permission-api"
                label={t("permissions.createDialog.apiLabel")}
                placeholder={t("permissions.createDialog.apiPlaceholder")}
                loadingText={t("permissions.createDialog.apiLoading")}
                emptyText={t("permissions.createDialog.apiEmpty")}
                description={t("permissions.createDialog.apiDescription")}
                options={apiOptions}
                value={field.value}
                onValueChange={field.onChange}
                searchValue={apiSearch}
                onSearchChange={setApiSearch}
                loading={isFetchingApis}
                disabled={isLoading}
                error={errors.apiId?.message}
                required
              />
            )}
          />

          <FormInputField
            label={t("permissions.createDialog.nameLabel")}
            placeholder={t("permissions.createDialog.namePlaceholder")}
            description={t("permissions.createDialog.nameDescription")}
            disabled={isLoading}
            error={errors.name?.message}
            required
            {...register("name")}
          />

          <FormTextareaField
            label={t("permissions.createDialog.descriptionLabel")}
            placeholder={t("permissions.createDialog.descriptionPlaceholder")}
            disabled={isLoading}
            error={errors.description?.message}
            required
            {...register("description")}
          />

          <Controller
            name="status"
            control={control}
            render={({ field }) => (
              <FormSelectField
                label={t("permissions.createDialog.statusLabel")}
                placeholder={t("permissions.createDialog.statusPlaceholder")}
                options={statusOptions}
                value={field.value}
                onValueChange={field.onChange}
                disabled={isLoading}
                error={errors.status?.message}
                required
              />
            )}
          />

          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)} disabled={isLoading}>
              {t("common.actions.cancel")}
            </Button>
            <Button type="submit" disabled={isLoading}>
              {isLoading ? t("permissions.createDialog.saving") : t("permissions.createDialog.submit")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
