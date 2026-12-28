import { useEffect } from "react"
import { useParams, useNavigate, useLocation } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { useForm, Controller, type Resolver } from "react-hook-form"
import { yupResolver } from "@hookform/resolvers/yup"
import { ArrowLeft, AlertCircle } from "lucide-react"
import {
  Button,
  Card,
  CardContent,
  CardHeader,
  Skeleton,
  StatusMessage,
} from "@maintainerd/maintainerd-ui"
import { CardTitle } from "@/components/card/CardTitle"
import { DetailsContainer } from "@/components/container"
import { FormPageHeader } from "@/components/header"
import {
  FormTextareaField,
  FormSelectField,
  FormSubmitButton,
  type SelectOption,
  applyServerErrors,
  hintsFromFieldMap,
  FormErrorSummary,
} from "@/components/form"
import { FormSlugField } from "@/components/inputs"
import { roleSchema, type RoleFormData } from "@/lib/validations"
import { useRole, useCreateRole, useUpdateRole } from "@/hooks/useRoles"
import { useToast } from "@/hooks/useToast"
import { useUnsavedChangesGuard } from "@/hooks/useUnsavedChangesGuard"
import { ConfirmationDialog } from "@/components/dialog"

// Backend field keys match the form's field names one to one.
const ROLE_FIELDS = ["name", "description", "status"] as const

