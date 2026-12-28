import { useEffect, useRef, useState } from "react"
import { AlertCircle, ArrowLeft } from "lucide-react"
import { useNavigate, useParams, useLocation } from "react-router-dom"
import { useForm, Controller, type Resolver } from "react-hook-form"
import { yupResolver } from "@hookform/resolvers/yup"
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
  FormSelectField,
  FormSubmitButton,
  FormTextareaField,
  type SelectOption,
  applyServerErrors,
} from "@/components/form"
import { FormUrlField, FormScopeField, FormSwitchSubContainer } from "@/components/inputs"
import { ConfirmationDialog } from "@/components/dialog"
import { useToast } from "@/hooks/useToast"
import { useClients, useClientApis } from "@/hooks/useClients"
import { useUnsavedChangesGuard } from "@/hooks/useUnsavedChangesGuard"
import {
  useWorkloadIdentity,
  useCreateWorkloadIdentity,
  useUpdateWorkloadIdentity,
} from "@/hooks/useWorkloadIdentity"
import {
  workloadIdentitySchema,
  validateAttributeMapping,
  parseAllowedScopes,
  type WorkloadIdentityFormData,
} from "@/lib/validations/workloadIdentitySchema"
import {
  AttributeMappingEditor,
  type AttributeMappingRow,
} from "../components/AttributeMappingEditor"
import { useTranslation } from "react-i18next"

// A sample value, not copy: it shows the pattern syntax.
const SUBJECT_PATTERN_EXAMPLE = "repo:my-org/my-repo:*"

const BACKEND_FIELD_MAP: Record<string, keyof WorkloadIdentityFormData> = {
  client_uuid: "client_id",
  client_id: "client_id",
  name: "name",
  "description": "description",
  issuer_url: "issuer_url",
  audience: "audience",
  subject_claim: "subject_claim",
  subject_pattern: "subject_pattern",
  allowed_scopes: "allowed_scopes",
}

let rowSeq = 0
const nextRowId = () => `mapping-${++rowSeq}`

