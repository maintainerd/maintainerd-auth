import { useState, useEffect } from "react"
import { useParams, useNavigate, useLocation } from "react-router-dom"
import { useForm, Controller, type Resolver } from "react-hook-form"
import { yupResolver } from "@hookform/resolvers/yup"
import { TriangleAlert } from "lucide-react"
import {
  Button,
  Card,
  CardContent,
  CardHeader,
  Skeleton,
  Alert,
  AlertDescription,
  Label,
  Checkbox,
} from "@maintainerd/maintainerd-ui"
import { CardTitle } from "@/components/card/CardTitle"
import { DetailsContainer } from "@/components/container"
import { RecordUnavailable } from "@/components/details"
import { FormPageHeader } from "@/components/header"
import {
  FormPage,
  FormTextareaField,
  FormSelectField,
  FormSubmitButton,
  type SelectOption,
  applyServerErrors,
  hintsFromFieldMap,
  FormErrorSummary,
} from "@/components/form"
import { FormSlugField, FormSwitchSubContainer, FormSearchableSelectField, FormCheckboxSubContainer } from "@/components/inputs"
import { registrationFlowSchema, type RegistrationFlowFormData } from "@/lib/validations"
import { flowNameCase } from "@/lib/validations/regex"
import {
  useRegistrationFlow,
  useCreateRegistrationFlow,
  useUpdateRegistrationFlow,
  useRegistrationFlowRoles,
} from "@/hooks/useRegistrationFlows"
import { assignableFlowRoles } from "../details/utils"
import { useClients } from "@/hooks/useClients"
import { useRoles } from "@/hooks/useRoles"
import { useToast } from "@/hooks/useToast"
import { useUnsavedChangesGuard } from "@/hooks/useUnsavedChangesGuard"
import { ConfirmationDialog } from "@/components/dialog"
import type { RegistrationFlowStatus } from "@/services/api/registration-flows/types"
import { Trans, useTranslation } from "react-i18next"
import type { TFunction } from "i18next"

// 'active' and 'inactive' are the only statuses the backend accepts (see
// validation_registration_flow.go). A 'draft' option produced a 400 on save.
const statusOptions = (t: TFunction): SelectOption[] => [
  { value: "active", label: t("registrationFlows.form.status.active") },
  { value: "inactive", label: t("registrationFlows.form.status.inactive") },
]

const REGISTRATION_FIELDS = [
  { value: "email", labelKey: "registrationFlows.config.fields.email" },
  { value: "fullname", labelKey: "registrationFlows.config.fields.fullname" },
  { value: "phone", labelKey: "registrationFlows.config.fields.phone" },
] as const

