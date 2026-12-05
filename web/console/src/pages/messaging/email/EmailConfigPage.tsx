import { useEffect } from "react"
import { useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { useForm, Controller, type Resolver, type SubmitHandler } from "react-hook-form"
import { yupResolver } from "@hookform/resolvers/yup"
import * as yup from "yup"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Skeleton } from "@/components/ui/skeleton"
import { DetailsContainer } from "@/components/container"
import { FormPageHeader } from "@/components/header"
import {
  FormInputField,
  FormSelectField,
  FormPasswordField,
  FormSubmitButton,
  type SelectOption,
} from "@/components/form"
import { FormEmailField, FormUrlField, FormSwitchSubContainer } from "@/components/inputs"
import { useToast } from "@/hooks/useToast"
import { useUnsavedChangesGuard } from "@/hooks/useUnsavedChangesGuard"
import { ConfirmationDialog } from "@/components/dialog"
import type { EmailConfigUpdate } from "@/services/api/notifier"
import { useEmailConfig, useUpdateEmailConfig } from "@/hooks/useNotifier"
import { lazyT } from "@/i18n"

// maintainerd delivers email over SMTP only. Every provider (Amazon SES, Mailgun,
// SendGrid, Postmark, Gmail, …) is reached through its SMTP relay, so a single
// SMTP form covers them all.
const ENCRYPTION_OPTIONS = [
  { value: "tls", labelKey: "messaging.emailConfig.encryptionTls" },
  { value: "ssl", labelKey: "messaging.emailConfig.encryptionSsl" },
  { value: "none", labelKey: "messaging.emailConfig.encryptionNone" },
] as const

// Sample addresses shown as placeholders: values, not copy.
const SAMPLE_FROM_ADDRESS = "noreply@example.com"
const SAMPLE_REPLY_TO = "support@example.com"

const schema = yup.object({
  host: yup.string(),
  port: yup.number().transform((v) => (isNaN(v) ? undefined : v)).min(1, lazyT("messaging.emailConfig.validation.portRange")).max(65535, lazyT("messaging.emailConfig.validation.portRange")),
  username: yup.string(),
  password: yup.string(),
  from_address: yup.string().email(lazyT("messaging.emailConfig.validation.email")).required(lazyT("messaging.emailConfig.validation.fromAddressRequired")),
  from_name: yup.string(),
  reply_to: yup.string().email(lazyT("messaging.emailConfig.validation.email")),
  encryption: yup.string(),
  logo_url: yup
    .string()
    .trim()
    .max(2048, lazyT("messaging.emailConfig.validation.logoUrlMax", { max: 2048 }))
    .matches(/^https?:\/\//, {
      excludeEmptyString: true,
      message: lazyT("messaging.emailConfig.validation.logoUrlProtocol"),
    })
    .default(""),
  test_mode: yup.boolean(),
})

type FormData = yup.InferType<typeof schema>

