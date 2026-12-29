import { useState } from "react"
import { useParams, useNavigate, useLocation } from "react-router-dom"
import { Controller, FormProvider } from "react-hook-form"
import { CheckCircle2, XCircle, TriangleAlert } from "lucide-react"
import {
  Button,
  Card,
  CardContent,
  CardHeader,
  Skeleton,
  Alert,
  AlertDescription,
  AlertTitle,
} from "@maintainerd/maintainerd-ui"
import { CardTitle } from "@/components/card/CardTitle"
import { DetailsContainer } from "@/components/container"
import { RecordUnavailable } from "@/components/details"
import { FormPageHeader } from "@/components/header"
import {
  FormPage,
  FormInputField,
  FormSelectField,
  FormSubmitButton,
  type SelectOption,
  applyServerErrors,
  hintsFromFieldMap,
  FormErrorSummary,
} from "@/components/form"
import { FormSlugField } from "@/components/inputs"
import { ConfirmationDialog } from "@/components/dialog"
import { useUnsavedChangesGuard } from "@/hooks/useUnsavedChangesGuard"
import { ProviderConfigSection, PROVIDER_SELECT_OPTIONS } from "@/components/provider-config"
import type { IdentityProviderFormData } from "@/lib/validations"
import { useTenant } from "@/hooks/useTenant"
import { useIdentityProvider, useUpdateIdentityProvider, useTestIdentityProviderConnection } from "@/hooks/useIdentityProviders"
import { useToast } from "@/hooks/useToast"
import type { TestConnectionResult } from "@/services/api/identity-providers"
import { BACKEND_FIELD_MAP, ISSUER_CONFLICT_HINTS, connectionTestRequest, useProviderForm } from "./useProviderForm"
import { ProviderConnectionFields, ProviderRegistrationField, ProviderTokenFields } from "./ProviderFields"
import { useTranslation } from "react-i18next"
import type { TFunction } from "i18next"

const PROVIDER_OPTIONS: SelectOption[] = PROVIDER_SELECT_OPTIONS

const statusOptions = (t: TFunction): SelectOption[] => [
  { value: "active", label: t("identityProviders.form.status.active") },
  { value: "inactive", label: t("identityProviders.form.status.inactive") },
]

