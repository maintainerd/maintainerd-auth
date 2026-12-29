import { TriangleAlert } from "lucide-react"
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
  FormPage,
  FormInputField,
  FormSelectField,
  FormPasswordField,
  FormSubmitButton,
  FormErrorSummary,
  applyServerErrors,
} from "@/components/form"
import { FormPhoneFieldWithCountry } from "@/components/inputs"
import { isValidPhone } from "@/lib/validations/regex"
import { useToast } from "@/hooks/useToast"
import { useUnsavedChangesGuard } from "@/hooks/useUnsavedChangesGuard"
import { ConfirmationDialog } from "@/components/dialog"
import type { SMSConfigUpdate } from "@/services/api/notifier"
import { useSMSConfig, useUpdateSMSConfig } from "@/hooks/useNotifier"
import { lazyT } from "@/i18n"
import { SMS_PROVIDERS, smsCredentialLabels, smsProviderLabel, smsProviderOptions } from "./smsProviders"


// A value, not copy.
const SAMPLE_REGION = "us-east-1"
const MAX_DAILY_LIMIT = 1_000_000

const schema = yup.object({
  provider: yup.string().required(lazyT("messaging.smsConfig.validation.providerRequired")),
  account_sid: yup.string().max(255, lazyT("messaging.smsConfig.validation.maxLength", { max: 255 })),
  auth_token: yup.string(),
  from_number: yup
    .string()
    .max(50, lazyT("messaging.smsConfig.validation.maxLength", { max: 50 }))
    .test("phone-format", lazyT("messaging.smsConfig.validation.phoneFormat"), (value) => !value || isValidPhone(value)),
  sender_id: yup.string().max(50, lazyT("messaging.smsConfig.validation.maxLength", { max: 50 })),
  daily_send_limit: yup.number().transform((v) => (isNaN(v) ? undefined : v)).integer(lazyT("validation.number.wholeNumber")).min(0, lazyT("messaging.smsConfig.validation.nonNegative")).max(MAX_DAILY_LIMIT, lazyT("messaging.smsConfig.validation.dailyLimitMax", { max: MAX_DAILY_LIMIT })),
  region: yup.string().trim().max(50, lazyT("messaging.smsConfig.validation.maxLength", { max: 50 })),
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
  region: "region",
}

const BACKEND_HINTS: [string, keyof FormData][] = [
  ["account sid", "account_sid"],
  ["account_sid", "account_sid"],
  ["api key", "account_sid"],
  ["auth_token", "auth_token"],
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
    setValue,
    formState: { errors, isSubmitting, isDirty },
  } = useForm<FormData>({
    resolver: yupResolver(schema) as Resolver<FormData>,
    defaultValues: { provider: "twilio", daily_send_limit: 1000 },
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
      region: data.region || "",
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
  // The log writer has no secret that could be mistaken for the new one's.
  const hadSecret = SMS_PROVIDERS.some((p) => p.value === data?.provider && smsCredentialLabels(p))

  const { guard, isPromptOpen, confirmLeave, cancelLeave } = useUnsavedChangesGuard(isDirty)

  const mutation = useUpdateSMSConfig()

  const missingFields = (form: FormData): [keyof FormData, string][] => {
    if (!credentials) return []
    const required = (field: string) => t("messaging.smsConfig.validation.required", { field })
    const hasSecret = Boolean(form.auth_token) || (isConfigured && !providerChanged)
    const secretMessage = hadSecret && providerChanged
      ? t("messaging.smsConfig.secretRequired", { secret: credentials.authTokenInSentence, provider: providerLabel })
      : required(credentials.authToken)
    const missing: [keyof FormData, string][] = []
    if (meta.value === "sns") {
      if (form.auth_token && !form.account_sid) missing.push(["account_sid", t("messaging.smsConfig.validation.bothKeys")])
      if (form.account_sid && !hasSecret) missing.push(["auth_token", secretMessage])
      if (!/^[a-z]{2}(-[a-z]+)+-\d$/.test(form.region?.trim() ?? "")) missing.push(["region", t("messaging.smsConfig.validation.region")])
    } else {
      if (!form.account_sid?.trim()) missing.push(["account_sid", required(credentials.accountSid)])
      if (!hasSecret) missing.push(["auth_token", secretMessage])
      if (!form.from_number && (meta.value === "twilio" || !form.sender_id)) {
        missing.push(["from_number", meta.value === "twilio" ? required(t("messaging.smsConfig.fromNumber")) : t("messaging.smsConfig.validation.senderOrNumber")])
      }
    }
    if (meta.showSenderId && form.sender_id && !(/^[A-Za-z0-9]{1,11}$/.test(form.sender_id) && /[A-Za-z]/.test(form.sender_id))) {
      missing.push(["sender_id", t("messaging.smsConfig.validation.senderId")])
    }
    return missing
  }

  const onSubmit: SubmitHandler<FormData> = async (formData) => {
    // What this provider cannot send without (PLT-065).
    const missing = missingFields(formData)
    for (const [field, message] of missing) setError(field, { type: "manual", message }, { shouldFocus: field === missing[0][0] })
    if (missing.length > 0) return
    const payload: SMSConfigUpdate = {
      provider: formData.provider,
      daily_send_limit: formData.daily_send_limit,
      ...(credentials ? { account_sid: formData.account_sid } : {}),
      ...(meta.showFromNumber ? { from_number: formData.from_number } : {}),
      ...(meta.showSenderId ? { sender_id: formData.sender_id } : {}),
      ...(meta.showRegion ? { region: formData.region } : {}),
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

        <FormPage onSubmit={handleSubmit(onSubmit)}>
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
                      onValueChange={(provider) => {
                        field.onChange(provider)
                        // An account belongs to its provider: AWS would have been given Twilio's.
                        setValue("account_sid", provider === data?.provider ? data.account_sid : "")
                      }}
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
                    required={meta.value !== "sns"}
                    description={meta.value === "sns" ? t("messaging.smsConfig.snsCredentials") : undefined}
                    placeholder={credentials.accountSid}
                    disabled={isBusy}
                    error={errors.account_sid?.message}
                    {...register("account_sid")}
                  />
                  <FormPasswordField
                    label={credentials.authToken}
                    placeholder={isConfigured && !providerChanged ? t("messaging.shared.secretUnchanged") : t("messaging.smsConfig.secretPlaceholder", { secret: credentials.authTokenInSentence })}
                    description={secretDescription}
                    required={meta.value !== "sns" && (providerChanged || !isConfigured)}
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
                          required={meta.value === "twilio"}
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
                    <FormInputField label={t("messaging.smsConfig.senderId")} description={t("messaging.smsConfig.senderIdDescription")} placeholder={t("messaging.smsConfig.senderIdPlaceholder")} disabled={isBusy} error={errors.sender_id?.message} {...register("sender_id")} />
                  )}
                  {meta.showRegion && (
                    <FormInputField
                      label={t("messaging.smsConfig.region")}
                      placeholder={SAMPLE_REGION}
                      description={t("messaging.smsConfig.regionDescription")}
                      required
                      disabled={isBusy}
                      error={errors.region?.message}
                      {...register("region")}
                    />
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
            </CardContent>
          </Card>

          <FormErrorSummary errors={errors} />
          <div data-form-actions className="flex flex-wrap justify-end gap-3">
            <Button type="button" variant="outline" onClick={() => guard(() => navigate(backTo))} disabled={isBusy}>
              {t("common.actions.cancel")}
            </Button>
            <FormSubmitButton isSubmitting={isBusy} submitText={t("messaging.shared.saveChanges")} disabled={!isDirty} />
          </div>
        </FormPage>

        <ConfirmationDialog
          open={isPromptOpen}
          onOpenChange={(open) => { if (!open) cancelLeave() }}
          onConfirm={confirmLeave}
          icon={TriangleAlert}
          tone="warning"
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
