import { useEffect, useState } from "react"
import { useParams, useNavigate, useLocation } from "react-router-dom"
import { useForm, Controller, type Resolver } from "react-hook-form"
import { yupResolver } from "@hookform/resolvers/yup"
import { ArrowLeft, AlertCircle, CheckCircle2, XCircle } from "lucide-react"
import {
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  Skeleton,
  Alert,
  AlertDescription,
  AlertTitle,
  StatusMessage,
} from "@maintainerd/maintainerd-ui"
import { DetailsContainer } from "@/components/container"
import { FormPageHeader } from "@/components/header"
import {
  FormInputField,
  FormPasswordField,
  FormSelectField,
  FormSubmitButton,
  FormTextareaField,
  type SelectOption,
  applyServerErrors,
  hintsFromFieldMap,
  FormErrorSummary,
} from "@/components/form"
import { FormSlugField, FormSwitchSubContainer, FormUrlField } from "@/components/inputs"
import { sanitizeName } from "@/lib/validations/regex"
import { ConfirmationDialog } from "@/components/dialog"
import { useUnsavedChangesGuard } from "@/hooks/useUnsavedChangesGuard"
import {
  ProviderConfigSection,
  useProviderConfig,
  PROVIDER_SELECT_OPTIONS,
  getProviderConnectionSchema,
  getProviderKind,
  getPrefillIssuer,
  isOAuth2OnlyProvider,
} from "@/components/provider-config"
import { identityProviderSchema, type IdentityProviderFormData } from "@/lib/validations"
import { useTenant } from "@/hooks/useTenant"
import { useIdentityProvider, useCreateIdentityProvider, useUpdateIdentityProvider, useTestIdentityProviderConnection } from "@/hooks/useIdentityProviders"
import { useToast } from "@/hooks/useToast"
import type { TestConnectionResult } from "@/services/api/identity-providers"
import type { ProviderOption, IdentityProviderStatus } from "@/services/api/identity-providers/types"
import { useTranslation } from "react-i18next"
import type { TFunction } from "i18next"

const PROVIDER_OPTIONS: SelectOption[] = PROVIDER_SELECT_OPTIONS

const statusOptions = (t: TFunction): SelectOption[] => [
  { value: "active", label: t("identityProviders.form.status.active") },
  { value: "inactive", label: t("identityProviders.form.status.inactive") },
]

// Tokenizer for list fields submitted to the backend (email domains, allowed
// audiences). Splits on whitespace, comma, or newline — kept identical to the
// yup emailDomains tokenizer and useProviderConfig's parseList so a value that
// validates is split into exactly the same tokens on submit (space-separated
// domains no longer collapse into one invalid token the backend rejects).
// The only 409 the server words by field: "another identity provider already
// uses this issuer". Any other conflict is the provider's name.
const ISSUER_CONFLICT_HINTS = [["issuer", "issuer"]] as const

function parseList(value: string | null | undefined): string[] {
  return (value ?? "")
    .split(/[\s,\n]+/)
    .map((item) => item.trim())
    .filter(Boolean)
}

function formatList(values: string[] | null | undefined): string {
  return (values ?? []).join(", ")
}

