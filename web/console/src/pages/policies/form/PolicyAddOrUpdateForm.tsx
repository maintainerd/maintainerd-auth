import { useEffect, useState } from "react"
import { useParams, useNavigate, useLocation } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { useForm, Controller, useFieldArray } from "react-hook-form"
import { yupResolver } from "@hookform/resolvers/yup"
import { AlertCircle, ArrowLeft, Plus } from "lucide-react"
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
  FormInputField,
  FormTextareaField,
  FormSelectField,
  FormSubmitButton,
  type SelectOption,
  applyServerErrors,
  FormErrorSummary,
} from "@/components/form"
import { ConfirmationDialog } from "@/components/dialog"
import { policySchema, type PolicyFormData } from "@/lib/validations"
import { usePolicy, useCreatePolicy, useUpdatePolicy } from "@/hooks/usePolicies"
import { useToast } from "@/hooks/useToast"
import { flattenDetails } from "@/lib/errorDetails"
import { useUnsavedChangesGuard } from "@/hooks/useUnsavedChangesGuard"
import { StatementField } from "./components"


// Backend snake_case field keys → form field names, for routing structured
// server validation errors onto the offending inputs.
const BACKEND_FIELDS = ["name", "description", "version", "status"] as const satisfies readonly (keyof PolicyFormData)[]
const BACKEND_FIELD_MAP: Record<string, keyof PolicyFormData> = Object.fromEntries(
  BACKEND_FIELDS.map((field) => [field, field]),
)