export default function RoleAddOrUpdateForm() {
  const { t } = useTranslation()
  const statusOptions: SelectOption[] = [
    { value: "active", label: t("roles.form.statusActive") },
    { value: "inactive", label: t("roles.form.statusInactive") },
  ]
  const { roleId } = useParams<{ roleId?: string }>()
  const navigate = useNavigate()
  const location = useLocation()
  const { showSuccess, showError, parseError } = useToast()

  const isEditing = Boolean(roleId)
  const isCreating = !isEditing

  const navState = location.state as { from?: string; backLabel?: string } | null
  const backTo = navState?.from ?? `/roles`
  const backLabel = navState?.backLabel ?? (backTo === `/roles` ? t("roles.form.backLabel") : t("common.actions.back"))

  const { data: roleData, isLoading: isFetchingRole } = useRole(roleId || "")
  const createRoleMutation = useCreateRole()
  const updateRoleMutation = useUpdateRole()

  const {
    register,
    handleSubmit,
    control,
    reset,
    setError,
    formState: { errors, isSubmitting, isDirty },
  } = useForm<RoleFormData>({
    resolver: yupResolver(roleSchema) as Resolver<RoleFormData>,
    defaultValues: { name: "", description: "", status: "active" },
    mode: "onTouched",
    reValidateMode: "onChange",
  })

  useEffect(() => {
    if (isEditing && roleData) {
      reset({ name: roleData.name, description: roleData.description, status: roleData.status })
    }
  }, [isEditing, roleData, reset])

  const isLoading = createRoleMutation.isPending || updateRoleMutation.isPending || isSubmitting
  const existingRole = roleData

  const { guard, isPromptOpen, confirmLeave, cancelLeave } = useUnsavedChangesGuard(isDirty)

  const onSubmit = async (data: RoleFormData) => {
    try {
      const requestData = { name: data.name, description: data.description ?? "", status: data.status }
      if (isCreating) {
        await createRoleMutation.mutateAsync(requestData)
        showSuccess(t("roles.toasts.created"))
      } else {
        await updateRoleMutation.mutateAsync({ roleId: roleId!, data: requestData })
        showSuccess(t("roles.toasts.updated"))
      }

      // A created record leaves nothing behind: Back must not show the form still
      // filled with what was submitted (UIX-239).
      if (isCreating) reset()
      navigate(backTo)
    } catch (error) {
      const fields = Object.fromEntries(ROLE_FIELDS.map((field) => [field, field]))
      applyServerErrors(parseError(error), setError, fields, hintsFromFieldMap(fields), "name")
      showError(error)
    }
  }

  const pageTitle = isCreating ? t("roles.form.createTitle") : t("roles.form.editTitle", { name: existingRole?.name || t("roles.form.roleFallback") })
  const submitButtonText = isCreating ? t("roles.form.submitCreate") : t("roles.form.submitUpdate")

  if (isEditing && isFetchingRole) {
    return (
      <DetailsContainer>
        <div className="flex flex-col gap-6">
          <FormPageHeader
            backUrl={backTo}
            backLabel={backLabel}
            title={t("roles.form.editRole")}
            description={t("roles.form.editDescription")}
          />
          <Card>
            <CardContent className="space-y-4 pt-6">
              <Skeleton className="h-5 w-40" />
              <div className="grid gap-4 md:grid-cols-2">
                {Array.from({ length: 2 }).map((_, i) => (
                  <Skeleton key={i} className="h-10 w-full" />
                ))}
              </div>
              <Skeleton className="h-24 w-full" />
            </CardContent>
          </Card>
        </div>
      </DetailsContainer>
    )
  }

  if (isEditing && !isFetchingRole && !roleData) {
    return (
      <DetailsContainer>
        <div className="flex flex-col gap-6">
          <FormPageHeader
            backUrl={backTo}
            backLabel={backLabel}
            title={t("roles.form.editRole")}
            description={t("roles.form.editDescription")}
          />
          <StatusMessage variant="shell" icon={AlertCircle} title={t("roles.form.notFoundTitle")} description={t("roles.form.notFoundDescription")}>
            <Button variant="outline" onClick={() => guard(() => navigate(backTo))}>
              <ArrowLeft className="mr-2 size-4" />
              {backLabel}
            </Button>
          </StatusMessage>
        </div>
      </DetailsContainer>
    )
  }

  return (
    <DetailsContainer>
      <div className="flex flex-col gap-6">
        <FormPageHeader
          backUrl={backTo}
          backLabel={backLabel}
          onBack={() => guard(() => navigate(backTo))}
          title={pageTitle}
          description={
            isCreating
              ? t("roles.form.createDescription")
              : t("roles.form.editDescription")
          }
          showSystemBadge={existingRole?.is_system}
          showWarning={existingRole?.is_system}
          warningMessage={t("roles.form.systemWarning")}
        />

        <form noValidate onSubmit={handleSubmit(onSubmit)} className="space-y-6" key={roleId || "create"}>
          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t("roles.form.basicInfo")}</CardTitle>
              <p className="text-sm text-muted-foreground">
                {t("roles.form.basicInfoDescription")}
              </p>
            </CardHeader>
            <CardContent className="space-y-4">
              <div className="grid gap-4 md:grid-cols-2">
                <FormSlugField
                  label={t("roles.form.nameLabel")}
                  placeholder={t("roles.form.namePlaceholder")}
                  description={t("roles.form.nameDescription")}
                  disabled={isLoading || existingRole?.is_system}
                  error={errors.name?.message}
                  required
                  {...register("name")}
                />

                <Controller
                  name="status"
                  control={control}
                  render={({ field }) => (
                    <FormSelectField
                      label={t("roles.form.statusLabel")}
                      placeholder={t("roles.form.statusPlaceholder")}
                      options={statusOptions}
                      value={field.value}
                      onValueChange={field.onChange}
                      disabled={isLoading}
                      error={errors.status?.message}
                      required
                    />
                  )}
                />
              </div>

              <FormTextareaField
                label={t("roles.form.descriptionLabel")}
                placeholder={t("roles.form.descriptionPlaceholder")}
                rows={4}
                disabled={isLoading}
                error={errors.description?.message}
                {...register("description")}
              />
            </CardContent>
          </Card>

          <FormErrorSummary errors={errors} />
          <div className="flex flex-wrap justify-end gap-3">
            <Button
              type="button"
              variant="outline"
              onClick={() => guard(() => navigate(backTo))}
              disabled={isLoading}
            >
              {t("common.actions.cancel")}
            </Button>
            <FormSubmitButton
              isSubmitting={isLoading}
              submitText={submitButtonText}
              disabled={existingRole?.is_system && isEditing}
            />
          </div>
        </form>

        <ConfirmationDialog
          open={isPromptOpen}
          onOpenChange={(open) => { if (!open) cancelLeave() }}
          onConfirm={confirmLeave}
          title={t("roles.discardDialog.title")}
          description={t("roles.discardDialog.description")}
          confirmText={t("roles.discardDialog.confirm")}
          cancelText={t("roles.discardDialog.cancel")}
          variant="destructive"
        />
      </div>
    </DetailsContainer>
  )
}
