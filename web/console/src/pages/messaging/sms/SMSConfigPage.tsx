import { useEffect, useMemo } from "react"
import { useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { useForm, Controller, type Resolver, type SubmitHandler } from "react-hook-form"
import { yupResolver } from "@hookform/resolvers/yup"
import * as yup from "yup"
import {
  Button,
  Card,
  CardContent,
  CardHeader,
  Skeleton,
} from "@maintainerd/maintainerd-ui"
import { CardTitle } from "@/components/card/CardTitle"
import { DetailsContainer } from "@/components/container"
import { FormPageHeader } from "@/components/header"
import {
  FormInputField,
  FormSelectField,
  FormPasswordField,
  FormSubmitButton,
  FormErrorSummary,
  applyServerErrors,
} from "@/components/form"
import { FormPhoneFieldWithCountry, FormSwitchSubContainer } from "@/components/inputs"
import { isValidPhone } from "@/lib/validations/regex"
import { useToast } from "@/hooks/useToast"
import { useUnsavedChangesGuard } from "@/hooks/useUnsavedChangesGuard"
import { ConfirmationDialog } from "@/components/dialog"
import type { SMSConfigUpdate } from "@/services/api/notifier"
import { useSMSConfig, useUpdateSMSConfig } from "@/hooks/useNotifier"
import { lazyT } from "@/i18n"
import { SMS_PROVIDERS, smsCredentialLabels, smsProviderLabel, smsProviderOptions } from "./smsProviders"


const schema = yup.object({
  provider: yup.string().required(lazyT("messaging.smsConfig.validation.providerRequired")),
  account_sid: yup.string().max(255, lazyT("messaging.smsConfig.validation.maxLength", { max: 255 })),
  auth_token: yup.string(),
  from_number: yup
    .string()
    .max(50, lazyT("messaging.smsConfig.validation.maxLength", { max: 50 }))
    .test("phone-format", lazyT("messaging.smsConfig.validation.phoneFormat"), (value) => !value || isValidPhone(value)),
  sender_id: yup.string().max(50, lazyT("messaging.smsConfig.validation.maxLength", { max: 50 })),
  daily_send_limit: yup.number().transform((v) => (isNaN(v) ? undefined : v)).min(0, lazyT("messaging.smsConfig.validation.nonNegative")),
  test_mode: yup.boolean(),
})

type FormData = yup.InferType<typeof schema>

// The server's 400 details name request fields; each lands on the form field of the same name.
// A plain-text message ("Provider must be one of: …") falls back to the hints.
const BACKEND_FIELD_MAP: Record<string, keyof FormData> = {
  provider: "provider",
  account_sid: "account_sid",
  auth_token: "auth_token",
  from_number: "from_number",
  sender_id: "sender_id",
  daily_send_limit: "daily_send_limit",
  test_mode: "test_mode",
}

const BACKEND_HINTS: [string, keyof FormData][] = [
  ["account sid", "account_sid"],
  ["from number", "from_number"],
  ["sender id", "sender_id"],
  ["daily send limit", "daily_send_limit"],
  ["daily_send_limit", "daily_send_limit"],
  ["provider", "provider"],
]

export default function SMSConfigPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { showSuccess, showError, parseError } = useToast()
  const backTo = `/messaging?tab=sms`

  const { data, isLoading, isError, error } = useSMSConfig()

  const {
    register,
    handleSubmit,
    control,
    reset,
    watch,
    setError,
    formState: { errors, isSubmitting, isDirty },
  } = useForm<FormData>({
    resolver: yupResolver(schema) as Resolver<FormData>,
    defaultValues: { provider: "twilio", daily_send_limit: 1000, test_mode: false },
    mode: "onTouched",
    reValidateMode: "onChange",
  })

  useEffect(() => {
    if (!data) return
    reset({
      provider: data.provider || "twilio",
      account_sid: data.account_sid || "",
      auth_token: "",
      from_number: data.from_number || "",
      sender_id: data.sender_id || "",
      daily_send_limit: data.daily_send_limit ?? 1000,
      test_mode: data.test_mode ?? false,
    })
  }, [data, reset])

  const selectedProvider = watch("provider")
  const meta = useMemo(
    () => SMS_PROVIDERS.find((p) => p.value === selectedProvider) ?? SMS_PROVIDERS[0],
    [selectedProvider],
  )
  const credentials = smsCredentialLabels(meta)
  const providerLabel = smsProviderLabel(meta.value)

  const isConfigured = Boolean(data?.provider)
  const providerChanged = isConfigured && selectedProvider !== data?.provider

  const { guard, isPromptOpen, confirmLeave, cancelLeave } = useUnsavedChangesGuard(isDirty)

  const mutation = useUpdateSMSConfig()

  const onSubmit: SubmitHandler<FormData> = async (formData) => {
    if (providerChanged && credentials && !formData.auth_token) {
      setError("auth_token", {
        type: "manual",
        message: t("messaging.smsConfig.secretRequired", { secret: credentials.authTokenInSentence, provider: providerLabel }),
      })
      return
    }
    const payload: SMSConfigUpdate = {
      provider: formData.provider,
      daily_send_limit: formData.daily_send_limit,
      test_mode: formData.test_mode,
      ...(credentials ? { account_sid: formData.account_sid } : {}),
      ...(meta.showFromNumber ? { from_number: formData.from_number } : {}),
      ...(meta.showSenderId ? { sender_id: formData.sender_id } : {}),
      ...(credentials && formData.auth_token ? { auth_token: formData.auth_token } : {}),
    }
    try {
      await mutation.mutateAsync(payload)
      showSuccess(t("messaging.smsConfig.saved"))
      navigate(backTo)
    } catch (e) {
      applyServerErrors(parseError(e), setError, BACKEND_FIELD_MAP, BACKEND_HINTS)
      showError(e)
    }
  }

  const secretDescription = providerChanged
    ? t("messaging.smsConfig.secretSwitched", { secret: credentials?.authTokenInSentence ?? t("messaging.smsConfig.secretFallback"), provider: providerLabel })
    : isConfigured
      ? t("messaging.shared.secretKeep")
      : t("messaging.shared.secretNew")

  const isBusy = isSubmitting || mutation.isPending

  if (isLoading) {
    return (
      <DetailsContainer>
        <div className="flex flex-col gap-6">
          <FormPageHeader backUrl={backTo} backLabel={t("messaging.smsConfig.back")} onBack={() => guard(() => navigate(backTo))} title={t("messaging.smsConfig.title")} description={t("messaging.smsConfig.shortDescription")} />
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

  if (isError) {
    return (
      <DetailsContainer>
        <div className="flex flex-col gap-6">
          <FormPageHeader backUrl={backTo} backLabel={t("messaging.smsConfig.back")} onBack={() => guard(() => navigate(backTo))} title={t("messaging.smsConfig.title")} description={t("messaging.smsConfig.shortDescription")} />
          <Card>
            <CardContent className="py-12 text-center text-sm text-destructive">
              {t("messaging.smsConfig.loadError", { message: (error as Error)?.message || "" })}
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
          backLabel={t("messaging.smsConfig.back")}
          onBack={() => guard(() => navigate(backTo))}
          title={t("messaging.smsConfig.title")}
          description={t("messaging.smsConfig.description")}
        />

        <form noValidate onSubmit={handleSubmit(onSubmit)} className="space-y-6">
          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t("messaging.smsConfig.credentialsTitle")}</CardTitle>
              <p className="text-sm text-muted-foreground">
                {t("messaging.smsConfig.credentialsDescription")}
              </p>
            </CardHeader>
            <CardContent className="space-y-4">
              <div className="grid gap-4 md:grid-cols-2">
                <Controller
                  name="provider"
                  control={control}
                  render={({ field }) => (
                    <FormSelectField
                      label={t("messaging.smsConfig.provider")}
                      options={smsProviderOptions(data?.allowed_providers, data?.provider)}
                      value={field.value}
                      onValueChange={field.onChange}
                      error={errors.provider?.message}
                      disabled={isBusy}
                      required
                    />
                  )}
                />
              </div>

              {credentials && (
                <div className="grid gap-4 md:grid-cols-2">
                  <FormInputField
                    label={credentials.accountSid}
                    placeholder={credentials.accountSid}
                    disabled={isBusy}
                    error={errors.account_sid?.message}
                    {...register("account_sid")}
                  />
                  <FormPasswordField
                    label={credentials.authToken}
                    placeholder={isConfigured && !providerChanged ? t("messaging.shared.secretUnchanged") : t("messaging.smsConfig.secretPlaceholder", { secret: credentials.authTokenInSentence })}
                    description={secretDescription}
                    required={providerChanged}
                    disabled={isBusy}
                    error={errors.auth_token?.message}
                    {...register("auth_token")}
                  />
                </div>
              )}
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t("messaging.smsConfig.senderTitle")}</CardTitle>
              <p className="text-sm text-muted-foreground">
                {t("messaging.smsConfig.senderDescription")}
              </p>
            </CardHeader>
            <CardContent className="space-y-4">
              {(meta.showFromNumber || meta.showSenderId) && (
                <div className="grid gap-4 md:grid-cols-2">
                  {meta.showFromNumber && (
                    <Controller
                      name="from_number"
                      control={control}
                      render={({ field }) => (
                        <FormPhoneFieldWithCountry
                          label={t("messaging.smsConfig.fromNumber")}
                          description={t("messaging.smsConfig.fromNumberDescription")}
                          disabled={isBusy}
                          error={errors.from_number?.message}
                          value={field.value}
                          onChange={field.onChange}
                          onBlur={field.onBlur}
                        />
                      )}
                    />
                  )}
                  {meta.showSenderId && (
                    <FormInputField label={t("messaging.smsConfig.senderId")} placeholder={t("messaging.smsConfig.senderIdPlaceholder")} disabled={isBusy} error={errors.sender_id?.message} {...register("sender_id")} />
                  )}
                </div>
              )}

              <div className="grid gap-4 md:grid-cols-2">
                <FormInputField
                  label={t("messaging.smsConfig.dailySendLimit")}
                  type="number"
                  placeholder="1000"
                  description={t("messaging.smsConfig.dailySendLimitDescription")}
                  disabled={isBusy}
                  error={errors.daily_send_limit?.message}
                  {...register("daily_send_limit")}
                />
              </div>

              <Controller
                name="test_mode"
                control={control}
                render={({ field }) => (
                  <FormSwitchSubContainer
                    label={t("messaging.shared.testMode")}
                    description={t("messaging.shared.testModeDescription")}
                    checked={field.value}
                    onCheckedChange={field.onChange}
                    disabled={isBusy}
                  />
                )}
              />
            </CardContent>
          </Card>

          <FormErrorSummary errors={errors} />
          <div className="flex justify-end gap-3">
            <Button type="button" variant="outline" onClick={() => guard(() => navigate(backTo))} disabled={isBusy}>
              {t("common.actions.cancel")}
            </Button>
            <FormSubmitButton isSubmitting={isBusy} submitText={t("messaging.shared.saveChanges")} disabled={!isDirty} />
          </div>
        </form>

        <ConfirmationDialog
          open={isPromptOpen}
          onOpenChange={(open) => { if (!open) cancelLeave() }}
          onConfirm={confirmLeave}
          title={t("messaging.shared.discard.title")}
          description={t("messaging.shared.discard.description")}
          confirmText={t("messaging.shared.discard.confirm")}
          cancelText={t("messaging.shared.discard.cancel")}
          variant="destructive"
        />
      </div>
    </DetailsContainer>
  )
}