export default function RegistrationFlowAddOrUpdateForm() {
  const { registrationFlowId } = useParams<{ registrationFlowId?: string }>()
  const navigate = useNavigate()
  const location = useLocation()
  const { showSuccess, showError, parseError } = useToast()
  const { t } = useTranslation()

  const isEditing = Boolean(registrationFlowId)
  const isCreating = !isEditing

  const navState = location.state as { from?: string; backLabel?: string } | null
  const listingUrl = `/registration-flows`
  const backTo = navState?.from ?? listingUrl
  const backLabel = navState?.backLabel ?? t("registrationFlows.details.back")

  const { data: registrationFlow, isLoading: isFetchingRegistrationFlow, error: flowError } = useRegistrationFlow(registrationFlowId || "")
  const createRegistrationFlowMutation = useCreateRegistrationFlow()
  const updateRegistrationFlowMutation = useUpdateRegistrationFlow()

  const [clientSearchValue, setClientSearchValue] = useState("")

  const { data: clientsData } = useClients({
    name: clientSearchValue || undefined,
    // Nobody signs up through a machine client, or an inactive one.
    client_type: 'traditional,spa,mobile',
    status: 'active',
    limit: 10,
    page: 1,
    sort_by: 'name',
    sort_order: 'asc',
  })

  const { data: rolesData, isLoading: isLoadingRoles } = useRoles({
    page: 1,
    limit: 100,
    sort_by: "name",
    sort_order: "asc",
  })
  // System and inactive roles are refused by the server, so they are not offered (UIX-299).
  const roleOptions = assignableFlowRoles(rolesData?.rows)

  // The flow's currently-assigned roles, needed to hydrate the picker on edit.
  const { data: existingRolesData, isLoading: isFetchingFlowRoles, error: rolesError } = useRegistrationFlowRoles(
    registrationFlowId || "",
    { page: 1, limit: 100 },
    { enabled: isEditing },
  )
  // A save replaces the role set, so the form does not open without it: saved
  // like that, the flow lost every role it had (UIX-372).
  const loadError = flowError ?? rolesError

  const {
    register,
    handleSubmit,
    control,
    watch,
    reset,
    setError,
    formState: { errors, isSubmitting, isDirty },
  } = useForm<RegistrationFlowFormData>({
    resolver: yupResolver(registrationFlowSchema) as Resolver<RegistrationFlowFormData>,
    defaultValues: {
      name: "",
      description: "",
      status: "active",
      clientId: "",
      verificationRequired: false,
      requiredFields: [],
      roleIds: [],
    },
    mode: "onTouched",
    reValidateMode: "onChange",
  })

  const nameValue = watch("name")

  // Everything the form owns is hydrated in ONE reset, keyed on the fetched
  // records. verification_required, required_fields and the role selection used
  // to live in component state that the edit path never populated — so every
  // save silently posted `required_fields: []` and `verification_required: false`,
  // wiping the flow's field requirements and downgrading its verification policy.
  // Keeping them in the form also lets isDirty (the unsaved-changes guard) see them.
  const isHydrating = isEditing && (isFetchingRegistrationFlow || isFetchingFlowRoles)

  useEffect(() => {
    if (!isEditing || !registrationFlow || !existingRolesData) return

    reset({
      name: registrationFlow.name,
      description: registrationFlow.description ?? "",
      status: registrationFlow.status,
      clientId: registrationFlow.client_id ?? "",
      verificationRequired: registrationFlow.verification_required ?? false,
      requiredFields: (registrationFlow.required_fields ?? []).filter(
        (field): field is (typeof REGISTRATION_FIELDS)[number]["value"] =>
          REGISTRATION_FIELDS.some((option) => option.value === field),
      ),
      roleIds: existingRolesData.rows.map((role) => role.role_id),
    })
  }, [isEditing, registrationFlow, existingRolesData, reset])

  const isLoading =
    isFetchingRegistrationFlow ||
    createRegistrationFlowMutation.isPending ||
    updateRegistrationFlowMutation.isPending ||
    isSubmitting

  const existingFlow = registrationFlow
  // A rename changes the flow's public registration link.
  const isRenamed = Boolean(existingFlow && nameValue && nameValue !== existingFlow.name)
  const pageTitle = isCreating
    ? t("registrationFlows.form.createTitle")
    : t("registrationFlows.form.editTitle", { name: existingFlow?.name || t("registrationFlows.form.flowFallback") })
  const submitButtonText = isCreating ? t("registrationFlows.form.createTitle") : t("registrationFlows.form.update")

  const { guard, isPromptOpen, confirmLeave, cancelLeave } = useUnsavedChangesGuard(isDirty)

  const onSubmit = async (data: RegistrationFlowFormData) => {
    try {
      // There is no `identifier` to submit: the name is the selector, and on
      // create and refuses to change it afterwards, so a published registration
      // link keeps resolving after a rename.
      let flowId: string
      if (isEditing) {
        await updateRegistrationFlowMutation.mutateAsync({
          registrationFlowId: registrationFlowId!,
          data: {
            name: data.name,
            description: data.description,
            status: data.status as RegistrationFlowStatus,
            verification_required: data.verificationRequired,
            required_fields: data.requiredFields,
            role_ids: data.roleIds,
          },
        })
        flowId = registrationFlowId!
      } else {
        const createdFlow = await createRegistrationFlowMutation.mutateAsync({
          name: data.name,
          description: data.description,
          status: data.status as RegistrationFlowStatus,
          client_id: data.clientId,
          verification_required: data.verificationRequired,
          required_fields: data.requiredFields,
          role_ids: data.roleIds,
        })
        flowId = createdFlow.registration_flow_id
      }

      showSuccess(isEditing ? t("registrationFlows.form.updated") : t("registrationFlows.form.created"))

      // A created record leaves nothing behind: Back must not show the form still
      // filled with what was submitted (UIX-239).
      if (isCreating) reset()
      navigate(`/registration-flows/${flowId}`)
    } catch (error) {
      // Route backend errors onto the offending field where we can: structured
      // field errors first, otherwise keyword-match the message (this is what
      // surfaces the 409 "registration flow with this name already exists" on the
      // name field). The backend keys field errors by its snake_case JSON tag.
      const BACKEND_FIELD_MAP: Record<string, keyof RegistrationFlowFormData> = {
        name: "name",
        "description": "description",
        status: "status",
        client_id: "clientId",
        verification_required: "verificationRequired",
        required_fields: "requiredFields",
        role_ids: "roleIds",
      }
      applyServerErrors(parseError(error), setError, BACKEND_FIELD_MAP, hintsFromFieldMap(BACKEND_FIELD_MAP))
      showError(error)
    }
  }

  // Loading state while fetching the flow (and its roles) to edit. Rendering the
  // skeleton until BOTH have resolved means the single reset above always runs
  // before the form is interactive, so it can never clobber a user's edit.
  if (isHydrating) {
    return (
      <DetailsContainer>
        <div className="flex flex-col gap-6">
          <FormPageHeader
            backUrl={backTo}
            backLabel={backLabel}
            title={t("registrationFlows.form.editFlow")}
            description={t("registrationFlows.form.editDescription")}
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

  if (isEditing && (!registrationFlow || !existingRolesData)) {
    return (
      <DetailsContainer>
        <div className="flex flex-col gap-6">
          <FormPageHeader
            backUrl={backTo}
            backLabel={backLabel}
            title={t("registrationFlows.form.editFlow")}
            description={t("registrationFlows.form.editDescription")}
          />
          <RecordUnavailable error={loadError} notFoundTitle={t("registrationFlows.details.notFoundTitle")} notFoundDescription={t("registrationFlows.details.notFoundDescription")} backLabel={backLabel} onBack={() => guard(() => navigate(backTo))} />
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
              ? t("registrationFlows.form.createDescription")
              : t("registrationFlows.form.editDescription")
          }
          showSystemBadge={existingFlow?.is_system}
          showWarning={existingFlow?.is_system}
          warningMessage={t("registrationFlows.form.systemWarning")}
        />

        <FormPage onSubmit={handleSubmit(onSubmit)} key={registrationFlowId || "create"}>
          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t("registrationFlows.form.basicInfo.title")}</CardTitle>
              <p className="text-sm text-muted-foreground">
                {t("registrationFlows.form.basicInfo.description")}
              </p>
            </CardHeader>
            <CardContent className="space-y-4">
              <div className="grid gap-4 md:grid-cols-2">
                {/* The name IS the public registration-link selector, so it is a
                    slug field. The sanitizer matches the backend pattern exactly
                    (and turns spaces into hyphens) so the input can never produce
                    a value validation would reject. */}
                <FormSlugField
                  label={t("registrationFlows.form.fields.name")}
                  placeholder={t("registrationFlows.form.fields.namePlaceholder")}
                  description={t("registrationFlows.form.fields.nameHint")}
                  normalize={flowNameCase}
                  disabled={isLoading || existingFlow?.is_system}
                  error={errors.name?.message}
                  required
                  {...register("name")}
                />

                <Controller
                  name="status"
                  control={control}
                  render={({ field }) => (
                    <FormSelectField
                      label={t("registrationFlows.columns.status")}
                      placeholder={t("registrationFlows.form.fields.statusPlaceholder")}
                      options={statusOptions(t)}
                      value={field.value}
                      onValueChange={field.onChange}
                      disabled={isLoading}
                      error={errors.status?.message}
                      description={t("registrationFlows.form.fields.statusHint")}
                      required
                    />
                  )}
                />
              </div>

              {/* Renaming changes the flow's public link, so say so plainly
                  rather than letting an operator discover it from a partner's
                  bug report. */}
              {isEditing && isRenamed && (
                <Alert variant="destructive">
                  <TriangleAlert className="size-4" />
                  <AlertDescription>
                    <p>
                      <Trans
                        i18nKey="registrationFlows.form.renameWarning"
                        values={{ name: nameValue }}
                        components={{ code: <code className="font-mono break-all" /> }}
                      />
                    </p>
                  </AlertDescription>
                </Alert>
              )}

              <FormTextareaField
                label={t("registrationFlows.form.fields.description")}
                placeholder={t("registrationFlows.form.fields.descriptionPlaceholder")}
                rows={4}
                disabled={isLoading}
                error={errors.description?.message}
                {...register("description")}
              />

              <div className="grid gap-4 md:grid-cols-2">
                <Controller
                  name="clientId"
                  control={control}
                  render={({ field }) => (
                    <FormSearchableSelectField
                      id="client"
                      label={t("registrationFlows.header.client")}
                      placeholder={t("registrationFlows.form.fields.clientPlaceholder")}
                      emptyText={t("registrationFlows.form.fields.clientEmpty")}
                      value={field.value}
                      onValueChange={field.onChange}
                      options={(clientsData?.rows ?? []).map((client) => ({
                        value: client.client_id,
                        label: client.name,
                        description: client.display_name,
                      }))}
                      searchValue={clientSearchValue}
                      onSearchChange={setClientSearchValue}
                      disabled={isLoading || isEditing}
                      error={errors.clientId?.message}
                      required
                      description={
                        isEditing
                          ? t("registrationFlows.form.fields.clientFixedHint")
                          : t("registrationFlows.form.fields.clientHint")
                      }
                    />
                  )}
                />
              </div>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t("registrationFlows.form.configuration.title")}</CardTitle>
              <p className="text-sm text-muted-foreground">
                {t("registrationFlows.form.configuration.description")}
              </p>
            </CardHeader>
            <CardContent className="space-y-4">
              <Controller
                name="verificationRequired"
                control={control}
                render={({ field }) => (
                  <FormSwitchSubContainer
                    id="verification-required"
                    label={t("registrationFlows.form.configuration.verificationLabel")}
                    description={t("registrationFlows.form.configuration.verificationHint")}
                    checked={Boolean(field.value)}
                    onCheckedChange={field.onChange}
                    disabled={isLoading}
                  />
                )}
              />

              <Controller
                name="requiredFields"
                control={control}
                render={({ field }) => {
                  const value = field.value ?? []
                  return (
                    <div data-md-listing-nested className="space-y-3 rounded-md border p-4">
                      <div>
                        <Label>{t("registrationFlows.form.configuration.requiredFieldsLabel")}</Label>
                        <p className="text-xs text-muted-foreground">
                          {t("registrationFlows.form.configuration.requiredFieldsHint")}
                        </p>
                      </div>
                      <div className="grid gap-3 md:grid-cols-3">
                        {REGISTRATION_FIELDS.map((option) => (
                          <div key={option.value} className="flex items-center gap-2">
                            <Checkbox
                              id={`required-${option.value}`}
                              checked={value.includes(option.value)}
                              onCheckedChange={(checked) => {
                                field.onChange(
                                  checked === true
                                    ? [...new Set([...value, option.value])]
                                    : value.filter((entry) => entry !== option.value),
                                )
                              }}
                              disabled={isLoading}
                            />
                            <Label htmlFor={`required-${option.value}`} className="cursor-pointer font-normal">
                              {t(option.labelKey)}
                            </Label>
                          </div>
                        ))}
                      </div>
                      {errors.requiredFields && (
                        <p className="text-sm text-destructive">{errors.requiredFields.message}</p>
                      )}
                    </div>
                  )
                }}
              />
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t("registrationFlows.roles.title")}</CardTitle>
              <p className="text-sm text-muted-foreground">
                {t("registrationFlows.form.rolesDescription")}
              </p>
            </CardHeader>
            <CardContent>
              <Controller
                name="roleIds"
                control={control}
                render={({ field }) => {
                  const value = field.value ?? []
                  const toggleRole = (id: string) =>
                    field.onChange(value.includes(id) ? value.filter((entry) => entry !== id) : [...value, id])

                  return (
                    <FormCheckboxSubContainer
                      options={roleOptions.map((role) => ({
                        value: role.role_id,
                        title: role.name,
                        description: role.description,
                      }))}
                      selected={value}
                      onToggle={toggleRole}
                      disabled={isLoading}
                      loading={isLoadingRoles}
                      emptyText={t("registrationFlows.assignRoles.noneAvailable")}
                      footer={
                        value.length > 0 ? (
                          <p className="mt-2 text-xs text-muted-foreground">
                            {t("registrationFlows.assignRoles.selected", { count: value.length })}
                          </p>
                        ) : undefined
                      }
                    />
                  )
                }}
              />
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
              submittingText={t("registrationFlows.form.saving")}
              submitText={submitButtonText}
              disabled={existingFlow?.is_system && isEditing}
            />
          </div>
        </FormPage>

        <ConfirmationDialog
          open={isPromptOpen}
          onOpenChange={(open) => { if (!open) cancelLeave() }}
          onConfirm={confirmLeave}
          icon={TriangleAlert}
          tone="warning"
          title={t("registrationFlows.form.discard.title")}
          description={t("registrationFlows.form.discard.description")}
          confirmText={t("registrationFlows.form.discard.confirm")}
          cancelText={t("registrationFlows.form.discard.cancel")}
          variant="destructive"
        />
      </div>
    </DetailsContainer>
  )
}