export default function EmailConfigPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { showSuccess, showError } = useToast()
  const backTo = `/messaging?tab=email`

  const { data, isLoading, isError, error } = useEmailConfig()

  const {
    register,
    handleSubmit,
    control,
    reset,
    formState: { errors, isSubmitting, isDirty },
  } = useForm<FormData>({
    resolver: yupResolver(schema) as Resolver<FormData>,
    defaultValues: { from_address: "", encryption: "tls", test_mode: false },
    mode: "onTouched",
    reValidateMode: "onChange",
  })

  useEffect(() => {
    if (!data) return
    reset({
      host: data.host || "",
      port: data.port || undefined,
      username: data.username || "",
      password: "",
      from_address: data.from_address || "",
      from_name: data.from_name || "",
      reply_to: data.reply_to || "",
      encryption: data.encryption || "tls",
      logo_url: data.logo_url || "",
      test_mode: data.test_mode ?? false,
    })
  }, [data, reset])

  const encryptionOptions: SelectOption[] = ENCRYPTION_OPTIONS.map(({ value, labelKey }) => ({ value, label: t(labelKey) }))

  const isConfigured = Boolean(data?.provider && data?.from_address)

  const { guard, isPromptOpen, confirmLeave, cancelLeave } = useUnsavedChangesGuard(isDirty)

  const mutation = useUpdateEmailConfig()

  const onSubmit: SubmitHandler<FormData> = async (formData) => {
    const payload: EmailConfigUpdate = {
      provider: "smtp",
      host: formData.host,
      port: formData.port,
      encryption: formData.encryption,
      username: formData.username,
      from_address: formData.from_address,
      from_name: formData.from_name,
      reply_to: formData.reply_to,
      logo_url: formData.logo_url,
      test_mode: formData.test_mode,
      ...(formData.password ? { password: formData.password } : {}),
    }
    try {
      await mutation.mutateAsync(payload)
      showSuccess(t("messaging.emailConfig.saved"))
      navigate(backTo)
    } catch (e) {
      showError(e)
    }
  }

  const secretDescription = isConfigured
    ? t("messaging.shared.secretKeep")
    : t("messaging.shared.secretNew")

  const isBusy = isSubmitting || mutation.isPending

  if (isLoading) {
    return (
      <DetailsContainer>
        <div className="flex flex-col gap-6">
          <FormPageHeader backUrl={backTo} backLabel={t("messaging.emailConfig.back")} onBack={() => guard(() => navigate(backTo))} title={t("messaging.emailConfig.title")} description={t("messaging.emailConfig.shortDescription")} />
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
          <FormPageHeader backUrl={backTo} backLabel={t("messaging.emailConfig.back")} onBack={() => guard(() => navigate(backTo))} title={t("messaging.emailConfig.title")} description={t("messaging.emailConfig.shortDescription")} />
          <Card>
            <CardContent className="py-12 text-center text-sm text-destructive">
              {t("messaging.emailConfig.loadError", { message: (error as Error)?.message || "" })}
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
          backLabel={t("messaging.emailConfig.back")}
          onBack={() => guard(() => navigate(backTo))}
          title={t("messaging.emailConfig.title")}
          description={t("messaging.emailConfig.description")}
        />

        <form onSubmit={handleSubmit(onSubmit)} className="space-y-6">
          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t("messaging.emailConfig.smtpTitle")}</CardTitle>
              <p className="text-sm text-muted-foreground">
                {t("messaging.emailConfig.smtpDescription")}
              </p>
            </CardHeader>
            <CardContent className="space-y-4">
              <div className="grid gap-4 md:grid-cols-3">
                <FormInputField label={t("messaging.emailConfig.host")} placeholder="smtp.example.com" disabled={isBusy} error={errors.host?.message} {...register("host")} />
                <FormInputField label={t("messaging.emailConfig.port")} type="number" placeholder="587" disabled={isBusy} error={errors.port?.message} {...register("port")} />
                <Controller
                  name="encryption"
                  control={control}
                  render={({ field }) => (
                    <FormSelectField
                      label={t("messaging.emailConfig.encryption")}
                      options={encryptionOptions}
                      value={field.value || ""}
                      onValueChange={field.onChange}
                      disabled={isBusy}
                      error={errors.encryption?.message}
                    />
                  )}
                />
              </div>

              <div className="grid gap-4 md:grid-cols-2">
                <FormInputField
                  label={t("messaging.emailConfig.username")}
                  placeholder={t("messaging.emailConfig.username")}
                  disabled={isBusy}
                  error={errors.username?.message}
                  {...register("username")}
                />
                <FormPasswordField
                  label={t("messaging.emailConfig.password")}
                  placeholder={isConfigured ? t("messaging.shared.secretUnchanged") : t("messaging.emailConfig.passwordPlaceholder")}
                  description={secretDescription}
                  disabled={isBusy}
                  error={errors.password?.message}
                  {...register("password")}
                />
              </div>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t("messaging.emailConfig.senderTitle")}</CardTitle>
              <p className="text-sm text-muted-foreground">
                {t("messaging.emailConfig.senderDescription")}
              </p>
            </CardHeader>
            <CardContent className="space-y-4">
              <div className="grid gap-4 md:grid-cols-2">
                <FormEmailField label={t("messaging.emailConfig.fromAddress")} placeholder={SAMPLE_FROM_ADDRESS} disabled={isBusy} error={errors.from_address?.message} required {...register("from_address")} />
                <FormInputField label={t("messaging.emailConfig.fromName")} placeholder={t("messaging.emailConfig.fromNamePlaceholder")} disabled={isBusy} error={errors.from_name?.message} {...register("from_name")} />
                <FormEmailField label={t("messaging.emailConfig.replyTo")} placeholder={SAMPLE_REPLY_TO} disabled={isBusy} error={errors.reply_to?.message} {...register("reply_to")} />
                <FormUrlField label={t("messaging.emailConfig.logoUrl")} placeholder="https://example.com/logo.png" disabled={isBusy} error={errors.logo_url?.message} {...register("logo_url")} />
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
