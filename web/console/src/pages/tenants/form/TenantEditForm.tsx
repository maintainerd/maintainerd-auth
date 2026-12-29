import { TriangleAlert } from "lucide-react"
import { useEffect } from "react"
import { useParams, useNavigate, useLocation } from "react-router-dom"
import { useForm, Controller } from "react-hook-form"
import { yupResolver } from "@hookform/resolvers/yup"
import {
  Button,
  Card,
  CardContent,
  CardHeader,
  Skeleton,
} from "@maintainerd/maintainerd-ui"
import { CardTitle } from "@/components/card/CardTitle"
import { DetailsContainer } from "@/components/container"
import { RecordUnavailable } from "@/components/details"
import { FormPageHeader } from "@/components/header"
import {
  FormPage,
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
import { useTenantById, useUpdateTenant } from "@/hooks/useTenants"
import { useToast } from "@/hooks/useToast"
import { useControlledMode } from "@/hooks/useSetup"
import { useUnsavedChangesGuard } from "@/hooks/useUnsavedChangesGuard"
import { TENANT_FIELD_MAP, tenantErrorHints } from "./tenantErrors"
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

/** The settings of a tenant. A new one is made step by step (NewTenantPage). */
export default function TenantEditForm() {
  const { id = "" } = useParams<{ id: string }>()
  const navigate = useNavigate()
  const location = useLocation()
  const { showSuccess, showError, parseError } = useToast()
  const { t } = useTranslation()

  // TEN-017: on a controlled instance core owns create and rename; the backend refuses both.
  const controlled = useControlledMode()

  const navState = location.state as { from?: string; backLabel?: string } | null
  const backTo = navState?.from ?? `/tenants`
  const backLabel =
    navState?.backLabel ?? (backTo === `/tenants` ? t("tenants.details.back") : t("common.actions.back"))

  const { data: tenantData, isLoading: isFetchingTenant, error: loadError } = useTenantById(id)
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
      status: "pending",
    },
    mode: "onTouched",
    reValidateMode: "onChange",
  })

  useEffect(() => {
    if (tenantData) {
      reset({
        name: tenantData.name,
        display_name: tenantData.display_name,
        description: tenantData.description,
        status: tenantData.status,
      })
    }
  }, [tenantData, reset])

  const isLoading = updateTenantMutation.isPending || isSubmitting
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

      const updated = await updateTenantMutation.mutateAsync({
        tenantId: id,
        data: requestData,
      })
      // A rename moves the tenant's console and login to the new slug's hosts
      // (TEN-005); the old URLs stop resolving to it.
      showSuccess(
        existingTenant && updated?.name !== existingTenant.name && updated?.console_url
          ? t("tenants.form.renamed", { url: updated.console_url })
          : t("tenants.form.updated"),
      )
      navigate(backTo)
    } catch (error) {
      applyServerErrors(parseError(error), setError, TENANT_FIELD_MAP, tenantErrorHints())
      showError(error)
    }
  }

  const pageTitle = t("tenants.form.editTitle", { name: existingTenant?.display_name || t("tenants.form.tenantFallback") })

  if (isFetchingTenant) {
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

  if (!tenantData) {
    return (
      <DetailsContainer>
        <div className="flex flex-col gap-6">
          <FormPageHeader
            backUrl={backTo}
            backLabel={backLabel}
            title={t("tenants.form.editTenant")}
            description={t("tenants.form.editDescription")}
          />
          <RecordUnavailable error={loadError} notFoundTitle={t("tenants.details.notFoundTitle")} notFoundDescription={t("tenants.details.notFoundDescription")} backLabel={backLabel} onBack={() => guard(() => navigate(backTo))} />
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
          description={t("tenants.form.editDescription")}
          showSystemBadge={existingTenant?.is_system}
          showWarning={existingTenant?.is_system || controlled}
          warningMessage={controlled
            ? t("tenants.form.controlledWarning")
            : t("tenants.form.systemWarning")}
        />

        <FormPage onSubmit={handleSubmit(onSubmit)} key={id}>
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
                      disabled
                      error={errors.status?.message}
                      required
                    />
                  )}
                />
              </div>
            </CardContent>
          </Card>

          <FormErrorSummary errors={errors} />
          <div data-form-actions className="flex flex-wrap justify-end gap-3">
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
              submitText={t("tenants.form.update")}
              disabled={existingTenant?.is_system}
            />
          </div>
        </FormPage>

        <ConfirmationDialog
          open={isPromptOpen}
          onOpenChange={(open) => { if (!open) cancelLeave() }}
          onConfirm={confirmLeave}
          icon={TriangleAlert}
          tone="warning"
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
