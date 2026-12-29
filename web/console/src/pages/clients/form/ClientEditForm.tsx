import { TriangleAlert } from "lucide-react"
import { useParams, useNavigate, useLocation } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { Controller, FormProvider, type FieldErrors } from "react-hook-form"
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
  FormSelectField,
  FormSubmitButton,
  type SelectOption,
  applyServerErrors,
  FormErrorSummary,
} from "@/components/form"
import { FormSlugField } from "@/components/inputs"
import { ConfirmationDialog } from "@/components/dialog"
import type { ClientFormData } from "@/lib/validations"
import { useTenant } from "@/hooks/useTenant"
import {
  useClient,
  useUpdateClient,
  useClientConfig,
  useReplaceClientUris,
  useSetClientLogo,
} from "@/hooks/useClients"
import { useToast } from "@/hooks/useToast"
import { useUnsavedChangesGuard } from "@/hooks/useUnsavedChangesGuard"
import type { ClientType } from "@/services/api/clients/types"
import { getClientTypeCapability } from "./clientTypeConfig"
import { ClientTypeField } from "./ClientTypeField"
import { ClientOAuthSections } from "./ClientOAuthSections"
import { ClientUriSections } from "./ClientUriSections"
import { ClientLogoField } from "./ClientLogoField"
import { CLIENT_FIELD_HINTS, CLIENT_FIELD_MAP, clientRequest, clientUris } from "./clientRequest"
import { useClientForm } from "./useClientForm"


// The Basic Information fields show their errors inline. The OAuth, token, key,
// logout and session settings report the first failing rule as a toast, in this
// order, once the basics are valid.
const BASIC_FIELDS = Object.values(CLIENT_FIELD_MAP)
const SETTINGS_FIELDS_IN_ORDER: (keyof ClientFormData)[] = [
  "responseTypes",
  "sessionIdleTimeout",
  "sessionAbsoluteTimeout",
  "tokenEndpointAuthMethod",
  "grantTypes",
  "allowedScopes",
  "accessTokenLifetime",
  "refreshTokenLifetime",
  "backchannelLogoutSessionRequired",
  "redirectUris",
  "jwks",
  "jwksUri",
]

