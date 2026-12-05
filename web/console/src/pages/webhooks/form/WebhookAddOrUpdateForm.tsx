import { useEffect, useState } from "react"
import { useParams, useNavigate, useLocation } from "react-router-dom"
import { useForm, Controller } from "react-hook-form"
import { useTranslation } from "react-i18next"
import { yupResolver } from "@hookform/resolvers/yup"
import { AlertCircle, ArrowLeft, Copy, KeyRound, ShieldAlert } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Alert, AlertDescription } from "@/components/ui/alert"
import { Skeleton } from "@/components/ui/skeleton"
import { DetailsContainer } from "@/components/container"
import { FormPageHeader } from "@/components/header"
import {
  FormInputField,
  FormTextareaField,
  FormSelectField,
  FormSwitchField,
  FormSubmitButton,
  type SelectOption,
  applyServerErrors,
  FormErrorSummary,
} from "@/components/form"
import { FormUrlField } from "@/components/inputs"
import { ConfirmationDialog } from "@/components/dialog"
import { webhookSchema, type WebhookFormData } from "@/lib/validations"
import {
  useWebhook,
  useCreateWebhook,
  useUpdateWebhook,
} from "@/hooks/useWebhooks"
import { useToast } from "@/hooks/useToast"
import { useUnsavedChangesGuard } from "@/hooks/useUnsavedChangesGuard"
import type { CreateWebhookRequest, UpdateWebhookRequest } from "@/services/api/webhooks/types"
import { webhooksBackState, WEBHOOKS_LIST_URL } from "../webhookNavigation"
import { StatusMessage } from "@/components/feedback/StatusMessage"

const STATUS_VALUES = ["active", "inactive"] as const

const BACKEND_FIELD_MAP: Record<string, keyof WebhookFormData> = {
  url: "url",
  "description": "description",
  subscribe_all: "subscribeAll",
  max_retries: "maxRetries",
  timeout_seconds: "timeoutSeconds",
  status: "status",
}

