import { useEffect } from "react"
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
import { permissionSchema, type PermissionFormData } from "@/lib/validations"
import { useCreatePermission, useUpdatePermission } from "@/hooks/usePermissions"
import { useToast } from "@/hooks/useToast"
import type { PermissionEntity } from "@/services/api/permissions/types"

interface PermissionFormDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  apiId: string
  permission?: PermissionEntity
  onSuccess?: () => void
}

const PERMISSION_FIELDS = ["name", "description", "status"] as const

export function PermissionFormDialog({
  open,
  onOpenChange,
  apiId,
  permission,
  onSuccess,
}: PermissionFormDialogProps) {
  const { t } = useTranslation()
  const statusOptions: SelectOption[] = [
    { value: "active", label: t("apis.permissionDialog.statusActive") },
    { value: "inactive", label: t("apis.permissionDialog.statusInactive") },
  ]
  const { showSuccess, showError, parseError } = useToast()
  const isEditing = !!permission
  const createPermissionMutation = useCreatePermission()
  const updatePermissionMutation = useUpdatePermission()

  const {
    register,
    handleSubmit,
    control,
    reset,
    setError,
    formState: { errors, isSubmitting },
  } = useForm<PermissionFormData>({
    resolver: yupResolver(permissionSchema),
    defaultValues: {
      name: "",
      description: "",
      status: "active",
    },
    mode: 'onTouched',
    reValidateMode: 'onChange',
  })

  // Load the permission when editing, and start empty on every open of Add: the
  // form outlives the closed dialog, so abandoned values would otherwise stay (UIX-238).
  useEffect(() => {
    if (!open) return
    if (isEditing && permission) {
      reset({
        name: permission.name,
        description: permission.description,
        status: permission.status,
      })
    } else {
      reset({
        name: "",
        description: "",
        status: "active",
      })
    }
  }, [open, isEditing, permission, reset])

  const isLoading = createPermissionMutation.isPending || updatePermissionMutation.isPending || isSubmitting

  const onSubmit = async (data: PermissionFormData) => {
    try {
      if (isEditing && permission) {
        await updatePermissionMutation.mutateAsync({
          permissionId: permission.permission_id,
          data: {
            name: data.name,
            description: data.description,
            status: data.status,
          },
        })
        showSuccess(t("apis.permissionDialog.updated"))
      } else {
        await createPermissionMutation.mutateAsync({
          name: data.name,
          description: data.description,
          status: data.status,
          api_id: apiId,
        })
        showSuccess(t("apis.permissionDialog.created"))
      }

      onOpenChange(false)
      onSuccess?.()
    } catch (error) {
      const fields = Object.fromEntries(PERMISSION_FIELDS.map((field) => [field, field]))
      applyServerErrors(parseError(error), setError, fields, hintsFromFieldMap(fields), "name")
      showError(error)
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-2xl">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            <Key className="h-5 w-5" />
            {isEditing ? t("apis.permissionsTab.edit") : t("apis.permissionsTab.add")}
          </DialogTitle>
          <DialogDescription>
            {isEditing
              ? t("apis.permissionDialog.editDescription")
              : t("apis.permissionDialog.addDescription")}
          </DialogDescription>
        </DialogHeader>

        <form noValidate onSubmit={handleSubmit(onSubmit)} className="space-y-4">
          <FormInputField
            label={t("apis.permissionDialog.nameLabel")}
            placeholder={t("apis.permissionDialog.namePlaceholder")}
            description={t("apis.permissionDialog.nameDescription")}
            disabled={permission?.is_system || isLoading}
            error={errors.name?.message}
            required
            {...register("name")}
          />

          <FormTextareaField
            label={t("apis.permissionDialog.descriptionLabel")}
            placeholder={t("apis.permissionDialog.descriptionPlaceholder")}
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
                label={t("apis.permissionDialog.statusLabel")}
                placeholder={t("apis.permissionDialog.statusPlaceholder")}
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
              {isLoading ? t("apis.permissionDialog.saving") : isEditing ? t("apis.permissionDialog.update") : t("apis.permissionDialog.create")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
