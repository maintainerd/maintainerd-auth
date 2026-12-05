import { useEffect } from "react"
import { useParams, useNavigate, useLocation } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { useForm, Controller, type Resolver } from "react-hook-form"
import { yupResolver } from "@hookform/resolvers/yup"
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
import { clientSchema, validateClientOAuthConfig, type ClientFormData } from "@/lib/validations"
import { useAppSelector } from "@/store/hooks"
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
import {
  NO_BRANDING,
  NO_SERVICE,
  useClientFormState,
} from "./useClientFormState"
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
  const currentTenant = useAppSelector((state) => state.tenant.currentTenant)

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

  // React Hook Form setup
  const {
    register,
    handleSubmit,
    control,
    reset,
    watch,
    setError,
    formState: { errors, isSubmitting, isDirty }
  } = useForm<ClientFormData>({
    resolver: yupResolver(clientSchema) as Resolver<ClientFormData>,
    defaultValues: {
      name: "",
      displayName: "",
      clientType: "spa",
      domain: "",
      status: "active",
    },
    mode: 'onTouched',
    reValidateMode: 'onChange',
  })

  // The selected client type drives which OAuth flows, credential model, and
  // application URIs are relevant. A single capability object replaces scattered
  // per-type conditionals throughout the form.
  const clientType = (watch("clientType") || "spa") as ClientType
  const capability = getClientTypeCapability(clientType)

  // Load existing client data if editing (the rest of its state hydrates in useClientFormState).
  useEffect(() => {
    if (isEditing && clientData) {
      reset({
        name: clientData.name,
        displayName: clientData.display_name,
        clientType: clientData.client_type,
        domain: clientData.domain ?? "",
        status: clientData.status,
      })
    }
  }, [isEditing, clientData, reset])

  const clientFormState = useClientFormState({ isEditing, clientData, clientConfigData, clientType })
  const {
    issuedSecret,
    uriSaveError,
    redirectUris,
    setIssuedSecret,
    setUriSaveError,
    allowedLogoutUrls,
    corsAllowedOrigins,
    grantTypes,
    responseTypes,
    tokenEndpointAuthMethod,
    allowedScopes,
    accessTokenLifetime,
    refreshTokenLifetime,
    allowRegistration,
    allowMagicLink,
    brandingId,
    serviceId,
    dpopRequired,
    backchannelLogoutUri,
    frontchannelLogoutUri,
    backchannelLogoutSessionRequired,
    jwks,
    jwksUri,
    sessionIdleTimeout,
    sessionAbsoluteTimeout,
    isLocalDirty,
    metadataError,
    buildConfig,
  } = clientFormState

  const isLoading = createClientMutation.isPending || updateClientMutation.isPending || isSubmitting

  // Warn before discarding unsaved edits (browser close/refresh + guarded exits).
  const { guard, isPromptOpen, confirmLeave, cancelLeave } = useUnsavedChangesGuard(isDirty || isLocalDirty)

  const onSubmit = async (formData: ClientFormData) => {
    let issuedCredentials: ClientCredentialsResponse | null = null
    if (!currentTenant) {
      showError(t("clients.form.errors.noTenant"))
      return
    }

    if (metadataError) {
      showError(metadataError)
      return
    }

    if (capability.showResponseTypes && responseTypes.length === 0) {
      showError(t("clients.form.errors.responseType"))
      return
    }

    const idleTimeout = sessionIdleTimeout.trim() === "" ? null : Number(sessionIdleTimeout)
    const absoluteTimeout = sessionAbsoluteTimeout.trim() === "" ? null : Number(sessionAbsoluteTimeout)
    if (idleTimeout !== null && !Number.isFinite(idleTimeout)) {
      showError(t("clients.form.errors.idleTimeout"))
      return
    }
    if (absoluteTimeout !== null && !Number.isFinite(absoluteTimeout)) {
      showError(t("clients.form.errors.absoluteTimeout"))
      return
    }

    // These fields live in component state, so the react-hook-form resolver cannot
    // see them. validateClientOAuthConfig holds the same cross-field rules the
    // backend enforces (ValidateClientOAuthMatrix plus the DB CHECK constraints),
    // so an invalid combination is reported here rather than as a 400 on save.
    const oauthErrors = validateClientOAuthConfig({
      clientType: formData.clientType,
      tokenEndpointAuthMethod: capability.authMethodOptions.length > 0 ? tokenEndpointAuthMethod : undefined,
      grantTypes,
      allowedScopes: allowedScopes
        .split(/[\s,]+/)
        .map((sc) => sc.trim())
        .filter(Boolean),
      accessTokenTtl: accessTokenLifetime,
      refreshTokenTtl: refreshTokenLifetime,
      sessionIdleTimeout: idleTimeout ?? undefined,
      sessionAbsoluteTimeout: absoluteTimeout ?? undefined,
      backchannelLogoutUri,
      backchannelLogoutSessionRequired,
      redirectUris: capability.showRedirectUris ? redirectUris.map((u) => u.uri) : [],
      jwks,
      jwksUri,
    })
    const firstOAuthError = Object.values(oauthErrors)[0]
    if (firstOAuthError) {
      showError(firstOAuthError)
      return
    }

    try {
      // Throws on unparseable JWKS JSON; reported like a failed save.
      const config = buildConfig(capability, idleTimeout, absoluteTimeout)

      let targetClientId = clientId

      const payload: CreateClientRequest = {
        name: formData.name,
        display_name: formData.displayName,
        client_type: formData.clientType as ClientType,
        domain: formData.domain ?? "",
        status: formData.status as ClientStatus,
        branding_id: brandingId !== NO_BRANDING ? brandingId : undefined,
        allow_registration: allowRegistration,
        allow_magic_link: allowMagicLink,
        config,
        // Always sent, empty included: the server reads an omitted key as
        // "unchanged" and an empty string as "clear", so sending "" is the only way
        // to remove a logout URI.
        backchannel_logout_uri: backchannelLogoutUri.trim(),
        frontchannel_logout_uri: frontchannelLogoutUri.trim(),
        backchannel_logout_session_required: backchannelLogoutSessionRequired,
        dpop_required: dpopRequired,
        // "" unbinds; the server refuses a binding on a non-m2m client.
        service_id: clientType === "m2m" && serviceId !== NO_SERVICE ? serviceId : "",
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
        if (capability.showRedirectUris) uris.redirect_uri = list(redirectUris)
        if (capability.showLogoutUrls) uris.logout_uri = list(allowedLogoutUrls)
        if (capability.showCors) uris.cors_origin_uri = list(corsAllowedOrigins)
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

        <form onSubmit={handleSubmit(onSubmit)} className="space-y-6" key={clientId || 'create'}>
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
                      onValueChange={field.onChange}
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
            state={clientFormState}
            capability={capability}
            clientType={clientType}
            isLoading={isLoading}
            isSystemClient={isSystemClient}
          />

          <ClientUriSections
            state={clientFormState}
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