export default function PolicyAddOrUpdateForm() {
  const { t } = useTranslation()
  // Status options for the select field
  const statusOptions: SelectOption[] = [
    { value: "active", label: t("policies.form.statusActive") },
    { value: "inactive", label: t("policies.form.statusInactive") },
  ]
  const { policyId } = useParams<{ policyId?: string }>()
  const navigate = useNavigate()
  const location = useLocation()
  const { showSuccess, showError, parseError } = useToast()

  const isEditing = Boolean(policyId)
  const isCreating = !isEditing

  // Honour where the user came from so back/cancel/save return there.
  const navState = location.state as { from?: string; backLabel?: string } | null
  const backTo = navState?.from ?? `/policies`
  const backLabel = navState?.backLabel ?? (backTo === `/policies` ? t("policies.form.backLabel") : t("common.actions.back"))

  // Fetch existing policy if editing
  const { data: policyData, isLoading: isFetchingPolicy } = usePolicy(policyId || '')
  const createPolicyMutation = useCreatePolicy()
  const updatePolicyMutation = useUpdatePolicy()

  // React Hook Form setup
  const {
    register,
    handleSubmit,
    control,
    reset,
    setError,
    formState: { errors, isSubmitting, isDirty }
  } = useForm<PolicyFormData>({
    resolver: yupResolver(policySchema),
    defaultValues: {
      name: "",
      description: "",
      version: "1.0.0",
      status: "active",
      document: {
        statement: [
          {
            effect: "allow",
            action: [""],
            resource: [""],
          }
        ]
      }
    },
    mode: 'onTouched',
    reValidateMode: 'onChange',
  })

  // Field array for managing statements
  const { fields: statements, append: appendStatement, remove: removeStatement } = useFieldArray({
    control,
    name: "document.statement"
  })

  // Load existing policy data if editing
  useEffect(() => {
    if (isEditing && policyData) {
      reset({
        name: policyData.name,
        description: policyData.description ?? "",
        version: policyData.version,
        status: policyData.status,
        document: {
          statement: policyData.document.statement,
        },
      })
    }
  }, [isEditing, policyData, reset])

  const isLoading = createPolicyMutation.isPending || updatePolicyMutation.isPending || isSubmitting
  const existingPolicy = policyData

  // Warn before discarding unsaved edits (browser close/refresh + guarded exits).
  // Recorded on the version-history row. Edit-only: a create has no prior version to
  // explain, and the history tab showed a blank author until the backend started
  // capturing this.
  const [changeReason, setChangeReason] = useState("")

  const { guard, isPromptOpen, confirmLeave, cancelLeave } = useUnsavedChangesGuard(
    isDirty || changeReason.trim() !== "",
  )

  const onSubmit = async (data: PolicyFormData) => {
    try {
      const requestData = {
        name: data.name,
        description: data.description,
        version: data.version,
        status: data.status,
        document: {
          ...data.document,
          // An empty sid is "none": send no key rather than "".
          statement: data.document.statement.map(({ sid, ...rest }) => (sid?.trim() ? { sid: sid.trim(), ...rest } : rest)),
          // The document grammar version, not the policy row version: the
          // evaluator reads only "v1" and the backend refuses anything else.
          version: "v1",
        },
      }

      if (isCreating) {
        await createPolicyMutation.mutateAsync(requestData)
        showSuccess(t("policies.toasts.created"))
      } else {
        await updatePolicyMutation.mutateAsync({
          policyId: policyId!,
          data: {
            ...requestData,
            change_reason: changeReason.trim() || undefined,
          },
        })
        showSuccess(t("policies.toasts.updated"))
      }

      // A created record leaves nothing behind: Back must not show the form still
      // filled with what was submitted (UIX-239).
      if (isCreating) reset()
      navigate(backTo)
    } catch (error) {
      // Route backend errors onto the offending field where we can: structured
      // field errors first, otherwise keyword-match the message. Anything
      // unmapped still shows via the toast.
      // Most specific first, so "description" doesn't land on "name".
      const parsed = parseError(error)
      const placed = applyServerErrors(parsed, setError, BACKEND_FIELD_MAP, [
        ["description", "description"],
        ["version", "version"],
        ["status", "status"],
        ["name", "name"],
      ])
      // A problem the server found in one statement entry goes on that entry (UIX-244).
      if (!placed && parsed.fieldErrors) {
        for (const { path, message } of flattenDetails(parsed.fieldErrors)) {
          const [root, list, index, kind, entry] = path
          if (root === "document" && list === "statement" && (kind === "action" || kind === "resource") && entry !== undefined) {
            setError(`document.statement.${Number(index)}.${kind}.${Number(entry)}`, { type: "server", message })
          }
        }
      }
      showError(error)
    }
  }

  const pageTitle = isCreating ? t("policies.form.createTitle") : t("policies.form.editTitle", { name: existingPolicy?.name || t("policies.form.policyFallback") })
  const submitButtonText = isCreating ? t("policies.form.submitCreate") : t("policies.form.submitUpdate")

  // Show loading state while fetching policy data
  if (isEditing && isFetchingPolicy) {
    return (
      <DetailsContainer>
        <div className="flex flex-col gap-6">
          <FormPageHeader
            backUrl={backTo}
            backLabel={backLabel}
            title={t("policies.form.editPolicy")}
            description={t("policies.form.editDescription")}
          />
          <Card>
            <CardContent className="space-y-4 pt-6">
              <Skeleton className="h-5 w-40" />
              <div className="grid gap-4 md:grid-cols-2">
                {Array.from({ length: 3 }).map((_, i) => (
                  <Skeleton key={i} className="h-10 w-full" />
                ))}
              </div>
              <Skeleton className="h-24 w-full" />
              <Skeleton className="h-48 w-full" />
            </CardContent>
          </Card>
        </div>
      </DetailsContainer>
    )
  }

  // Show error if policy not found
  if (isEditing && !isFetchingPolicy && !policyData) {
    return (
      <DetailsContainer>
        <div className="flex flex-col gap-6">
          <FormPageHeader
            backUrl={backTo}
            backLabel={backLabel}
            title={t("policies.form.editPolicy")}
            description={t("policies.form.editDescription")}
          />
          <StatusMessage variant="shell" icon={AlertCircle} title={t("policies.form.notFoundTitle")} description={t("policies.form.notFoundDescription")}>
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
              ? t("policies.form.createDescription")
              : t("policies.form.editDescription")
          }
          showSystemBadge={existingPolicy?.is_system}
          showWarning={existingPolicy?.is_system}
          warningMessage={t("policies.form.systemWarning")}
        />

        <form noValidate onSubmit={handleSubmit(onSubmit)} className="space-y-6" key={policyId || "create"}>
          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t("policies.form.basicInfo")}</CardTitle>
              <p className="text-sm text-muted-foreground">
                {t("policies.form.basicInfoDescription")}
              </p>
            </CardHeader>
            <CardContent className="space-y-4">
              <div className="grid gap-4 md:grid-cols-2">
                <FormInputField
                  label={t("policies.form.nameLabel")}
                  placeholder={t("policies.form.namePlaceholder")}
                  description={t("policies.form.nameDescription")}
                  disabled={existingPolicy?.is_system || isLoading}
                  error={errors.name?.message}
                  required
                  {...register("name")}
                />

                <FormInputField
                  label={t("policies.form.versionLabel")}
                  placeholder={t("policies.form.versionPlaceholder")}
                  description={t("policies.form.versionDescription")}
                  disabled={isLoading}
                  error={errors.version?.message}
                  required
                  {...register("version")}
                />
              </div>

              <FormTextareaField
                label={t("policies.form.descriptionLabel")}
                placeholder={t("policies.form.descriptionPlaceholder")}
                rows={3}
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
                    key={`status-${field.value || 'empty'}`}
                    label={t("policies.form.statusLabel")}
                    placeholder={t("policies.form.statusPlaceholder")}
                    options={statusOptions}
                    value={field.value}
                    onValueChange={field.onChange}
                    disabled={isLoading}
                    error={errors.status?.message}
                    required
                  />
                )}
              />
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <div className="flex flex-col items-start gap-3 sm:flex-row sm:items-center sm:justify-between">
                <div>
                  <CardTitle className="text-base">{t("policies.form.statementsTitle")}</CardTitle>
                  <p className="mt-1.5 text-sm text-muted-foreground">
                    {t("policies.form.statementsDescription")}
                  </p>
                </div>
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  onClick={() => appendStatement({ effect: "allow", action: [""], resource: [""] })}
                  className="gap-2"
                  disabled={isLoading}
                >
                  <Plus className="h-4 w-4" />
                  {t("policies.form.addStatement")}
                </Button>
              </div>
            </CardHeader>
            <CardContent className="space-y-6">
              {statements.map((statement, statementIndex) => (
                <StatementField
                  key={statement.id}
                  statementIndex={statementIndex}
                  control={control}
                  errors={errors}
                  isLoading={isLoading}
                  canRemove={statements.length > 1}
                  onRemove={() => removeStatement(statementIndex)}
                />
              ))}
              {errors.document?.statement && (
                <p className="text-sm text-destructive">{errors.document.statement.message}</p>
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
              disabled={existingPolicy?.is_system && isEditing}
            />
          </div>
          {!isCreating && (
            <Card>
              <CardHeader>
                <CardTitle className="text-base">{t("policies.form.changeReasonTitle")}</CardTitle>
                <p className="text-sm text-muted-foreground">
                  {t("policies.form.changeReasonDescription")}
                </p>
              </CardHeader>
              <CardContent>
                <FormTextareaField
                  label={t("policies.form.changeReasonLabel")}
                  rows={2}
                  placeholder={t("policies.form.changeReasonPlaceholder")}
                  value={changeReason}
                  onChange={(e) => setChangeReason(e.target.value)}
                  disabled={isLoading}
                />
              </CardContent>
            </Card>
          )}

        </form>

        <ConfirmationDialog
          open={isPromptOpen}
          onOpenChange={(open) => { if (!open) cancelLeave() }}
          onConfirm={confirmLeave}
          title={t("policies.discardDialog.title")}
          description={t("policies.discardDialog.description")}
          confirmText={t("policies.discardDialog.confirm")}
          cancelText={t("policies.discardDialog.cancel")}
          variant="destructive"
        />
      </div>
    </DetailsContainer>
  )
}
