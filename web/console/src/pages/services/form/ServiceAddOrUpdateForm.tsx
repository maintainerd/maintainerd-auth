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
import { serviceSchema, type ServiceFormData } from "@/lib/validations"
import { sanitizeName } from "@/lib/validations/regex"
import { useService, useCreateService, useUpdateService } from "@/hooks/useServices"
import { useToast } from "@/hooks/useToast"
import { useUnsavedChangesGuard } from "@/hooks/useUnsavedChangesGuard"
import { useTranslation } from "react-i18next"
import type { TFunction } from "i18next"

// Status options for the select field
const statusOptions = (t: TFunction): SelectOption[] => [
  { value: "active", label: t("services.form.status.active") },
  { value: "maintenance", label: t("services.form.status.maintenance") },
  { value: "deprecated", label: t("services.form.status.deprecated") },
  { value: "inactive", label: t("services.form.status.inactive") },
]

// Backend snake_case field keys → form field names, for routing structured
// server validation errors onto the offending inputs.
const BACKEND_FIELD_MAP: Record<string, keyof ServiceFormData> = {
  name: "name",
  display_name: "displayName",
  "description": "description",
  version: "version",
  status: "status",
}

export default function ServiceAddOrUpdateForm() {
  const { serviceId } = useParams<{ serviceId?: string }>()
  const navigate = useNavigate()
  const location = useLocation()
  const { showSuccess, showError, parseError } = useToast()
  const { t } = useTranslation()

  const isEditing = Boolean(serviceId)
  const isCreating = !isEditing

  // Honour where the user came from so the back button and post-submit
  // navigation return there. Falls back to the listing.
  const navState = location.state as { from?: string; backLabel?: string } | null
  const backTo = navState?.from ?? `/services`
  const backLabel = navState?.backLabel ?? (backTo === `/services` ? t("services.details.back") : t("common.actions.back"))

  // Fetch existing service if editing
  const { data: serviceData, isLoading: isFetchingService } = useService(serviceId || '')
  const createServiceMutation = useCreateService()
  const updateServiceMutation = useUpdateService()

  // React Hook Form setup
  const {
    register,
    handleSubmit,
    control,
    reset,
    setError,
    formState: { errors, isSubmitting, isDirty }
  } = useForm<ServiceFormData>({
    resolver: yupResolver(serviceSchema),
    defaultValues: {
      name: "",
      displayName: "",
      description: "",
      version: "v0.1.0",
      status: "active",
    },
    mode: 'onTouched',
    reValidateMode: 'onChange',
  })

  // Load existing service data if editing
  useEffect(() => {
    if (isEditing && serviceData) {
      reset({
        name: serviceData.name,
        displayName: serviceData.display_name,
        description: serviceData.description,
        version: serviceData.version,
        status: serviceData.status,
      })
    }
  }, [isEditing, serviceData, reset])

  const isLoading = createServiceMutation.isPending || updateServiceMutation.isPending || isSubmitting
  const existingService = serviceData

  // Warn before discarding unsaved edits (browser close/refresh + guarded exits).
  const { guard, isPromptOpen, confirmLeave, cancelLeave } = useUnsavedChangesGuard(isDirty)

  const onSubmit = async (data: ServiceFormData) => {
    try {
      const requestData = {
        name: data.name,
        display_name: data.displayName,
        description: data.description,
        version: data.version,
        status: data.status,
      }

      if (isCreating) {
        await createServiceMutation.mutateAsync(requestData)
        showSuccess(t("services.form.created"))
      } else {
        await updateServiceMutation.mutateAsync({
          serviceId: serviceId!,
          data: requestData
        })
        showSuccess(t("services.form.updated"))
      }

      // A created record leaves nothing behind: Back must not show the form still
      // filled with what was submitted (UIX-239).
      if (isCreating) reset()
      navigate(backTo)
    } catch (error) {
      // Route backend errors onto the offending field where we can: structured
      // field errors first, otherwise keyword-match the message. Anything
      // unmapped still shows via the toast.
      // Most specific first, so "display name" doesn't land on "name".
      applyServerErrors(parseError(error), setError, BACKEND_FIELD_MAP, [
        ["display name", "displayName"],
        ["display_name", "displayName"],
        ["description", "description"],
        ["version", "version"],
        ["status", "status"],
        ["name", "name"],
      ], "name")
      showError(error)
    }
  }

  const pageTitle = isCreating
    ? t("services.form.createTitle")
    : t("services.form.editTitle", { name: existingService?.display_name || t("services.form.serviceFallback") })
  const submitButtonText = isCreating ? t("services.form.createTitle") : t("services.form.update")

  // Show loading state while fetching service data
  if (isEditing && isFetchingService) {
    return (
      <DetailsContainer>
        <div className="flex flex-col gap-6">
          <FormPageHeader
            backUrl={backTo}
            backLabel={backLabel}
            title={t("services.form.editService")}
            description={t("services.form.editDescription")}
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

  // Show error if service not found
  if (isEditing && !isFetchingService && !serviceData) {
    return (
      <DetailsContainer>
        <div className="flex flex-col gap-6">
          <FormPageHeader
            backUrl={backTo}
            backLabel={backLabel}
            title={t("services.form.editService")}
            description={t("services.form.editDescription")}
          />
          <StatusMessage variant="shell" icon={AlertCircle} title={t("services.details.notFoundTitle")} description={t("services.details.notFoundDescription")}>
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
              ? t("services.form.createDescription")
              : t("services.form.editDescription")
          }
          showSystemBadge={existingService?.is_system}
          showWarning={existingService?.is_system}
          warningMessage={t("services.form.systemWarning")}
        />

        <form onSubmit={handleSubmit(onSubmit)} className="space-y-6" key={serviceId || "create"}>
          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t("services.form.basicInfo.title")}</CardTitle>
              <p className="text-sm text-muted-foreground">
                {t("services.form.basicInfo.description")}
              </p>
            </CardHeader>
            <CardContent className="space-y-4">
              <div className="grid gap-4 md:grid-cols-2">
                <FormSlugField
                  label={t("services.header.serviceName")}
                  placeholder={t("services.form.fields.namePlaceholder")}
                  description={t("services.form.fields.nameHint")}
                  sanitize={sanitizeName}
                  disabled={existingService?.is_system || isLoading}
                  error={errors.name?.message}
                  required
                  {...register("name")}
                />

                <FormInputField
                  label={t("services.form.fields.displayName")}
                  placeholder={t("services.form.fields.displayNamePlaceholder")}
                  description={t("services.form.fields.displayNameHint")}
                  disabled={isLoading}
                  error={errors.displayName?.message}
                  required
                  {...register("displayName")}
                />
              </div>

              {/* No `required`: serviceSchema only bounds the length (max 255) and
                  defaults to "", matching the backend, which validates Length(0, 255)
                  with no Required rule. The asterisk promised a validation error the
                  form never raises and the server never returns. */}
              <FormTextareaField
                label={t("services.form.fields.description")}
                placeholder={t("services.form.fields.descriptionPlaceholder")}
                rows={3}
                disabled={isLoading}
                error={errors.description?.message}
                {...register("description")}
              />

              <div className="grid gap-4 md:grid-cols-2">
                <FormInputField
                  label={t("services.columns.version")}
                  placeholder={t("services.form.fields.versionPlaceholder")}
                  description={t("services.form.fields.versionHint")}
                  disabled={isLoading}
                  error={errors.version?.message}
                  required
                  {...register("version")}
                />

                <Controller
                  name="status"
                  control={control}
                  render={({ field }) => (
                    <FormSelectField
                      label={t("services.columns.status")}
                      placeholder={t("services.form.fields.statusPlaceholder")}
                      options={statusOptions(t)}
                      value={field.value}
                      onValueChange={field.onChange}
                      disabled={isLoading}
                      error={errors.status?.message}
                      required
                    />
                  )}
                />
              </div>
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
              disabled={existingService?.is_system && isEditing}
            />
          </div>
        </form>

        <ConfirmationDialog
          open={isPromptOpen}
          onOpenChange={(open) => { if (!open) cancelLeave() }}
          onConfirm={confirmLeave}
          title={t("services.form.discard.title")}
          description={t("services.form.discard.description")}
          confirmText={t("services.form.discard.confirm")}
          cancelText={t("services.form.discard.cancel")}
          variant="destructive"
        />
      </div>
    </DetailsContainer>
  )
}
