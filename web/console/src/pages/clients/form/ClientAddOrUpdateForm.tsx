import { useState } from "react"
import { useParams, useNavigate, useLocation } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { Controller, FormProvider, type FieldErrors } from "react-hook-form"
import { ArrowLeft, AlertCircle } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Skeleton } from "@/components/ui/skeleton"
import { DetailsContainer } from "@/components/container"
import { FormPageHeader } from "@/components/header"
import {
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
  useCreateClient,
  useUpdateClient,
  useClientConfig,
  useReplaceClientUris
} from "@/hooks/useClients"
import { useToast } from "@/hooks/useToast"
import { useUnsavedChangesGuard } from "@/hooks/useUnsavedChangesGuard"
import type {
  CreateClientRequest,
  UpdateClientRequest,
  ClientType,
  ClientStatus,
  ClientCredentialsResponse,
  ReplaceClientUrisRequest
} from "@/services/api/clients/types"
import { CLIENT_TYPE_OPTIONS, getClientTypeCapability, localizeOptions } from "./clientTypeConfig"
import type { UriEntry } from "./UriListField"
import { ClientCredentialsPanel } from "./ClientCredentialsPanel"
import { ClientOAuthSections } from "./ClientOAuthSections"
import { ClientUriSections } from "./ClientUriSections"
import { NO_BRANDING, NO_SERVICE, useClientForm } from "./useClientForm"
import { StatusMessage } from "@/components/feedback/StatusMessage"


const sanitizeClientName = (raw: string) => raw.replace(/[^a-z0-9-_]/g, "").toLowerCase()

// Backend snake_case field keys → form field names, for routing structured
// server validation errors onto the offending inputs.
const BACKEND_FIELD_MAP: Record<string, keyof ClientFormData> = {
  name: "name",
  display_name: "displayName",
  client_type: "clientType",
  domain: "domain",
  status: "status",
}

// The Basic Information fields show their errors inline. The OAuth, token, key,
// logout and session settings report the first failing rule as a toast, in this
// order, once the basics are valid.
const BASIC_FIELDS = Object.values(BACKEND_FIELD_MAP)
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

