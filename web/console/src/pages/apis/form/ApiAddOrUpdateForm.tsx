import { useMemo, useEffect, useState } from "react"
import { useParams, useNavigate, useLocation } from "react-router-dom"
import { useTranslation } from "react-i18next"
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
  FormSwitchField,
  type SelectOption,
  applyServerErrors,
  FormErrorSummary,
} from "@/components/form"
import { FormSlugField, FormSearchableSelectField, type SearchableSelectOption } from "@/components/inputs"
import { ConfirmationDialog } from "@/components/dialog"
import { apiSchema, type ApiFormData } from "@/lib/validations"
import { sanitizeName } from "@/lib/validations/regex"
import { useApi, useCreateApi, useUpdateApi } from "@/hooks/useApis"
import { useServices } from "@/hooks/useServices"
import { useToast } from "@/hooks/useToast"
import { useUnsavedChangesGuard } from "@/hooks/useUnsavedChangesGuard"
// Backend snake_case field keys → form field names, for routing structured
// server validation errors onto the offending inputs.
const BACKEND_FIELD_MAP: Record<string, keyof ApiFormData> = {
  name: "name",
  display_name: "displayName",
  "description": "description",
  status: "status",
  service_id: "serviceId",
  identifier: "identifier",
}

export default function ApiAddOrUpdateForm() {
  const { t } = useTranslation()
  // Status options for the select field
  const statusOptions: SelectOption[] = [
    { value: "active", label: t("apis.form.statusActive") },
    { value: "inactive", label: t("apis.form.statusInactive") },
  ]
  const { apiId } = useParams<{ apiId?: string }>()
  const navigate = useNavigate()
  const location = useLocation()
  const { showSuccess, showError, parseError } = useToast()
  const isEditing = !!apiId
  const isCreating = !isEditing

  // Honour where the user came from (e.g. the details page) so the back button,
  // Cancel, and post-submit navigation return there. Falls back to the listing.
  const navState = location.state as { from?: string; backLabel?: string } | null
  const backTo = navState?.from ?? `/apis`
  const backLabel = navState?.backLabel ?? (backTo === `/apis` ? t("apis.details.backToApis") : t("common.actions.back"))

  // Fetch existing API if editing
  const { data: apiData, isLoading: isFetchingApi } = useApi(apiId || '')
  // Auth0-style "Add permissions in the access token" switch (edit only; a new
  // API starts with it on).
  const [includePermissions, setIncludePermissions] = useState(true)
  const createApiMutation = useCreateApi()
  const updateApiMutation = useUpdateApi()

  // Services for the picker. The previous single `limit: 100` fetch made every
  // service past the hundredth unselectable, and Service is required — so those
  // APIs simply could not be created. The list endpoint ILIKEs `display_name`
  // (repository_service.go FindPaginated), so the term is pushed to the server
  // and only a page of matches is held in memory.
  const [serviceSearch, setServiceSearch] = useState("")

  const { data: servicesData, isLoading: isFetchingServices } = useServices({
    display_name: serviceSearch || undefined,
    page: 1,
    limit: 20,
    sort_by: 'display_name',
    sort_order: 'asc'
  })

  // Convert services to select options. The API's own service is merged in when
  // the current page doesn't contain it, so opening the edit form on service
  // #500 still renders its name instead of an empty trigger.
  const serviceOptions: SearchableSelectOption[] = useMemo(() => {
    const options = (servicesData?.rows ?? []).map(service => ({
      value: service.service_id,
      label: service.display_name,
      keywords: service.name,
    }))

    const current = apiData?.service
    if (current && !options.some(option => option.value === current.service_id)) {
      options.unshift({
        value: current.service_id,
        label: current.display_name,
        keywords: current.name,
      })
    }

    return options
  }, [servicesData, apiData])

  // React Hook Form setup
  const {
    register,
    handleSubmit,
    control,
    reset,
    setError,
    formState: { errors, isSubmitting, isDirty }
  } = useForm<ApiFormData>({
    resolver: yupResolver(apiSchema),
    defaultValues: {
      name: "",
      displayName: "",
      description: "",
      status: "active",
      serviceId: "",
      identifier: "",
    },
    mode: 'onTouched',
    reValidateMode: 'onChange',
  })

  // Reset form once the API loads. This no longer waits on the services page:
  // the picker is server-searched, so the owning service may legitimately never
  // appear in it — serviceOptions merges it in instead.
  useEffect(() => {
    if (!isEditing) return
    if (!apiData) return

    reset({
      name: apiData.name,
      displayName: apiData.display_name,
      description: apiData.description,
      status: apiData.status,
      serviceId: apiData.service?.service_id || "",
      identifier: apiData.identifier ?? "",
    })
    setIncludePermissions(apiData.include_permissions_in_token ?? true)
  }, [isEditing, apiData, reset])

  const isLoading = createApiMutation.isPending || updateApiMutation.isPending || isSubmitting
  const existingApi = apiData

  // Warn before discarding unsaved edits (browser close/refresh + guarded exits).
  const { guard, isPromptOpen, confirmLeave, cancelLeave } = useUnsavedChangesGuard(isDirty)

  const onSubmit = async (data: ApiFormData) => {
    try {
      const requestData = {
        name: data.name,
        display_name: data.displayName,
        description: data.description,
        status: data.status,
        service_id: data.serviceId,
      }

      if (isCreating) {
        await createApiMutation.mutateAsync({ ...requestData, ...(data.identifier ? { identifier: data.identifier } : {}) })
        showSuccess(t("apis.form.created"))
      } else {
        await updateApiMutation.mutateAsync({
          apiId: apiId!,
          data: { ...requestData, include_permissions_in_token: includePermissions }
        })
        showSuccess(t("apis.form.updated"))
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
        ["identifier", "identifier"],
        ["service", "serviceId"],
        ["status", "status"],
        ["name", "name"],
      ], "name")
      showError(error)
    }
  }

  const pageTitle = isCreating
    ? t("apis.form.createTitle")
    : t("apis.form.editNamedTitle", { name: existingApi?.display_name || t("apis.form.fallbackName") })
  const pageDescription = isCreating
    ? t("apis.form.createDescription")
    : t("apis.form.editDescription")
  const submitButtonText = isCreating ? t("apis.form.createTitle") : t("apis.form.update")

  // Loading state while fetching the API to edit
  if (isEditing && isFetchingApi) {
    return (
      <DetailsContainer>
        <div className="flex flex-col gap-6">
          <FormPageHeader
            backUrl={backTo}
            backLabel={backLabel}
            title={t("apis.form.editTitle")}
            description={pageDescription}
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

  // Not-found state
  if (isEditing && !isFetchingApi && !apiData) {
    return (
      <DetailsContainer>
        <div className="flex flex-col gap-6">
          <FormPageHeader
            backUrl={backTo}
            backLabel={backLabel}
            title={t("apis.form.editTitle")}
            description={pageDescription}
          />
          <StatusMessage variant="shell" icon={AlertCircle} title={t("apis.details.notFoundTitle")} description={t("apis.form.notFoundDescription")}>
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
          description={pageDescription}
          showSystemBadge={existingApi?.is_system}
          showWarning={existingApi?.is_system}
          warningMessage={t("apis.form.systemWarning")}
        />

        {/* Form */}
        <form onSubmit={handleSubmit(onSubmit)} className="space-y-6" key={apiId || 'create'}>
          {/* Basic Information */}
          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t("apis.form.basicInfo.title")}</CardTitle>
              <p className="text-sm text-muted-foreground">
                {t("apis.form.basicInfo.description")}
              </p>
            </CardHeader>
            <CardContent className="space-y-4">
              <div className="grid gap-4 md:grid-cols-2">
                <FormSlugField
                  label={t("apis.form.nameLabel")}
                  placeholder={t("apis.form.namePlaceholder")}
                  description={t("apis.form.nameDescription")}
                  sanitize={sanitizeName}
                  disabled={existingApi?.is_system || isLoading}
                  error={errors.name?.message}
                  required
                  {...register("name")}
                />

                <FormInputField
                  label={t("apis.form.displayNameLabel")}
                  placeholder={t("apis.form.displayNamePlaceholder")}
                  description={t("apis.form.displayNameDescription")}
                  disabled={isLoading}
                  error={errors.displayName?.message}
                  required
                  {...register("displayName")}
                />
              </div>

              <FormInputField
                label={t("apis.form.identifierLabel")}
                placeholder={t("apis.form.identifierPlaceholder")}
                description={
                  isCreating
                    ? t("apis.form.identifierCreateDescription")
                    : t("apis.form.identifierEditDescription")
                }
                disabled={!isCreating || isLoading}
                error={errors.identifier?.message}
                {...register("identifier")}
              />

              {/* Optional: the server's APICreateRequestDTO has no Required rule
                  on description, so the asterisk was blocking a submission the
                  API would have accepted. */}
              <FormTextareaField
                label={t("apis.form.descriptionLabel")}
                placeholder={t("apis.form.descriptionPlaceholder")}
                rows={3}
                disabled={isLoading}
                error={errors.description?.message}
                {...register("description")}
              />

              <div className="grid gap-4 md:grid-cols-2">
                <Controller
                  name="serviceId"
                  control={control}
                  render={({ field }) => (
                    <FormSearchableSelectField
                      id="service"
                      label={t("apis.form.serviceLabel")}
                      placeholder={t("apis.form.servicePlaceholder")}
                      loadingText={t("apis.form.serviceLoading")}
                      emptyText={t("apis.form.serviceEmpty")}
                      options={serviceOptions}
                      value={field.value}
                      onValueChange={field.onChange}
                      searchValue={serviceSearch}
                      onSearchChange={setServiceSearch}
                      loading={isFetchingServices}
                      disabled={isLoading || (existingApi?.is_system && isEditing)}
                      error={errors.serviceId?.message}
                      required
                    />
                  )}
                />

                <Controller
                  name="status"
                  control={control}
                  render={({ field }) => (
                    <FormSelectField
                      label={t("apis.form.statusLabel")}
                      placeholder={t("apis.form.statusPlaceholder")}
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

              {isEditing && (
                <FormSwitchField
                  label={t("apis.form.includePermissionsLabel")}
                  description={t("apis.form.includePermissionsDescription")}
                  checked={includePermissions}
                  onCheckedChange={setIncludePermissions}
                  disabled={isLoading || existingApi?.is_system}
                />
              )}
            </CardContent>
          </Card>

          {/* Actions */}
          <FormErrorSummary errors={errors} />
          <div className="flex items-center justify-end gap-3">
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
              disabled={existingApi?.is_system && isEditing}
            />
          </div>
        </form>

        <ConfirmationDialog
          open={isPromptOpen}
          onOpenChange={(open) => { if (!open) cancelLeave() }}
          onConfirm={confirmLeave}
          title={t("apis.form.discard.title")}
          description={t("apis.form.discard.description")}
          confirmText={t("apis.form.discard.confirm")}
          cancelText={t("apis.form.discard.cancel")}
          variant="destructive"
        />
      </div>
    </DetailsContainer>
  )
}