export default function IdentityProviderAddOrUpdateForm() {
  const { providerId } = useParams<{ providerId?: string }>()
  const navigate = useNavigate()
  const location = useLocation()
  const { showSuccess, showError, parseError } = useToast()
  const { t } = useTranslation()
  const { currentTenant } = useTenant()

  const isEditing = Boolean(providerId)

  // Honour where we came from (e.g. the details page) so the back button,
  // cancel, and post-save all return there. Falls back to the listing.
  const navState = location.state as { from?: string; backLabel?: string } | null
  const backTo = navState?.from ?? `/providers/identity`
  const backLabel = navState?.backLabel ?? t("identityProviders.details.back")

  // Fetch existing provider if editing
  const { data: providerData, isLoading: isFetchingProvider } = useIdentityProvider(providerId || '')
  const createProviderMutation = useCreateIdentityProvider()
  const updateProviderMutation = useUpdateIdentityProvider()
  const [testResult, setTestResult] = useState<TestConnectionResult | null>(null)

  const testConnectionMutation = useTestIdentityProviderConnection()

  // React Hook Form setup
  const {
    register,
    handleSubmit,
    control,
    reset,
    watch,
    getValues,
    setValue,
    setError,
    formState: { errors, isSubmitting, isDirty }
  } = useForm<IdentityProviderFormData>({
    resolver: yupResolver(identityProviderSchema) as Resolver<IdentityProviderFormData>,
    defaultValues: {
      name: "",
      displayName: "",
      provider: "maintainerd",
      status: "active",
      issuer: "",
      clientId: "",
      clientSecret: "",
      // New providers default JIT ON: a fresh external connection auto-provisions
      // accounts on first login unless the admin unchecks it. (Edit mode below
      // always shows the provider's stored value, never this default.)
      allowJITProvisioning: true,
      allowRegistration: true,
      allowTokenFederation: false,
      allowTokenExchange: false,
      allowedAudiences: "",
      emailDomains: "",
    },
    mode: 'onTouched',
    reValidateMode: 'onChange'
  })

  // Dynamic, provider-aware configuration. Re-renders its fields whenever the
  // selected provider changes; both the well-known and additional fields are
  // merged into a single `config` JSON on save.
  const selectedProvider = watch("provider")
  const selectedStatus = watch("status")
  const allowTokenFederation = watch("allowTokenFederation")
  const connectionSchema = getProviderConnectionSchema(selectedProvider)
  const providerConfig = useProviderConfig(selectedProvider)

  // The built-in provider is the seeded, undeletable system record (is_system).
  // It authenticates locally and has no external OIDC connection/config, so its
  // (read-only) edit view hides the connection + config cards. Every other
  // maintainerd provider is a regular external federation to a different
  // organization's Maintainerd instance and shows the full OIDC connection UI.
  const isBuiltInSystem = providerData?.is_system === true
  const showConnection = Boolean(connectionSchema) && !isBuiltInSystem
  // Test Connection probes OIDC discovery (/.well-known/openid-configuration) +
  // JWKS, so it's only meaningful for OIDC providers. OAuth2-only providers
  // (github/facebook/x) publish no discovery document, so the probe can't apply.
  const canTestConnection = showConnection && !isOAuth2OnlyProvider(selectedProvider)
  // Token federation accepts foreign OIDC ID tokens from this issuer, so it only
  // makes sense for OIDC providers — the ones that have an issuer. OAuth2-only
  // providers (github/facebook/x) issue no OIDC ID token and expose no issuer,
  // and SAML/system have no OIDC connection, so the toggle is hidden for them.
  // (Left visible it would demand an issuer the form correctly hides → an
  // unfillable "issuer required" error.)
  const supportsTokenFederation = showConnection && !isOAuth2OnlyProvider(selectedProvider)

  // Load existing provider data if editing
  useEffect(() => {
    if (isEditing && providerData) {
      reset({
        name: providerData.name,
        displayName: providerData.display_name,
        provider: providerData.provider,
        status: providerData.status as 'active' | 'inactive',
        issuer: providerData.issuer ?? "",
        clientId: providerData.provider_client_id ?? "",
        clientSecret: "",
        allowJITProvisioning: providerData.allow_jit_provisioning ?? false,
        allowRegistration: providerData.allow_registration ?? true,
        allowTokenFederation: providerData.allow_token_federation ?? false,
        allowTokenExchange: providerData.allow_token_exchange ?? false,
        allowedAudiences: formatList(providerData.allowed_audiences),
        emailDomains: formatList(providerData.email_domains),
      })

      providerConfig.load(providerData.config, providerData.provider)
    }
    // providerConfig.load is stable; intentionally keyed to the fetched record
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isEditing, providerData, reset])

  // On create, pre-fill the Issuer URL with the provider's well-known constant
  // (e.g. https://gitlab.com) so the operator doesn't retype a fixed value.
  // Providers with a per-install issuer (Cognito/Auth0/Microsoft/Maintainerd)
  // resolve to "" and keep their placeholder. Editable; re-applied on switch.
  // Never runs in edit mode — the reset() above restores the saved issuer.
  useEffect(() => {
    if (isEditing) return
    setValue("issuer", getPrefillIssuer(selectedProvider))
  }, [selectedProvider, isEditing, setValue])

  // Token federation is invalid for providers with no OIDC issuer. Force it off
  // whenever it isn't supported so a stale `true` (e.g. left over from switching
  // away from an OIDC provider) can't require an issuer the form hides — the
  // "issuer required" trap on OAuth2-only providers.
  useEffect(() => {
    if (!supportsTokenFederation) {
      setValue("allowTokenFederation", false)
      setValue("allowTokenExchange", false)
    }
  }, [supportsTokenFederation, setValue])

  // Warn before discarding unsaved edits (browser close/refresh + guarded exits).
  const { guard, isPromptOpen, confirmLeave, cancelLeave } = useUnsavedChangesGuard(isDirty)

  const onSubmit = async (formData: IdentityProviderFormData) => {
    if (!currentTenant) {
      showError(t("identityProviders.form.errors.noTenant"))
      return
    }

    const activeExternalProvider = Boolean(showConnection && formData.status === "active")
    if (activeExternalProvider && !isEditing && !(formData.clientSecret ?? "").trim()) {
      setError("clientSecret", {
        type: "manual",
        message: t("identityProviders.form.errors.clientSecretRequired"),
      })
      showError(t("identityProviders.form.errors.connectionIncomplete"))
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
      // The built-in system record keeps its system type; every other provider
      // derives its type from the selected provider (maintainerd → enterprise).
      const config = isBuiltInSystem ? {} : providerConfig.buildConfig()
      const providerType = isBuiltInSystem ? "system" : getProviderKind(formData.provider)
      const clientSecret = (formData.clientSecret ?? "").trim()
      const payload = {
        name: formData.name,
        display_name: formData.displayName,
        provider: formData.provider as ProviderOption,
        provider_type: providerType,
        issuer: showConnection ? (formData.issuer ?? "").trim() || null : null,
        provider_client_id: showConnection ? (formData.clientId ?? "").trim() || null : null,
        allow_jit_provisioning: showConnection ? Boolean(formData.allowJITProvisioning) : false,
        allow_registration: Boolean(formData.allowRegistration),
        allow_token_federation: Boolean(formData.allowTokenFederation),
        allow_token_exchange: Boolean(formData.allowTokenExchange),
        allowed_audiences: parseList(formData.allowedAudiences),
        email_domains: showConnection ? parseList(formData.emailDomains) : [],
        config,
        status: formData.status as IdentityProviderStatus,
        ...(clientSecret ? { provider_client_secret: clientSecret } : {}),
      }

      if (isEditing && providerId) {
        await updateProviderMutation.mutateAsync({
          identityProviderId: providerId,
          data: payload
        })
        showSuccess(t("identityProviders.form.updated"))
      } else {
        await createProviderMutation.mutateAsync(payload)
        showSuccess(t("identityProviders.form.created"))
      }


      // A created record leaves nothing behind: Back must not show the form still
      // filled with what was submitted (UIX-239).
      if (!isEditing) reset()
      // Navigate back to wherever we came from
      navigate(backTo)
    } catch (error) {
      // Route backend errors onto the offending field where we can: structured
      // field errors first, otherwise keyword-match the message. Anything
      // unmapped still shows via the toast. The backend keys field errors by its
      // snake_case JSON tag, so translate those to the form's RHF field names.
      const BACKEND_FIELD_MAP: Record<string, keyof IdentityProviderFormData> = {
        name: "name",
        display_name: "displayName",
        provider: "provider",
        provider_type: "provider",
        status: "status",
        issuer: "issuer",
        provider_client_id: "clientId",
        provider_client_secret: "clientSecret",
        allowed_audiences: "allowedAudiences",
        email_domains: "emailDomains",
      }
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

  const isLoading = createProviderMutation.isPending || updateProviderMutation.isPending || isFetchingProvider
  const fieldsDisabled = providerData?.is_system || isLoading

  const handleTestConnection = async () => {
    setTestResult(null)
    const formData = getValues()
    const clientSecret = (formData.clientSecret ?? "").trim()
    // Field names must match the backend TestConnectionRequestDTO
    // (provider / discovery_url / client_id / client_secret). The probe derives
    // the discovery document from discovery_url (= the OIDC issuer).
    const payload: Record<string, unknown> = {
      provider: formData.provider,
      discovery_url: (formData.issuer ?? "").trim(),
      client_id: (formData.clientId ?? "").trim(),
      ...(clientSecret ? { client_secret: clientSecret } : {}),
    }
    testConnectionMutation.mutate(payload, {
      onSuccess: (result) => setTestResult(result),
      onError: (err: unknown) => setTestResult({ success: false, message: err instanceof Error ? err.message : t("identityProviders.form.test.failed") }),
    })
  }

  // Loading state while fetching the provider to edit
  if (isEditing && isFetchingProvider) {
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
  if (isEditing && !isFetchingProvider && !providerData) {
    return (
      <DetailsContainer>
        <div className="flex flex-col gap-6">
          <FormPageHeader
            backUrl={backTo}
            backLabel={backLabel}
            title={t("identityProviders.form.editTitle")}
            description={t("identityProviders.form.editDescription")}
          />
          <StatusMessage variant="shell" icon={AlertCircle} title={t("identityProviders.form.notFoundTitle")} description={t("identityProviders.details.notFoundDescription")}>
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
        {/* Header */}
        <FormPageHeader
          title={isEditing ? t("identityProviders.form.editTitle") : t("identityProviders.form.createTitle")}
          description={
            isEditing
              ? t("identityProviders.form.editDescription")
              : t("identityProviders.form.createDescription")
          }
          backUrl={backTo}
          backLabel={backLabel}
          onBack={() => guard(() => navigate(backTo))}
          showSystemBadge={isBuiltInSystem}
          showWarning={isBuiltInSystem}
          warningMessage={t("identityProviders.form.systemWarning")}
        />

        {/* Form */}
        <form onSubmit={handleSubmit(onSubmit)} className="space-y-6" key={providerId || "create"}>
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
                sanitize={sanitizeName}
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

              <Controller
                name="allowRegistration"
                control={control}
                render={({ field }) => (
                  <FormSwitchSubContainer
                    id="allow-registration"
                    label={t("identityProviders.configuration.allowRegistration")}
                    description={t("identityProviders.form.fields.allowRegistrationHint")}
                    checked={Boolean(field.value)}
                    onCheckedChange={field.onChange}
                    disabled={fieldsDisabled}
                  />
                )}
              />

              {supportsTokenFederation && (
                <Controller
                  name="allowTokenFederation"
                  control={control}
                  render={({ field }) => (
                    <FormSwitchSubContainer
                      id="allow-token-federation"
                      label={t("identityProviders.form.fields.allowTokenFederation")}
                      description={t("identityProviders.form.fields.allowTokenFederationHint")}
                      checked={Boolean(field.value)}
                      onCheckedChange={field.onChange}
                      disabled={fieldsDisabled}
                    />
                  )}
                />
              )}

              {supportsTokenFederation && (
                <Controller
                  name="allowTokenExchange"
                  control={control}
                  render={({ field }) => (
                    <FormSwitchSubContainer
                      id="allow-token-exchange"
                      label={t("identityProviders.form.fields.allowTokenExchange")}
                      description={t("identityProviders.form.fields.allowTokenExchangeHint")}
                      checked={Boolean(field.value)}
                      onCheckedChange={field.onChange}
                      disabled={fieldsDisabled}
                    />
                  )}
                />
              )}

              {supportsTokenFederation && allowTokenFederation && (
                <Controller
                  name="allowedAudiences"
                  control={control}
                  render={({ field, fieldState }) => (
                    <FormTextareaField
                      id="allowed-audiences"
                      label={t("identityProviders.configuration.allowedAudiences")}
                      description={t("identityProviders.form.fields.allowedAudiencesHint")}
                      placeholder={t("identityProviders.form.fields.allowedAudiencesPlaceholder")}
                      error={fieldState.error?.message}
                      disabled={fieldsDisabled}
                      {...field}
                      value={field.value ?? ""}
                      onChange={field.onChange}
                    />
                  )}
                />
              )}
            </CardContent>
          </Card>

          {showConnection && connectionSchema && (
            <Card>
              <CardHeader>
                <CardTitle className="text-base">{t("identityProviders.connection.title")}</CardTitle>
                <p className="text-sm text-muted-foreground">{connectionSchema.summary}</p>
              </CardHeader>
              <CardContent className="space-y-4">
                <div className="grid gap-4 md:grid-cols-2">
                  {connectionSchema.fields.map((field) => {
                    if (field.key === "allow_jit_provisioning") {
                      return (
                        <Controller
                          key={field.key}
                          name="allowJITProvisioning"
                          control={control}
                          render={({ field: formField }) => (
                            <FormSwitchSubContainer
                              id="allow-jit-provisioning"
                              label={field.label}
                              description={field.description}
                              checked={Boolean(formField.value)}
                              onCheckedChange={formField.onChange}
                              disabled={fieldsDisabled}
                              containerClassName="md:col-span-2"
                            />
                          )}
                        />
                      )
                    }

                    if (field.key === "email_domains") {
                      return (
                        <FormTextareaField
                          key={field.key}
                          label={field.label}
                          placeholder={field.placeholder}
                          description={field.description}
                          disabled={fieldsDisabled}
                          error={errors.emailDomains?.message}
                          containerClassName="md:col-span-2"
                          {...register("emailDomains")}
                        />
                      )
                    }

                    if (field.key === "provider_client_secret") {
                      return (
                        <FormPasswordField
                          key={field.key}
                          label={field.label}
                          placeholder={field.placeholder}
                          description={
                            isEditing
                              ? t("identityProviders.form.fields.clientSecretEditHint")
                              : field.description
                          }
                          disabled={fieldsDisabled}
                          error={errors.clientSecret?.message}
                          required={field.required && selectedStatus === "active" && !isEditing}
                          {...register("clientSecret")}
                        />
                      )
                    }

                    if (field.type === "url") {
                      return (
                        <FormUrlField
                          key={field.key}
                          label={field.label}
                          placeholder={field.placeholder}
                          description={field.description}
                          disabled={fieldsDisabled}
                          error={field.key === "issuer" ? errors.issuer?.message : errors.clientId?.message}
                          required={field.required && selectedStatus === "active"}
                          {...register(field.key === "issuer" ? "issuer" : "clientId")}
                        />
                      )
                    }

                    return (
                      <FormInputField
                        key={field.key}
                        label={field.label}
                        type="text"
                        placeholder={field.placeholder}
                        description={field.description}
                        disabled={fieldsDisabled}
                        error={field.key === "issuer" ? errors.issuer?.message : errors.clientId?.message}
                        required={field.required && selectedStatus === "active"}
                        {...register(field.key === "issuer" ? "issuer" : "clientId")}
                      />
                    )
                  })}
                </div>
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
          <div className="flex items-center justify-between gap-3">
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
            <FormErrorSummary errors={errors} />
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
                submitText={isEditing ? t("identityProviders.form.update") : t("identityProviders.form.create")}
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
        </form>

        <ConfirmationDialog
          open={isPromptOpen}
          onOpenChange={(open) => { if (!open) cancelLeave() }}
          onConfirm={confirmLeave}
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