export default function WebhookAddOrUpdateForm() {
  const { t } = useTranslation()
  const { webhookId } = useParams<{ webhookId?: string }>()
  const navigate = useNavigate()
  const location = useLocation()
  const { showSuccess, showError, parseError } = useToast()

  const isEditing = Boolean(webhookId)
  const navState = location.state as { from?: string; backLabel?: string } | null
  const detailUrl = webhookId ? `/webhooks/${webhookId}` : WEBHOOKS_LIST_URL
  const backTo = navState?.from ?? (isEditing ? detailUrl : WEBHOOKS_LIST_URL)
  const backLabel = navState?.backLabel ?? (isEditing ? t("webhooks.navigation.backToDetails") : t("webhooks.navigation.backToList"))

  const { data: webhookData, isLoading: isFetchingWebhook } = useWebhook(webhookId || "")
  const createWebhookMutation = useCreateWebhook()
  const updateWebhookMutation = useUpdateWebhook()

  // When editing, optionally generate a fresh signing secret on save.
  const [rotateSecret, setRotateSecret] = useState(false)
  // The plaintext signing secret is returned exactly once (on create, or on a
  // rotate). We hold it here to reveal it before leaving the page.
  const [revealedSecret, setRevealedSecret] = useState<string | null>(null)
  const [savedWebhookId, setSavedWebhookId] = useState<string | null>(null)

  const {
    register,
    handleSubmit,
    control,
    reset,
    setError,
    formState: { errors, isSubmitting, isDirty },
  } = useForm<WebhookFormData>({
    resolver: yupResolver(webhookSchema),
    defaultValues: {
      url: "",
      description: "",
      subscribeAll: true,
      maxRetries: 3,
      timeoutSeconds: 30,
      status: "active",
    },
    mode: "onTouched",
    reValidateMode: "onChange",
  })

  useEffect(() => {
    if (isEditing && webhookData) {
      reset({
        url: webhookData.url,
        description: webhookData.description ?? "",
        subscribeAll: webhookData.subscribe_all,
        maxRetries: webhookData.max_retries,
        timeoutSeconds: webhookData.timeout_seconds,
        status: webhookData.status === "active" ? "active" : "inactive",
      })
    }
  }, [isEditing, webhookData, reset])

  const isLoading =
    isFetchingWebhook || createWebhookMutation.isPending || updateWebhookMutation.isPending || isSubmitting
  const existingWebhook = webhookData
  const pageTitle = isEditing
    ? t("webhooks.form.editTitle", { name: existingWebhook?.url || t("webhooks.form.webhookFallback") })
    : t("webhooks.form.createTitle")
  const submitButtonText = isEditing ? t("webhooks.form.update") : t("webhooks.form.create")
  const statusOptions: SelectOption[] = STATUS_VALUES.map((value) => ({ value, label: t(`webhooks.form.statusOptions.${value}`) }))

  const { guard, isPromptOpen, confirmLeave, cancelLeave } = useUnsavedChangesGuard(
    !revealedSecret && (isDirty || rotateSecret),
  )

  const onSubmit = async (data: WebhookFormData) => {
    try {
      if (isEditing && webhookId) {
        const updateData: UpdateWebhookRequest = {
          url: data.url,
          subscribe_all: data.subscribeAll,
          rotate_secret: rotateSecret,
          description: data.description,
          max_retries: data.maxRetries,
          timeout_seconds: data.timeoutSeconds,
          status: data.status,
        }
        const updated = await updateWebhookMutation.mutateAsync({ webhookId, data: updateData })
        showSuccess(t("webhooks.form.toast.updated"))
        // A rotate returns a fresh secret once — reveal it before navigating.
        if (rotateSecret && updated.signing_secret) {
          setSavedWebhookId(updated.webhook_endpoint_id)
          setRevealedSecret(updated.signing_secret)
          return
        }
        navigate(backTo)
      } else {
        const createData: CreateWebhookRequest = {
          url: data.url,
          subscribe_all: data.subscribeAll,
          description: data.description,
          max_retries: data.maxRetries,
          timeout_seconds: data.timeoutSeconds,
          status: data.status,
        }
        const created = await createWebhookMutation.mutateAsync(createData)
        showSuccess(t("webhooks.form.toast.created"))
        setSavedWebhookId(created.webhook_endpoint_id)
        // The signing secret is shown exactly once — reveal it before navigating.
        if (created.signing_secret) {
          setRevealedSecret(created.signing_secret)
          return
        }
        navigate(backTo)
      }
    } catch (error) {
      applyServerErrors(parseError(error), setError, BACKEND_FIELD_MAP, [
        ["timeout", "timeoutSeconds"],
        ["retry", "maxRetries"],
        ["subscribe", "subscribeAll"],
        ["description", "description"],
        ["status", "status"],
        ["url", "url"],
      ])
      showError(error, t("webhooks.form.toast.saveFailed"))
    }
  }

  const handleCancel = () => {
    if (isEditing && webhookId) {
      guard(() => navigate(backTo))
    } else {
      guard(() => navigate(WEBHOOKS_LIST_URL))
    }
  }

  const copySecret = async () => {
    if (!revealedSecret) return
    try {
      await navigator.clipboard.writeText(revealedSecret)
      showSuccess(t("webhooks.form.toast.secretCopied"))
    } catch {
      showError(t("webhooks.form.toast.copyFailed"))
    }
  }

  const continueAfterSecretReveal = () => {
    if (!savedWebhookId) {
      navigate(WEBHOOKS_LIST_URL)
      return
    }

    navigate(`/webhooks/${savedWebhookId}`, {
      state: webhooksBackState(),
    })
  }

  if (isEditing && isFetchingWebhook) {
    return (
      <DetailsContainer>
        <div className="flex flex-col gap-6">
          <FormPageHeader
            backUrl={backTo}
            backLabel={backLabel}
            title={t("webhooks.form.editTitleShort")}
            description={t("webhooks.form.editDescription")}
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

  if (isEditing && !isFetchingWebhook && !webhookData) {
    return (
      <DetailsContainer>
        <div className="flex flex-col gap-6">
          <FormPageHeader
            backUrl={backTo}
            backLabel={backLabel}
            title={t("webhooks.form.editTitleShort")}
            description={t("webhooks.form.editDescription")}
          />
          <StatusMessage variant="shell" icon={AlertCircle} title={t("webhooks.form.notFoundTitle")} description={t("webhooks.form.notFoundDescription")}>
            <Button variant="outline" onClick={() => navigate(backTo)}>
              <ArrowLeft className="mr-2 size-4" />
              {backLabel}
            </Button>
          </StatusMessage>
        </div>
      </DetailsContainer>
    )
  }

  // One-time secret reveal — shown after a create or a secret rotation.
  if (revealedSecret) {
    return (
      <DetailsContainer>
        <div className="flex flex-col gap-6">
          <FormPageHeader
            backUrl={backTo}
            backLabel={backLabel}
            title={t("webhooks.form.secret.pageTitle")}
            description={t("webhooks.form.secret.pageDescription")}
          />

          <Card>
            <CardHeader>
              <CardTitle className="flex items-center gap-2">
                <KeyRound className="size-4" />
                {t("webhooks.form.secret.cardTitle")}
              </CardTitle>
            </CardHeader>
            <CardContent className="space-y-4">
              <Alert>
                <ShieldAlert className="mt-0.5 size-4 shrink-0" />
                <AlertDescription>
                  {t("webhooks.form.secret.notice")}
                </AlertDescription>
              </Alert>

              <div className="flex items-center gap-2">
                <code className="min-w-0 flex-1 truncate rounded-md border bg-muted px-3 py-2 font-mono text-sm">
                  {revealedSecret}
                </code>
                <Button type="button" variant="outline" size="sm" className="h-9 gap-2" onClick={copySecret}>
                  <Copy className="size-4" />
                  {t("webhooks.form.secret.copy")}
                </Button>
              </div>

              <div className="flex justify-end">
                <Button type="button" onClick={continueAfterSecretReveal}>
                  {t("webhooks.form.secret.continue")}
                </Button>
              </div>
            </CardContent>
          </Card>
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
            isEditing
              ? t("webhooks.form.editDescription")
              : t("webhooks.form.createDescription")
          }
        />

        <form onSubmit={handleSubmit(onSubmit)} className="space-y-6" key={webhookId || "create"}>
          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t("webhooks.form.endpoint.title")}</CardTitle>
              <p className="text-sm text-muted-foreground">
                {t("webhooks.form.endpoint.description")}
              </p>
            </CardHeader>
            <CardContent className="space-y-4">
              <FormUrlField
                label={t("webhooks.form.endpoint.payloadUrl")}
                placeholder="https://example.com/webhooks/maintainerd"
                description={t("webhooks.form.endpoint.payloadUrlDescription")}
                disabled={isLoading}
                error={errors.url?.message}
                required
                {...register("url")}
              />

              <FormTextareaField
                label={t("webhooks.form.endpoint.descriptionLabel")}
                placeholder={t("webhooks.form.endpoint.descriptionPlaceholder")}
                rows={3}
                disabled={isLoading}
                error={errors.description?.message}
                {...register("description")}
              />

              <Controller
                name="subscribeAll"
                control={control}
                render={({ field }) => (
                  <FormSwitchField
                    label={t("webhooks.form.endpoint.subscribeAll")}
                    description={t("webhooks.form.endpoint.subscribeAllDescription")}
                    checked={field.value}
                    onCheckedChange={field.onChange}
                    disabled={isLoading}
                    error={errors.subscribeAll?.message}
                  />
                )}
              />
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t("webhooks.form.delivery.title")}</CardTitle>
              <p className="text-sm text-muted-foreground">
                {t("webhooks.form.delivery.description")}
              </p>
            </CardHeader>
            <CardContent className="space-y-4">
              <div className="grid gap-4 md:grid-cols-2">
                <FormInputField
                  label={t("webhooks.form.delivery.maxRetries")}
                  type="number"
                  min={0}
                  max={10}
                  description={t("webhooks.form.delivery.maxRetriesDescription")}
                  disabled={isLoading}
                  error={errors.maxRetries?.message}
                  required
                  {...register("maxRetries", { valueAsNumber: true })}
                />

                <FormInputField
                  label={t("webhooks.form.delivery.timeout")}
                  type="number"
                  min={1}
                  max={120}
                  description={t("webhooks.form.delivery.timeoutDescription")}
                  disabled={isLoading}
                  error={errors.timeoutSeconds?.message}
                  required
                  {...register("timeoutSeconds", { valueAsNumber: true })}
                />
              </div>

              <Controller
                name="status"
                control={control}
                render={({ field }) => (
                  <FormSelectField
                    label={t("webhooks.form.delivery.status")}
                    placeholder={t("webhooks.form.delivery.statusPlaceholder")}
                    options={statusOptions}
                    value={field.value}
                    onValueChange={field.onChange}
                    disabled={isLoading}
                    error={errors.status?.message}
                    required
                  />
                )}
              />

              {isEditing && (
                <FormSwitchField
                  label={t("webhooks.form.delivery.rotateSecret")}
                  description={t("webhooks.form.delivery.rotateSecretDescription")}
                  checked={rotateSecret}
                  onCheckedChange={setRotateSecret}
                  disabled={isLoading}
                />
              )}
            </CardContent>
          </Card>

          {/* Actions */}
          <FormErrorSummary errors={errors} />
          <div className="flex justify-end gap-3">
            <Button type="button" variant="outline" onClick={handleCancel} disabled={isLoading}>
              {t("common.actions.cancel")}
            </Button>
            <FormSubmitButton
              isSubmitting={isSubmitting || isLoading}
              submittingText={t("webhooks.form.saving")}
              submitText={submitButtonText}
            />
          </div>
        </form>

        <ConfirmationDialog
          open={isPromptOpen}
          onOpenChange={(open) => { if (!open) cancelLeave() }}
          onConfirm={confirmLeave}
          title={t("webhooks.form.discard.title")}
          description={t("webhooks.form.discard.description")}
          confirmText={t("webhooks.form.discard.confirm")}
          cancelText={t("webhooks.form.discard.cancel")}
          variant="destructive"
        />
      </div>
    </DetailsContainer>
  )
}
