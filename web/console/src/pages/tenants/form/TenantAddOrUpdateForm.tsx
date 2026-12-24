import { useEffect } from "react"
import { useParams, useNavigate, useLocation } from "react-router-dom"
import { useForm, Controller } from "react-hook-form"
import { yupResolver } from "@hookform/resolvers/yup"
import { ArrowLeft, AlertCircle } from "lucide-react"
import {
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  Skeleton,
  StatusMessage,
} from "@maintainerd/maintainerd-ui"
import { DetailsContainer } from "@/components/container"
import { FormPageHeader } from "@/components/header"
import {
  FormInputField,
  FormTextareaField,
  FormSelectField,
  FormSubmitButton,
  type SelectOption,
  applyServerErrors,
  FormErrorSummary,
} from "@/components/form"
import { FormSlugField } from "@/components/inputs"
import { ConfirmationDialog } from "@/components/dialog"
import { createTenantSchema, type CreateTenantFormData } from "@/lib/validations"
import { sanitizeName } from "@/lib/validations/regex"
import { useTenantById, useCreateTenant, useUpdateTenant } from "@/hooks/useTenants"
import { useToast } from "@/hooks/useToast"
import { useControlledMode } from "@/hooks/useSetup"
import { useUnsavedChangesGuard } from "@/hooks/useUnsavedChangesGuard"
import type { TenantStatus } from "@/services/api/tenants/types"
import { useTranslation } from "react-i18next"
import i18n from "@/i18n"

const statusOptions = (): SelectOption[] => [
  { value: "active", label: i18n.t("tenants.form.status.active") },
  { value: "inactive", label: i18n.t("tenants.form.status.inactive") },
  // Accepted by the create/update DTOs (maintainerd-auth
  // internal/tenant/validation_tenant.go:78, :97) and the state setup leaves a
  // new tenant in until its first owner is assigned.
  { value: "pending", label: i18n.t("tenants.form.status.pending") },
  { value: "suspended", label: i18n.t("tenants.form.status.suspended") },
]

// Backend snake_case field keys → form field names.
const BACKEND_FIELD_MAP: Record<string, keyof CreateTenantFormData> = {
  name: "name",
  display_name: "display_name",
  "description": "description",
  status: "status",
}

// Service-layer errors come back as a flat message with no field map (the
// handler calls resp.HandleServiceError, which sends only a string — unlike the
// DTO-layer path, which sends a keyed details object). These are matched
// against the exact strings the Go code emits, most specific first, so the
// error lands on the field that caused it instead of only in a toast.
//
// The third element replaces the server's wording where the raw text does not
// tell the user what to do about it.
const serverErrorFieldHints = (): Array<
  [keyword: string, field: keyof CreateTenantFormData, override?: string]
> => [
  // internal/tenant/validation_tenant.go:49 / :59 — matched ahead of the bare
  // "name" keyword below so the user gets actionable copy, not the raw string.
  [
    "is reserved",
    "name",
    i18n.t("tenants.form.errors.nameReserved"),
  ],
  // internal/tenant/service_tenant.go conflict on create and on rename:
  // apperror.NewConflict(name + " tenant already exists"). It contains neither
  // "name" nor any other keyword below, so it previously fell through to a
  // generic toast with no field highlighted.
  [
    "tenant already exists",
    "name",
    i18n.t("tenants.form.errors.nameTaken"),
  ],
  // internal/tenant/validation_tenant.go:46 — the slug pattern rejection.
  ["dns-safe slug", "name"],
  ["display name", "display_name"],
  ["display_name", "display_name"],
  ["description", "description"],
  ["status", "status"],
  ["name", "name"],
]