/** Every setting of an identity provider on one page. A new one is made step by step (NewProviderPage). */
export default function IdentityProviderEditForm() {
  const { providerId = "" } = useParams<{ providerId: string }>()
  const navigate = useNavigate()
  const location = useLocation()
  const { showSuccess, showError, parseError } = useToast()
  const { t } = useTranslation()
  const { currentTenant } = useTenant()

  // Honour where we came from (e.g. the details page) so the back button,
  // cancel, and post-save all return there. Falls back to the listing.
  const navState = location.state as { from?: string; backLabel?: string } | null
  const backTo = navState?.from ?? `/providers/identity`
  const backLabel = navState?.backLabel ?? t("identityProviders.details.back")

  // Fetch existing provider if editing
  const { data: providerData, isLoading: isFetchingProvider, error: loadError } = useIdentityProvider(providerId)
  const updateProviderMutation = useUpdateIdentityProvider()
  const [testResult, setTestResult] = useState<TestConnectionResult | null>(null)

  const testConnectionMutation = useTestIdentityProviderConnection()

  const { form, providerConfig, selectedProvider, connectionSchema, showConnection, canTestConnection, supportsTokenFederation, isBuiltInSystem, buildRequest } =
    useProviderForm(providerData)
  const { register, handleSubmit, control, watch, getValues, setError, formState: { errors, isSubmitting, isDirty } } = form
  const selectedStatus = watch("status")

  // Warn before discarding unsaved edits (browser close/refresh + guarded exits).
  const { guard, isPromptOpen, confirmLeave, cancelLeave } = useUnsavedChangesGuard(isDirty)

  const onSubmit = async (formData: IdentityProviderFormData) => {
    if (!currentTenant) {
      showError(t("identityProviders.form.errors.noTenant"))
      return
    }

    // Thread the selected status through so config presence ("required") checks
    // only fire for an active provider — matching the backend, which requires
    // config fields only when status === "active". Format checks always run.
    if (!isBuiltInSystem && !providerConfig.validate(selectedStatus)) {
      showError(t("identityProviders.form.errors.configIncomplete"))
      return
    }

    try {
      await updateProviderMutation.mutateAsync({ identityProviderId: providerId, data: buildRequest(formData) })
      showSuccess(t("identityProviders.form.updated"))
      // Navigate back to wherever we came from
      navigate(backTo)
    } catch (error) {
      // Route backend errors onto the offending field where we can: structured
      // field errors first, otherwise keyword-match the message. Anything
      // unmapped still shows via the toast. The backend keys field errors by its
      // snake_case JSON tag, so translate those to the form's RHF field names.
      const parsed = parseError(error)
      // A 409 is a value that already exists: the issuer when the message says so,
      // otherwise the name. The field keywords are not tried on it, because a
      // provider's own name or the word "provider" would send it to the wrong
      // field (UIX-303).
      applyServerErrors(
        parsed,
        setError,
        BACKEND_FIELD_MAP,
        parsed.isConflict ? ISSUER_CONFLICT_HINTS : hintsFromFieldMap(BACKEND_FIELD_MAP),
        "name",
      )
      showError(error)
    }
  }

  const isLoading = updateProviderMutation.isPending || isFetchingProvider
  const fieldsDisabled = providerData?.is_system || isLoading

  const handleTestConnection = async () => {
    setTestResult(null)
    testConnectionMutation.mutate(connectionTestRequest(getValues()), {
      onSuccess: (result) => setTestResult(result),
      onError: (err: unknown) => setTestResult({ success: false, message: err instanceof Error ? err.message : t("identityProviders.form.test.failed") }),
    })
  }

  // Loading state while fetching the provider to edit
  if (isFetchingProvider) {
    return (
      <DetailsContainer>
        <div className="flex flex-col gap-6">
          <FormPageHeader
            backUrl={backTo}
            backLabel={backLabel}
            title={t("identityProviders.form.editTitle")}
            description={t("identityProviders.form.editDescription")}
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
  if (!providerData) {
    return (
      <DetailsContainer>
        <div className="flex flex-col gap-6">
          <FormPageHeader
            backUrl={backTo}
            backLabel={backLabel}
            title={t("identityProviders.form.editTitle")}
            description={t("identityProviders.form.editDescription")}
          />
          <RecordUnavailable error={loadError} notFoundTitle={t("identityProviders.form.notFoundTitle")} notFoundDescription={t("identityProviders.details.notFoundDescription")} backLabel={backLabel} onBack={() => guard(() => navigate(backTo))} />
        </div>
      </DetailsContainer>
    )
  }

  return (
    <DetailsContainer>
      <div className="flex flex-col gap-6">
        {/* Header */}
        <FormPageHeader
          title={t("identityProviders.form.editTitle")}
          description={t("identityProviders.form.editDescription")}
          backUrl={backTo}
          backLabel={backLabel}
          onBack={() => guard(() => navigate(backTo))}
          showSystemBadge={isBuiltInSystem}
          showWarning={isBuiltInSystem}
          warningMessage={t("identityProviders.form.systemWarning")}
        />

        {/* Form */}
        <FormProvider {...form}>
        <FormPage onSubmit={handleSubmit(onSubmit)} key={providerId}>
          {/* Basic Information */}
          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t("identityProviders.form.basicInfo.title")}</CardTitle>
              <p className="text-sm text-muted-foreground">
                {t("identityProviders.form.basicInfo.description")}
              </p>
            </CardHeader>
            <CardContent className="space-y-4">
              <FormSlugField
                label={t("identityProviders.form.fields.name")}
                placeholder={t("identityProviders.form.fields.namePlaceholder")}
                description={t("identityProviders.form.fields.nameHint")}
                disabled={fieldsDisabled}
                error={errors.name?.message}
                required
                {...register("name")}
              />

              <FormInputField
                label={t("identityProviders.form.fields.displayName")}
                placeholder={t("identityProviders.form.fields.displayNamePlaceholder")}
                description={t("identityProviders.form.fields.displayNameHint")}
                disabled={fieldsDisabled}
                error={errors.displayName?.message}
                required
                {...register("displayName")}
              />

              <div className="grid gap-4 md:grid-cols-2">
                <Controller
                  name="provider"
                  control={control}
                  render={({ field }) => (
                    <FormSelectField
                      label={t("identityProviders.columns.provider")}
                      placeholder={t("identityProviders.form.fields.providerPlaceholder")}
                      options={PROVIDER_OPTIONS}
                      value={field.value}
                      onValueChange={field.onChange}
                      disabled={fieldsDisabled}
                      error={errors.provider?.message}
                      description={t("identityProviders.form.fields.providerHint")}
                      required
                    />
                  )}
                />

                <Controller
                  name="status"
                  control={control}
                  render={({ field }) => (
                    <FormSelectField
                      label={t("identityProviders.columns.status")}
                      placeholder={t("identityProviders.form.fields.statusPlaceholder")}
                      options={statusOptions(t)}
                      value={field.value}
                      onValueChange={field.onChange}
                      disabled={fieldsDisabled}
                      error={errors.status?.message}
                      required
                    />
                  )}
                />
              </div>

              <div className="grid gap-4">
                <ProviderRegistrationField disabled={fieldsDisabled} />
              </div>

              {supportsTokenFederation && <ProviderTokenFields disabled={fieldsDisabled} />}
            </CardContent>
          </Card>

          {showConnection && connectionSchema && (
            <Card>
              <CardHeader>
                <CardTitle className="text-base">{t("identityProviders.connection.title")}</CardTitle>
                <p className="text-sm text-muted-foreground">{connectionSchema.summary}</p>
              </CardHeader>
              <CardContent className="space-y-4">
                <ProviderConnectionFields fields={connectionSchema.fields} isEditing disabled={fieldsDisabled} />
              </CardContent>
            </Card>
          )}

          {/* Provider-aware configuration (external providers only; the built-in
              system provider authenticates locally and has no config). */}
          {!isBuiltInSystem && (
            <ProviderConfigSection
              provider={selectedProvider}
              controller={providerConfig}
              disabled={fieldsDisabled}
            />
          )}

          {/* Actions */}
          <FormErrorSummary errors={errors} />
          <div data-form-actions className="flex flex-wrap items-center justify-between gap-3">
            {canTestConnection ? (
              <Button
                type="button"
                variant="secondary"
                onClick={handleTestConnection}
                disabled={isLoading || testConnectionMutation.isPending}
              >
                {testConnectionMutation.isPending ? t("identityProviders.form.test.testing") : t("identityProviders.form.test.button")}
              </Button>
            ) : (
              // Keeps the action bar's justify-between layout when there is no
              // discovery-based connection to test (OAuth2-only / SAML / built-in).
              <span />
            )}
            <div className="flex items-center gap-3">
              <Button
                type="button"
                variant="outline"
                onClick={() => guard(() => navigate(backTo))}
                disabled={isLoading}
              >
                {t("common.actions.cancel")}
              </Button>
              <FormSubmitButton
                isSubmitting={isLoading || isSubmitting}
                disabled={providerData?.is_system}
                submittingText={t("identityProviders.form.saving")}
                submitText={t("identityProviders.form.update")}
              />
            </div>
          </div>
          {testResult && (
            <Alert variant={testResult.success ? "default" : "destructive"}>
              {testResult.success ? <CheckCircle2 /> : <XCircle />}
              <AlertTitle>
                {testResult.success ? t("identityProviders.form.test.passed") : t("identityProviders.form.test.failed")}
              </AlertTitle>
              <AlertDescription>
                {testResult.message && <p>{testResult.message}</p>}
                {testResult.checks && testResult.checks.length > 0 && (
                  <ul className="space-y-1">
                    {testResult.checks.map((c, i) => (
                      <li key={i} className="flex items-start gap-2">
                        {c.ok ? (
                          <CheckCircle2 className="mt-0.5 size-4 shrink-0 text-primary" aria-hidden="true" />
                        ) : (
                          <XCircle className="mt-0.5 size-4 shrink-0 text-destructive" aria-hidden="true" />
                        )}
                        <span className="sr-only">{c.ok ? t("identityProviders.form.test.checkPassed") : t("identityProviders.form.test.checkFailed")}</span>
                        <span>{c.step}</span>
                        {c.error && <span className="text-muted-foreground">{t("identityProviders.form.test.checkError", { error: c.error })}</span>}
                      </li>
                    ))}
                  </ul>
                )}
              </AlertDescription>
            </Alert>
          )}
        </FormPage>
        </FormProvider>

        <ConfirmationDialog
          open={isPromptOpen}
          onOpenChange={(open) => { if (!open) cancelLeave() }}
          onConfirm={confirmLeave}
          icon={TriangleAlert}
          tone="warning"
          title={t("identityProviders.form.discard.title")}
          description={t("identityProviders.form.discard.description")}
          confirmText={t("identityProviders.form.discard.confirm")}
          cancelText={t("identityProviders.form.discard.cancel")}
          variant="destructive"
        />
      </div>
    </DetailsContainer>
  )
}