export default function WorkloadIdentityAddOrUpdateForm() {
  const { federationId } = useParams<{ federationId: string }>()
  const isEditing = Boolean(federationId)
  const navigate = useNavigate()
  const location = useLocation()
  const { showSuccess, showError, parseError } = useToast()
  const { t } = useTranslation()

  const navState = location.state as { from?: string; backLabel?: string } | null
  const backTo = navState?.from ?? "/workload-identity"
  const backLabel = navState?.backLabel ?? t("workloadIdentity.details.back")

  const { data: federation, isLoading: isFetching } = useWorkloadIdentity(federationId || "")
  const createMutation = useCreateWorkloadIdentity()
  const updateMutation = useUpdateWorkloadIdentity()

  // The client picker. The server caps limit at 100; a tenant with more clients
  // would otherwise silently lose the rest from the dropdown.
  const { data: clientsData } = useClients({ page: 1, limit: 100 })
  const clientOptions: SelectOption[] = (clientsData?.rows ?? []).map((client) => ({
    value: client.client_id,
    label: client.display_name || client.name,
  }))

  // Structured mapping rows — see AttributeMappingEditor for why this is not free text.
  const [mappingRows, setMappingRows] = useState<AttributeMappingRow[]>([])
  const [mappingError, setMappingError] = useState<string>()
  const [isLocalDirty, setIsLocalDirty] = useState(false)
  const markDirty = () => setIsLocalDirty(true)
  const hydrated = useRef(false)

  const {
    register,
    handleSubmit,
    control,
    reset,
    setError,
    watch,
    setValue,
    formState: { errors, isSubmitting, isDirty },
  } = useForm<WorkloadIdentityFormData>({
    resolver: yupResolver(workloadIdentitySchema) as Resolver<WorkloadIdentityFormData>,
    defaultValues: {
      client_id: "",
      name: "",
      description: "",
      issuer_url: "",
      audience: "",
      subject_claim: "sub",
      subject_pattern: "",
      allowed_scopes: "",
      is_active: true,
    },
  })

  // The audience becomes the issued token's aud and must be an active API linked
  // to the chosen client (IAM-004); offer exactly those (UIX-010).
  const selectedClientId = watch("client_id")
  const { data: clientApis, isSuccess: clientApisLoaded } = useClientApis(selectedClientId)
  const linkedAudiences = (clientApis?.apis ?? [])
    .map((a) => a.api)
    .filter((api) => api.status === "active" && api.identifier)
    .map((api) => api.identifier as string)

  useEffect(() => {
    if (!isEditing || !federation || hydrated.current) return
    hydrated.current = true

    reset({
      client_id: federation.client_id,
      name: federation.name,
      description: federation.description ?? "",
      issuer_url: federation.issuer_url,
      audience: federation.audience,
      subject_claim: federation.subject_claim || "sub",
      subject_pattern: federation.subject_pattern,
      allowed_scopes: (federation.allowed_scopes ?? []).join(", "),
      is_active: federation.is_active,
    })

    setMappingRows(
      Object.entries(federation.attribute_mapping ?? {}).map(([externalClaim, tokenClaim]) => ({
        id: nextRowId(),
        externalClaim,
        tokenClaim,
      })),
    )
  }, [isEditing, federation, reset])

  const addMappingRow = () => {
    markDirty()
    setMappingRows((prev) => [...prev, { id: nextRowId(), externalClaim: "", tokenClaim: "" }])
  }
  const updateMappingRow = (id: string, patch: Partial<Omit<AttributeMappingRow, "id">>) => {
    markDirty()
    setMappingRows((prev) => prev.map((row) => (row.id === id ? { ...row, ...patch } : row)))
  }
  const removeMappingRow = (id: string) => {
    markDirty()
    setMappingRows((prev) => prev.filter((row) => row.id !== id))
  }

  /** Rows → the wire object, dropping fully-blank rows. */
  const buildAttributeMapping = (): Record<string, string> => {
    const mapping: Record<string, string> = {}
    for (const row of mappingRows) {
      const external = row.externalClaim.trim()
      const tokenClaim = row.tokenClaim.trim()
      if (!external && !tokenClaim) continue
      mapping[external] = tokenClaim
    }
    return mapping
  }

  const { guard, isPromptOpen, confirmLeave, cancelLeave } = useUnsavedChangesGuard(
    isDirty || isLocalDirty,
  )

  const onSubmit = async (formData: WorkloadIdentityFormData) => {
    const attributeMapping = buildAttributeMapping()

    // A malformed mapping must block the save. It used to be parsed from a JSON
    // textarea whose failure was swallowed, so a typo silently replaced a saved
    // mapping with {} and still reported success.
    const mappingProblem = validateAttributeMapping(attributeMapping)
    if (mappingProblem) {
      setMappingError(mappingProblem)
      showError(mappingProblem)
      return
    }
    setMappingError(undefined)

    if (clientApisLoaded && !linkedAudiences.includes(formData.audience)) {
      setError("audience", {
        type: "server",
        message: t("workloadIdentity.form.errors.audienceNotLinked"),
      })
      return
    }

    const payload = {
      name: formData.name,
      description: formData.description || "",
      issuer_url: formData.issuer_url,
      audience: formData.audience,
      subject_claim: formData.subject_claim || "sub",
      subject_pattern: formData.subject_pattern,
      allowed_scopes: parseAllowedScopes(formData.allowed_scopes),
      attribute_mapping: attributeMapping,
      is_active: formData.is_active,
    }

    try {
      if (isEditing && federationId) {
        await updateMutation.mutateAsync({ federationId, data: payload })
        showSuccess(t("workloadIdentity.form.updated"))
      } else {
        await createMutation.mutateAsync({ ...payload, client_id: formData.client_id })
        showSuccess(t("workloadIdentity.form.created"))
      }

      // A created record leaves nothing behind: Back must not show the form still
      // filled with what was submitted (UIX-239).
      if (!isEditing) reset()
      navigate(backTo)
    } catch (error) {
      // The server owns rules the console cannot check — a live OIDC probe of the
      // issuer, and name uniqueness. Route those onto the offending field instead of
      // leaving a red toast beside a form that looks valid.
      applyServerErrors(parseError(error), setError, BACKEND_FIELD_MAP, [
        ["subject pattern", "subject_pattern"],
        ["issuer", "issuer_url"],
        ["name already exists", "name"],
      ])
      showError(error)
    }
  }

  const isSaving = isSubmitting || createMutation.isPending || updateMutation.isPending

  const pageTitle = isEditing
    ? t("workloadIdentity.form.editTitle", { name: federation?.name || t("workloadIdentity.form.federationFallback") })
    : t("workloadIdentity.form.createTitle")
  const pageDescription = t("workloadIdentity.form.description")


  if (isEditing && isFetching) {
    return (
      <DetailsContainer>
        <div className="flex flex-col gap-6">
          <FormPageHeader
            backUrl={backTo}
            backLabel={backLabel}
            title={t("workloadIdentity.form.editFederation")}
            description={pageDescription}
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

  if (isEditing && !isFetching && !federation) {
    return (
      <DetailsContainer>
        <div className="flex flex-col gap-6">
          <FormPageHeader
            backUrl={backTo}
            backLabel={backLabel}
            title={t("workloadIdentity.form.editFederation")}
            description={pageDescription}
          />
          <StatusMessage variant="shell" icon={AlertCircle} title={t("workloadIdentity.details.notFoundTitle")} description={t("workloadIdentity.form.notFoundDescription")}>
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
        />

        <form noValidate onSubmit={handleSubmit(onSubmit)} className="space-y-6">
          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t("workloadIdentity.form.basicInfo")}</CardTitle>
            </CardHeader>
            <CardContent className="space-y-6">
              <FormInputField
                label={t("workloadIdentity.form.fields.name")}
                required
                placeholder="github-actions-deploy"
                error={errors.name?.message}
                disabled={isSaving}
                {...register("name")}
              />

              <FormTextareaField
                label={t("workloadIdentity.form.fields.description")}
                rows={3}
                placeholder={t("workloadIdentity.form.fields.descriptionPlaceholder")}
                error={errors.description?.message}
                disabled={isSaving}
                {...register("description")}
              />

              <Controller
                name="client_id"
                control={control}
                render={({ field }) => (
                  <FormSelectField
                    label={t("workloadIdentity.form.fields.client")}
                    required
                    placeholder={t("workloadIdentity.form.fields.clientPlaceholder")}
                    options={clientOptions}
                    value={field.value}
                    onValueChange={(value) => { markDirty(); field.onChange(value) }}
                    error={errors.client_id?.message}
                    // The mapped client is what the issued token acts as, so changing
                    // it would silently repoint an existing trust at another identity.
                    disabled={isSaving || isEditing}
                    description={
                      isEditing
                        ? t("workloadIdentity.form.fields.clientFixedHint")
                        : t("workloadIdentity.form.fields.clientHint")
                    }
                  />
                )}
              />

              <Controller
                name="is_active"
                control={control}
                render={({ field }) => (
                  <FormSwitchSubContainer
                    id="is-active"
                    label={t("workloadIdentity.form.fields.active")}
                    description={t("workloadIdentity.form.fields.activeHint")}
                    checked={field.value}
                    onCheckedChange={(checked) => { markDirty(); field.onChange(checked) }}
                    disabled={isSaving}
                  />
                )}
              />
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t("workloadIdentity.details.tabs.trust")}</CardTitle>
              <p className="text-sm text-muted-foreground">
                {t("workloadIdentity.form.trustDescription")}
              </p>
            </CardHeader>
            <CardContent className="space-y-6">
              <FormUrlField
                label={t("workloadIdentity.form.fields.issuerUrl")}
                required
                placeholder="https://token.actions.githubusercontent.com"
                description={t("workloadIdentity.form.fields.issuerUrlHint")}
                error={errors.issuer_url?.message}
                disabled={isSaving}
                {...register("issuer_url")}
              />

              <div className="space-y-2">
                <FormInputField
                  label={t("workloadIdentity.trust.audience")}
                  required
                  placeholder="https://api.example.com/billing"
                  description={t("workloadIdentity.form.fields.audienceHint")}
                  error={errors.audience?.message}
                  disabled={isSaving}
                  {...register("audience")}
                />
                {selectedClientId && clientApisLoaded && (
                  linkedAudiences.length === 0 ? (
                    <p className="text-xs text-muted-foreground">
                      {t("workloadIdentity.form.fields.noLinkedApi")}
                    </p>
                  ) : (
                    <div className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
                      <span>{t("workloadIdentity.form.fields.linkedApis")}</span>
                      {linkedAudiences.map((aud) => (
                        <Button
                          key={aud}
                          type="button"
                          variant="outline"
                          size="sm"
                          className="h-7 font-mono text-xs"
                          disabled={isSaving}
                          onClick={() => setValue("audience", aud, { shouldDirty: true, shouldValidate: true })}
                        >
                          {aud}
                        </Button>
                      ))}
                    </div>
                  )
                )}
              </div>

              <FormInputField
                label={t("workloadIdentity.trust.subjectClaim")}
                placeholder="sub"
                description={t("workloadIdentity.form.fields.subjectClaimHint")}
                error={errors.subject_claim?.message}
                disabled={isSaving}
                {...register("subject_claim")}
              />

              <FormInputField
                label={t("workloadIdentity.trust.subjectPattern")}
                required
                placeholder={SUBJECT_PATTERN_EXAMPLE}
                description={t("workloadIdentity.form.fields.subjectPatternHint")}
                error={errors.subject_pattern?.message}
                disabled={isSaving}
                {...register("subject_pattern")}
              />
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t("workloadIdentity.details.tabs.issuedToken")}</CardTitle>
              <p className="text-sm text-muted-foreground">
                {t("workloadIdentity.form.issuedTokenDescription")}
              </p>
            </CardHeader>
            <CardContent className="space-y-6">
              <Controller
                name="allowed_scopes"
                control={control}
                render={({ field }) => (
                  <FormScopeField
                    label={t("workloadIdentity.issuedToken.allowedScopes")}
                    value={field.value ?? ""}
                    onValueChange={(value) => { markDirty(); field.onChange(value) }}
                    error={errors.allowed_scopes?.message}
                    disabled={isSaving}
                    description={t("workloadIdentity.form.fields.allowedScopesHint")}
                  />
                )}
              />

              <AttributeMappingEditor
                rows={mappingRows}
                error={mappingError}
                disabled={isSaving}
                onAdd={addMappingRow}
                onUpdate={updateMappingRow}
                onRemove={removeMappingRow}
              />
            </CardContent>
          </Card>

          <div className="flex flex-wrap justify-end gap-3">
            <Button
              type="button"
              variant="outline"
              onClick={() => guard(() => navigate(backTo))}
              disabled={isSaving}
            >
              {t("common.actions.cancel")}
            </Button>
            <FormSubmitButton
              isSubmitting={isSaving}
              submitText={isEditing ? t("workloadIdentity.form.save") : t("workloadIdentity.form.create")}
              submittingText={isEditing ? t("workloadIdentity.form.saving") : t("workloadIdentity.form.creating")}
            />
          </div>
        </form>
      </div>
      <ConfirmationDialog
        open={isPromptOpen}
        onOpenChange={(open) => { if (!open) cancelLeave() }}
        onConfirm={confirmLeave}
        title={t("workloadIdentity.form.discard.title")}
        description={t("workloadIdentity.form.discard.description")}
        confirmText={t("workloadIdentity.form.discard.confirm")}
        cancelText={t("workloadIdentity.form.discard.cancel")}
        variant="destructive"
      />
    </DetailsContainer>
  )
}