export default function TenantAddOrUpdateForm() {
  const { id } = useParams<{ id?: string }>()
  const navigate = useNavigate()
  const location = useLocation()
  const { showSuccess, showError, parseError } = useToast()
  const { t } = useTranslation()

  const isEditing = Boolean(id)
  const isCreating = !isEditing
  // TEN-017: on a controlled instance core owns create and rename; the backend refuses both.
  const controlled = useControlledMode()

  const navState = location.state as { from?: string; backLabel?: string } | null
  const backTo = navState?.from ?? `/tenants`
  const backLabel =
    navState?.backLabel ?? (backTo === `/tenants` ? t("tenants.details.back") : t("common.actions.back"))

  const { data: tenantData, isLoading: isFetchingTenant } = useTenantById(id)
  const createTenantMutation = useCreateTenant()
  const updateTenantMutation = useUpdateTenant()

  const {
    register,
    handleSubmit,
    control,
    reset,
    setError,
    formState: { errors, isSubmitting, isDirty },
  } = useForm<CreateTenantFormData>({
    resolver: yupResolver(createTenantSchema),
    defaultValues: {
      name: "",
      display_name: "",
      description: "",
      // Not a choice: a tenant is always created pending and becomes active when
      // its first owner is assigned (MTN-018, UIX-263).
      status: "pending",
    },
    mode: "onTouched",
    reValidateMode: "onChange",
  })

  useEffect(() => {
    if (isEditing && tenantData) {
      reset({
        name: tenantData.name,
        display_name: tenantData.display_name,
        description: tenantData.description,
        status: tenantData.status,
      })
    }
  }, [isEditing, tenantData, reset])

  const isLoading = createTenantMutation.isPending || updateTenantMutation.isPending || isSubmitting
  const existingTenant = tenantData

  const { guard, isPromptOpen, confirmLeave, cancelLeave } = useUnsavedChangesGuard(isDirty)

  const onSubmit = async (data: CreateTenantFormData) => {
    try {
      const requestData = {
        name: data.name,
        display_name: data.display_name,
        description: data.description,
        status: data.status as TenantStatus,
      }

      if (isCreating) {
        await createTenantMutation.mutateAsync(requestData)
        showSuccess(t("tenants.form.created"))
      } else {
        const updated = await updateTenantMutation.mutateAsync({
          tenantId: id!,
          data: requestData,
        })
        // A rename moves the tenant's console and login to the new slug's hosts
        // (TEN-005); the old URLs stop resolving to it.
        showSuccess(
          existingTenant && updated?.name !== existingTenant.name && updated?.console_url
            ? t("tenants.form.renamed", { url: updated.console_url })
            : t("tenants.form.updated"),
        )
      }


      // A created record leaves nothing behind: Back must not show the form still
      // filled with what was submitted (UIX-239).
      if (isCreating) reset()
      navigate(backTo)
    } catch (error) {
      applyServerErrors(parseError(error), setError, BACKEND_FIELD_MAP, serverErrorFieldHints())
      showError(error)
    }
  }

  const pageTitle = isCreating
    ? t("tenants.form.createTitle")
    : t("tenants.form.editTitle", { name: existingTenant?.display_name || t("tenants.form.tenantFallback") })
  const submitButtonText = isCreating ? t("tenants.form.createTitle") : t("tenants.form.update")

  if (isEditing && isFetchingTenant) {
    return (
      <DetailsContainer>
        <div className="flex flex-col gap-6">
          <FormPageHeader
            backUrl={backTo}
            backLabel={backLabel}
            title={t("tenants.form.editTenant")}
            description={t("tenants.form.editDescription")}
          />
          <Card>
            <CardContent className="space-y-4 pt-6">
              <Skeleton className="h-5 w-40" />
              <div className="grid gap-4 md:grid-cols-2">
                {Array.from({ length: 4 }).map((_, i) => (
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

  if (isEditing && !isFetchingTenant && !tenantData) {
    return (
      <DetailsContainer>
        <div className="flex flex-col gap-6">
          <FormPageHeader
            backUrl={backTo}
            backLabel={backLabel}
            title={t("tenants.form.editTenant")}
            description={t("tenants.form.editDescription")}
          />
          <StatusMessage variant="shell" icon={AlertCircle} title={t("tenants.details.notFoundTitle")} description={t("tenants.details.notFoundDescription")}>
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
              ? t("tenants.form.createDescription")
              : t("tenants.form.editDescription")
          }
          showSystemBadge={existingTenant?.is_system}
          showWarning={existingTenant?.is_system || controlled}
          warningMessage={controlled
            ? t("tenants.form.controlledWarning")
            : t("tenants.form.systemWarning")}
        />

        <form onSubmit={handleSubmit(onSubmit)} className="space-y-6" key={id || "create"}>
          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t("tenants.form.basicInfo.title")}</CardTitle>
              <p className="text-sm text-muted-foreground">
                {t("tenants.form.basicInfo.description")}
              </p>
            </CardHeader>
            <CardContent className="space-y-4">
              <div className="grid gap-4 md:grid-cols-2">
                <FormSlugField
                  label={t("tenants.form.fields.name")}
                  placeholder={t("tenants.form.fields.namePlaceholder")}
                  // A disabled field says why (UIX-017); the description is its aria-describedby.
                  description={existingTenant?.is_system
                    ? t("tenants.form.fields.nameSystemHint")
                    : controlled
                      ? t("tenants.form.fields.nameControlledHint")
                      : t("tenants.form.fields.nameHint")}
                  sanitize={sanitizeName}
                  disabled={existingTenant?.is_system || controlled || isLoading}
                  error={errors.name?.message}
                  required
                  {...register("name")}
                />

                <FormInputField
                  label={t("tenants.form.fields.displayName")}
                  placeholder={t("tenants.form.fields.displayNamePlaceholder")}
                  description={t("tenants.form.fields.displayNameHint")}
                  disabled={isLoading}
                  error={errors.display_name?.message}
                  required
                  {...register("display_name")}
                />
              </div>

              <FormTextareaField
                label={t("tenants.header.description")}
                placeholder={t("tenants.form.fields.descriptionPlaceholder")}
                rows={3}
                disabled={isLoading}
                error={errors.description?.message}
                required
                {...register("description")}
              />

              {isCreating && (
                <p className="text-sm text-muted-foreground">{t("tenants.form.pendingNotice")}</p>
              )}

              {isEditing && (
              <div className="grid gap-4 md:grid-cols-2">
                <Controller
                  name="status"
                  control={control}
                  render={({ field }) => (
                    <FormSelectField
                      label={t("tenants.columns.status")}
                      placeholder={t("tenants.form.fields.statusPlaceholder")}
                      options={statusOptions()}
                      value={field.value}
                      onValueChange={field.onChange}
                      disabled={isLoading || isEditing}
                      error={errors.status?.message}
                      required
                    />
                  )}
                />
              </div>
              )}
            </CardContent>
          </Card>

          <FormErrorSummary errors={errors} />
          <div className="flex justify-end gap-3">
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
              disabled={(existingTenant?.is_system && isEditing) || (controlled && isCreating)}
            />
          </div>
        </form>

        <ConfirmationDialog
          open={isPromptOpen}
          onOpenChange={(open) => { if (!open) cancelLeave() }}
          onConfirm={confirmLeave}
          title={t("tenants.form.discard.title")}
          description={t("tenants.form.discard.description")}
          confirmText={t("tenants.form.discard.confirm")}
          cancelText={t("tenants.form.discard.cancel")}
          variant="destructive"
        />
      </div>
    </DetailsContainer>
  )
}