export default function ClientAddOrUpdateForm() {
  const { t } = useTranslation()
  const statusOptions: SelectOption[] = [
    { value: "active", label: t("clients.form.statusActive") },
    { value: "inactive", label: t("clients.form.statusInactive") },
  ]
  const { clientId } = useParams<{ clientId?: string }>()
  const navigate = useNavigate()
  const location = useLocation()
  const { showSuccess, showError, parseError } = useToast()
  const { currentTenant } = useTenant()

  const isEditing = Boolean(clientId)

  // Honour where the user came from (e.g. the details page) so the back button,
  // Cancel, and post-submit navigation return there. Falls back to the listing.
  const navState = location.state as { from?: string; backLabel?: string } | null
  const backTo = navState?.from ?? `/clients`
  const backLabel = navState?.backLabel ?? (backTo === `/clients` ? t("clients.details.backToClients") : t("common.actions.back"))

  // Fetch existing client if editing
  const { data: clientData, isLoading: isFetchingClient } = useClient(clientId || '')
  const createClientMutation = useCreateClient()
  const updateClientMutation = useUpdateClient()

  // Fetch client config if editing
  const { data: clientConfigData } = useClientConfig(clientId || '')

  // The URI set is saved in one replace-set write (UIX-003).
  const replaceClientUrisMutation = useReplaceClientUris()

  const { form, metadata, isMetadataDirty, applyClientTypeDefaults, buildConfig } =
    useClientForm({ isEditing, clientData, clientConfigData })
  const {
    register,
    handleSubmit,
    control,
    watch,
    setError,
    formState: { errors, isSubmitting, isDirty }
  } = form

  // The one-time plaintext credentials from creation. Held so the operator can copy
  // them before leaving; the secret is unrecoverable afterwards.
  const [issuedSecret, setIssuedSecret] = useState<ClientCredentialsResponse | null>(null)
  // Set when the client was created but its URIs were not saved, so the
  // credentials panel can say so instead of losing the secret to an error.
  const [uriSaveError, setUriSaveError] = useState<string | null>(null)

  // The selected client type drives which OAuth flows, credential model, and
  // application URIs are relevant. A single capability object replaces scattered
  // per-type conditionals throughout the form.
  const clientType = (watch("clientType") || "spa") as ClientType
  const capability = getClientTypeCapability(clientType)

  const isLoading = createClientMutation.isPending || updateClientMutation.isPending || isSubmitting

  // Warn before discarding unsaved edits (browser close/refresh + guarded exits).
  const { guard, isPromptOpen, confirmLeave, cancelLeave } = useUnsavedChangesGuard(isDirty || isMetadataDirty)

  const onInvalid = (formErrors: FieldErrors<ClientFormData>) => {
    if (BASIC_FIELDS.some((field) => formErrors[field])) return
    const message = metadata.error ||
      SETTINGS_FIELDS_IN_ORDER.map((field) => formErrors[field]?.message).find(Boolean)
    if (message) showError(message)
  }

  const onSubmit = async (formData: ClientFormData) => {
    let issuedCredentials: ClientCredentialsResponse | null = null
    if (!currentTenant) {
      showError(t("clients.form.errors.noTenant"))
      return
    }

    if (metadata.error) {
      showError(metadata.error)
      return
    }

    try {
      // Throws on unparseable JWKS JSON; reported like a failed save.
      const config = buildConfig(formData, capability)

      let targetClientId = clientId

      const payload: CreateClientRequest = {
        name: formData.name,
        display_name: formData.displayName,
        client_type: formData.clientType as ClientType,
        domain: formData.domain ?? "",
        status: formData.status as ClientStatus,
        branding_id: formData.brandingId !== NO_BRANDING ? formData.brandingId : undefined,
        allow_registration: formData.allowRegistration,
        allow_magic_link: formData.allowMagicLink,
        config,
        // Always sent, empty included: the server reads an omitted key as
        // "unchanged" and an empty string as "clear", so sending "" is the only way
        // to remove a logout URI.
        backchannel_logout_uri: formData.backchannelLogoutUri.trim(),
        frontchannel_logout_uri: formData.frontchannelLogoutUri.trim(),
        backchannel_logout_session_required: formData.backchannelLogoutSessionRequired,
        dpop_required: formData.dpopRequired,
        // "" unbinds; the server refuses a binding on a non-m2m client.
        service_id: clientType === "m2m" && formData.serviceId !== NO_SERVICE ? formData.serviceId : "",
      }

      if (isEditing && clientId) {
        const updatePayload: UpdateClientRequest = {
          ...payload,
          // The version this form was loaded from. The server answers 409 if someone
          // else changed the client meanwhile, instead of letting this submission
          // silently overwrite their edit.
          expected_updated_at: clientData?.updated_at,
        }

        await updateClientMutation.mutateAsync({ clientId, data: updatePayload })
      } else {
        const createdClient = await createClientMutation.mutateAsync(payload)
        targetClientId = createdClient.client.client_id
        // Shown at once and kept whatever happens next: this plaintext is
        // unrecoverable, so no later failure may hide it (UIX-003).
        issuedCredentials = createdClient.credentials ?? null
        if (issuedCredentials?.client_secret) setIssuedSecret(issuedCredentials)
      }

      // Persist the URI lists relevant to this client type in one replace-set
      // write. Types the form does not show are left untouched.
      if (targetClientId) {
        const list = (items: UriEntry[]) => items.map((item) => item.uri.trim()).filter(Boolean)
        const uris: ReplaceClientUrisRequest = {}
        if (capability.showRedirectUris) uris.redirect_uri = list(formData.redirectUris)
        if (capability.showLogoutUrls) uris.logout_uri = list(formData.allowedLogoutUrls)
        if (capability.showCors) uris.cors_origin_uri = list(formData.corsAllowedOrigins)
        // A new client has no URIs yet, so an all-empty set needs no write.
        if (isEditing ? Object.keys(uris).length > 0 : Object.values(uris).some((l) => l.length > 0)) {
          try {
            await replaceClientUrisMutation.mutateAsync({ clientId: targetClientId, data: uris })
          } catch (error) {
            if (isEditing) throw error
            // The client exists now. Never resubmit the create form (a second
            // client); report the URIs against the new client instead.
            const reason = parseError(error).message
            if (issuedCredentials?.client_secret) {
              setUriSaveError(reason)
            } else {
              showError(t("clients.form.errors.urisNotSaved", { reason }))
              navigate(`/clients/${targetClientId}/edit`)
            }
            return
          }
        }
      }

      showSuccess(isEditing ? t("clients.form.updated") : t("clients.form.created"))
      if (issuedCredentials?.client_secret) {
        // Stay on the credentials panel until the operator confirms they stored
        // the secret — it cannot be retrieved again.
        return
      }
      navigate(backTo)
    } catch (error: unknown) {
      // Route backend errors onto the offending field where we can: structured
      // field errors first, otherwise keyword-match the message. Anything
      // unmapped still shows via the toast.
      // Most specific first, so "display name" doesn't land on "name".
      applyServerErrors(parseError(error), setError, BACKEND_FIELD_MAP, [
        ["display name", "displayName"],
        ["display_name", "displayName"],
        ["client type", "clientType"],
        ["client_type", "clientType"],
        ["domain", "domain"],
        ["status", "status"],
        ["name", "name"],
      ])
      showError(error)
    }
  }

  const pageTitle = isEditing
    ? t("clients.form.editNamedTitle", { name: String(clientData?.display_name || clientData?.name) })
    : t("clients.form.createTitle")
  const pageDescription = isEditing
    ? t("clients.form.editDescription")
    : t("clients.form.createDescription")

  const isSystemClient = Boolean(clientData?.is_system)

  // Loading state while fetching the client to edit
  if (isEditing && isFetchingClient) {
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
              <div className="grid gap-4 md:grid-cols-2">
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
  if (isEditing && !isFetchingClient && !clientData) {
    return (
      <DetailsContainer>
        <div className="flex flex-col gap-6">
          <FormPageHeader
            backUrl={backTo}
            backLabel={backLabel}
            title={t("clients.form.editTitle")}
            description={pageDescription}
          />
          <StatusMessage variant="shell" icon={AlertCircle} title={t("clients.details.notFoundTitle")} description={t("clients.form.notFoundDescription")}>
            <Button variant="outline" onClick={() => guard(() => navigate(backTo))}>
              <ArrowLeft className="mr-2 size-4" />
              {backLabel}
            </Button>
          </StatusMessage>
        </div>
      </DetailsContainer>
    )
  }

  if (issuedSecret) {
    return (
      <ClientCredentialsPanel
        credentials={issuedSecret}
        uriSaveError={uriSaveError}
        backTo={backTo}
        backLabel={backLabel}
        onBack={() => navigate(backTo)}
        onDone={() => {
          // Drop the plaintext from the mutation cache with the panel.
          createClientMutation.reset()
          navigate(backTo)
        }}
      />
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
          <form onSubmit={handleSubmit(onSubmit, onInvalid)} className="space-y-6" key={clientId || 'create'}>
            {/* Basic Information */}
            <Card>
              <CardHeader>
                <CardTitle className="text-base">{t("clients.form.basicInfo.title")}</CardTitle>
                <p className="text-sm text-muted-foreground">
                  {t("clients.form.basicInfo.description")}
                </p>
              </CardHeader>
              <CardContent className="space-y-4">
                <FormSlugField
                  label={t("clients.form.nameLabel")}
                  placeholder={t("clients.form.namePlaceholder")}
                  description={t("clients.form.nameDescription")}
                  sanitize={sanitizeClientName}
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

                <div className="grid gap-4 md:grid-cols-2">
                  <Controller
                    name="clientType"
                    control={control}
                    render={({ field }) => (
                      <FormSelectField
                        key={`clientType-${field.value || 'empty'}`}
                        label={t("clients.header.clientType")}
                        placeholder={t("clients.form.clientTypePlaceholder")}
                        options={localizeOptions(CLIENT_TYPE_OPTIONS)}
                        value={field.value}
                        onValueChange={(value) => {
                          if (value !== field.value) applyClientTypeDefaults(value as ClientType)
                          field.onChange(value)
                        }}
                        disabled={isSystemClient || isLoading}
                        error={errors.clientType?.message}
                        description={t("clients.form.clientTypeDescription")}
                        required
                      />
                    )}
                  />

                  <Controller
                    name="status"
                    control={control}
                    render={({ field }) => (
                      <FormSelectField
                        key={`status-${field.value || 'empty'}`}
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
                disabled={isSystemClient}
                submittingText={t("clients.form.saving")}
                submitText={isEditing ? t("clients.form.update") : t("clients.form.createTitle")}
              />
            </div>
          </form>
        </FormProvider>

        <ConfirmationDialog
          open={isPromptOpen}
          onOpenChange={(open) => { if (!open) cancelLeave() }}
          onConfirm={confirmLeave}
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