/** Every setting of an application on one page. A new one is made step by step (NewClientPage). */
export default function ClientEditForm() {
  const { t } = useTranslation()
  const statusOptions: SelectOption[] = [
    { value: "active", label: t("clients.form.statusActive") },
    { value: "inactive", label: t("clients.form.statusInactive") },
  ]
  const { clientId = "" } = useParams<{ clientId: string }>()
  const navigate = useNavigate()
  const location = useLocation()
  const { showSuccess, showError, parseError } = useToast()
  const { currentTenant } = useTenant()

  // Honour where the user came from (e.g. the details page) so the back button,
  // Cancel, and post-submit navigation return there. Falls back to the listing.
  const navState = location.state as { from?: string; backLabel?: string } | null
  const backTo = navState?.from ?? `/clients`
  const backLabel = navState?.backLabel ?? (backTo === `/clients` ? t("clients.details.backToClients") : t("common.actions.back"))

  // Fetch existing client if editing
  const { data: clientData, isLoading: isFetchingClient, error: clientError } = useClient(clientId)
  const updateClientMutation = useUpdateClient()
  const setClientLogoMutation = useSetClientLogo()

  // Fetch client config if editing
  const { data: clientConfigData, isLoading: isFetchingConfig, error: configError } = useClientConfig(clientId)
  // A save replaces the whole config, so the form opens only once it has loaded:
  // saved without it, the settings nobody had seen were wiped (UIX-372).
  const loadError = clientError ?? configError

  // The URI set is saved in one replace-set write (UIX-003).
  const replaceClientUrisMutation = useReplaceClientUris()

  const { form, metadata, isMetadataChanged, applyClientTypeDefaults, buildConfig } =
    useClientForm({ isEditing: true, clientData, clientConfigData })
  const {
    register,
    handleSubmit,
    control,
    watch,
    setError,
    formState: { errors, isSubmitting, isDirty }
  } = form

  // The selected client type drives which OAuth flows, credential model, and
  // application URIs are relevant. A single capability object replaces scattered
  // per-type conditionals throughout the form.
  const clientType = (watch("clientType") || "spa") as ClientType
  const capability = getClientTypeCapability(clientType)

  const isLoading = updateClientMutation.isPending || isSubmitting

  // Warn before discarding unsaved edits (browser close/refresh + guarded exits).
  const { guard, isPromptOpen, confirmLeave, cancelLeave } = useUnsavedChangesGuard(isDirty || isMetadataChanged)

  const onInvalid = (formErrors: FieldErrors<ClientFormData>) => {
    if (BASIC_FIELDS.some((field) => formErrors[field])) return
    const message = metadata.error ||
      SETTINGS_FIELDS_IN_ORDER.map((field) => formErrors[field]?.message).find(Boolean)
    if (message) showError(message)
  }

  const onSubmit = async (formData: ClientFormData) => {
    if (!currentTenant) {
      showError(t("clients.form.errors.noTenant"))
      return
    }

    const metadataProblem = metadata.saveError()
    if (metadataProblem) {
      showError(metadataProblem)
      return
    }

    try {
      // Throws on unparseable JWKS JSON; reported like a failed save.
      const config = buildConfig(formData, capability)

      await updateClientMutation.mutateAsync({
        clientId,
        data: {
          ...clientRequest(formData, config),
          // The version this form was loaded from. The server answers 409 if someone
          // else changed the client meanwhile, instead of letting this submission
          // silently overwrite their edit.
          expected_updated_at: clientData?.updated_at,
        },
      })
      const logo = formData.logoUri.trim()
      if (logo !== (clientData?.logo_uri ?? "")) await setClientLogoMutation.mutateAsync({ clientId, logoUri: logo })

      // Persist the URI lists relevant to this client type in one replace-set write.
      const uris = clientUris(formData, capability)
      if (Object.keys(uris).length > 0) await replaceClientUrisMutation.mutateAsync({ clientId, data: uris })

      showSuccess(t("clients.form.updated"))
      navigate(backTo)
    } catch (error: unknown) {
      // Route backend errors onto the offending field where we can: structured
      // field errors first, otherwise keyword-match the message. Anything
      // unmapped still shows via the toast.
      applyServerErrors(parseError(error), setError, CLIENT_FIELD_MAP, CLIENT_FIELD_HINTS, "name")
      showError(error)
    }
  }

  const pageTitle = t("clients.form.editNamedTitle", { name: String(clientData?.display_name || clientData?.name) })
  const pageDescription = t("clients.form.editDescription")

  const isSystemClient = Boolean(clientData?.is_system)

  // Loading state while fetching the client to edit
  if (isFetchingClient || isFetchingConfig) {
    return (
      <DetailsContainer>
        <div className="flex flex-col gap-6">
          <FormPageHeader
            backUrl={backTo}
            backLabel={backLabel}
            title={t("clients.form.editTitle")}
            description={pageDescription}
          />
          <Card>
            <CardContent className="space-y-4 pt-6">
              <Skeleton className="h-5 w-40" />
              <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
                {Array.from({ length: 4 }).map((_, i) => (
                  <Skeleton key={i} className="h-10 w-full" />
                ))}
              </div>
            </CardContent>
          </Card>
        </div>
      </DetailsContainer>
    )
  }

  // Not-found state
  if (!clientData || !clientConfigData) {
    return (
      <DetailsContainer>
        <div className="flex flex-col gap-6">
          <FormPageHeader
            backUrl={backTo}
            backLabel={backLabel}
            title={t("clients.form.editTitle")}
            description={pageDescription}
          />
          <RecordUnavailable error={loadError} notFoundTitle={t("clients.details.notFoundTitle")} notFoundDescription={t("clients.form.notFoundDescription")} backLabel={backLabel} onBack={() => guard(() => navigate(backTo))} />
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
          showSystemBadge={isSystemClient}
          showWarning={isSystemClient}
          warningMessage={t("clients.form.systemWarning")}
        />

        <FormProvider {...form}>
          <FormPage onSubmit={handleSubmit(onSubmit, onInvalid)} key={clientId}>
            {/* Basic Information */}
            <Card>
              <CardHeader>
                <CardTitle className="text-base">{t("clients.form.basicInfo.title")}</CardTitle>
                <p className="text-sm text-muted-foreground">
                  {t("clients.form.basicInfo.description")}
                </p>
              </CardHeader>
              <CardContent className="space-y-4">
                <ClientLogoField disabled={isLoading} />

                <FormSlugField
                  label={t("clients.form.nameLabel")}
                  placeholder={t("clients.form.namePlaceholder")}
                  description={t("clients.form.nameDescription")}
                  disabled={isSystemClient || isLoading}
                  error={errors.name?.message}
                  required
                  {...register("name")}
                />

                <FormInputField
                  label={t("clients.form.displayNameLabel")}
                  placeholder={t("clients.form.displayNamePlaceholder")}
                  description={t("clients.form.displayNameDescription")}
                  disabled={isSystemClient || isLoading}
                  error={errors.displayName?.message}
                  required
                  {...register("displayName")}
                />

                <Controller
                  name="clientType"
                  control={control}
                  render={({ field }) => (
                    <ClientTypeField
                      ref={field.ref}
                      value={field.value as ClientType}
                      onChange={(value) => {
                        applyClientTypeDefaults(value)
                        field.onChange(value)
                      }}
                      disabled={isSystemClient || isLoading}
                      error={errors.clientType?.message}
                    />
                  )}
                />

                <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
                  <Controller
                    name="status"
                    control={control}
                    render={({ field }) => (
                      <FormSelectField
                        label={t("clients.form.statusLabel")}
                        placeholder={t("clients.form.statusPlaceholder")}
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

                <p data-md-listing-nested className="rounded-md px-3 py-2 text-sm text-muted-foreground">
                  {t(capability.summaryKey)}
                </p>

                <FormInputField
                  label={t("clients.header.domain")}
                  placeholder={t("clients.form.domainPlaceholder")}
                  description={t("clients.form.domainDescription")}
                  disabled={isLoading}
                  error={errors.domain?.message}
                  {...register("domain")}
                />

              </CardContent>
            </Card>

            <ClientOAuthSections
              capability={capability}
              clientType={clientType}
              isLoading={isLoading}
              isSystemClient={isSystemClient}
            />

            <ClientUriSections
              metadata={metadata}
              capability={capability}
              isLoading={isLoading}
              isSystemClient={isSystemClient}
            />


            {/* Form Actions */}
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
                disabled={isSystemClient}
                submittingText={t("clients.form.saving")}
                submitText={t("clients.form.update")}
              />
            </div>
          </FormPage>
        </FormProvider>

        <ConfirmationDialog
          open={isPromptOpen}
          onOpenChange={(open) => { if (!open) cancelLeave() }}
          onConfirm={confirmLeave}
          icon={TriangleAlert}
          tone="warning"
          title={t("clients.form.discard.title")}
          description={t("clients.form.discard.description")}
          confirmText={t("clients.form.discard.confirm")}
          cancelText={t("clients.form.discard.cancel")}
          variant="destructive"
        />
      </div>
    </DetailsContainer>
  )
}
