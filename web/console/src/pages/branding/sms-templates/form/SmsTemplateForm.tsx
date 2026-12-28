import { useEffect, useRef } from "react"
import { useParams, useNavigate, useLocation } from "react-router-dom"
import { useForm, useWatch, Controller } from "react-hook-form"
import { yupResolver } from "@hookform/resolvers/yup"
import * as yup from "yup"
import { useTranslation } from "react-i18next"
import { ArrowLeft, AlertCircle } from "lucide-react"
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
  FormTextareaField,
  FormSubmitButton,
  type SelectOption,
  applyServerErrors,
  FormErrorSummary,
} from "@/components/form"
import { TemplateParametersCard } from "@/pages/branding/components/TemplateParametersCard"
import { ConfirmationDialog } from "@/components/dialog"
import { useSmsTemplate, useUpdateSmsTemplate } from "@/hooks/useSmsTemplates"
import { useToast } from "@/hooks/useToast"
import { useUnsavedChangesGuard } from "@/hooks/useUnsavedChangesGuard"
import type { SmsTemplateStatus } from "@/services/api/sms-templates/types"
import { lazyT } from "@/i18n"

const smsTemplateSchema = yup.object({
  name: yup.string().trim().required(lazyT('branding.templateForm.validation.nameRequired')).min(3, lazyT('branding.templateForm.validation.nameMin', { min: 3 })),
  description: yup.string().trim().required(lazyT('branding.smsTemplates.form.validation.descriptionRequired')).min(3, lazyT('branding.smsTemplates.form.validation.descriptionMin', { min: 3 })),
  message: yup.string().trim().required(lazyT('branding.smsTemplates.form.validation.messageRequired')).min(1, lazyT('branding.smsTemplates.form.validation.messageEmpty')),
  status: yup.string().oneOf(['active', 'inactive']).required(lazyT('branding.templateForm.validation.statusRequired')),
})

type SmsTemplateFormData = yup.InferType<typeof smsTemplateSchema>

const STATUS_OPTIONS = [
  { value: "active", labelKey: "branding.templateStatus.active" },
  { value: "inactive", labelKey: "branding.templateStatus.inactive" },
] as const

// Backend snake_case field keys → form field names.
const BACKEND_FIELD_MAP: Record<string, keyof SmsTemplateFormData> = {
  name: "name",
  // Quoted: these are API field names, not copy.
  "description": "description",
  "message": "message",
  status: "status",
}

export default function SmsTemplateForm() {
  const { templateId } = useParams<{ templateId: string }>()
  const { t } = useTranslation()
  const navigate = useNavigate()
  const location = useLocation()
  const { showError, parseError } = useToast()

  const navState = location.state as { from?: string; backLabel?: string } | null
  const backTo = navState?.from ?? `/branding?tab=sms-templates`
  const backLabel = navState?.backLabel ?? (backTo.includes("sms-templates") ? t("branding.smsTemplates.backToList") : t("common.actions.back"))

  const statusOptions: SelectOption[] = STATUS_OPTIONS.map(({ value, labelKey }) => ({ value, label: t(labelKey) }))

  const { data: templateData, isLoading: isFetchingTemplate } = useSmsTemplate(templateId || '')
  const updateMutation = useUpdateSmsTemplate()

  const {
    register,
    handleSubmit,
    control,
    reset,
    setError,
    formState: { errors, isSubmitting, isDirty },
  } = useForm<SmsTemplateFormData>({
    resolver: yupResolver(smsTemplateSchema),
    defaultValues: templateData
      ? { name: templateData.name, description: templateData.description, message: templateData.message, status: templateData.status }
      : { name: "", description: "", message: "", status: "active" },
    mode: "onTouched",
    reValidateMode: "onChange",
  })

  // See EmailTemplateForm: reset from fresh data unless the person has edited (UIX-289).
  const isDirtyRef = useRef(false)
  isDirtyRef.current = isDirty
  const initialized = useRef(!!templateData)
  useEffect(() => {
    if (templateData && (!initialized.current || !isDirtyRef.current)) {
      initialized.current = true
      reset({
        name: templateData.name,
        description: templateData.description,
        message: templateData.message,
        status: templateData.status,
      })
    }
  }, [templateData, reset])

  const isBusy = updateMutation.isPending || isSubmitting

  // Dirty means "differs from the saved record": a form reopened by Back after a
  // save, or one retyped to what is stored, has nothing to discard (UIX-289).
  const current = useWatch({ control })
  const matchesRecord = Boolean(templateData && current.name === templateData.name && current.description === templateData.description && current.message === templateData.message && current.status === templateData.status)
  const { guard, isPromptOpen, confirmLeave, cancelLeave } = useUnsavedChangesGuard(isDirty && !matchesRecord)

  const onSubmit = async (data: SmsTemplateFormData) => {
    if (!templateId) return
    try {
      await updateMutation.mutateAsync({
        id: templateId,
        data: {
          description: data.description,
          message: data.message,
          status: data.status as SmsTemplateStatus,
        },
      })
      // The update hook announces the save (UIX-285).
      navigate(backTo)
    } catch (error) {
      applyServerErrors(parseError(error), setError, BACKEND_FIELD_MAP, [
        ["description", "description"],
        ["message", "message"],
        ["status", "status"],
        ["name", "name"],
      ])
      showError(error)
    }
  }

  if (isFetchingTemplate) {
    return (
      <DetailsContainer>
        <div className="flex flex-col gap-6">
          <FormPageHeader backUrl={backTo} backLabel={backLabel} onBack={() => guard(() => navigate(backTo))} title={t("branding.smsTemplates.form.title")} description={t("branding.smsTemplates.form.loadingDescription")} />
          <Card>
            <CardContent className="space-y-4 pt-6">
              <Skeleton className="h-5 w-40" />
              <div className="grid gap-4 md:grid-cols-2">
                {Array.from({ length: 3 }).map((_, i) => (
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

  // isFetchingTemplate is already handled by the early return above, so only
  // the missing-data case remains here.
  if (!templateData) {
    return (
      <DetailsContainer>
        <div className="flex flex-col gap-6">
          <FormPageHeader backUrl={backTo} backLabel={backLabel} onBack={() => guard(() => navigate(backTo))} title={t("branding.smsTemplates.form.title")} description={t("branding.smsTemplates.form.loadingDescription")} />
          <StatusMessage variant="shell" icon={AlertCircle} title={t("branding.templateForm.notFoundTitle")} description={t("branding.smsTemplates.form.notFoundDescription")}>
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
          title={t("branding.smsTemplates.form.title")}
          description={t("branding.smsTemplates.form.description")}
        />

        <form noValidate onSubmit={handleSubmit(onSubmit)} className="space-y-6" key={templateId}>
          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t("branding.templateForm.infoTitle")}</CardTitle>
              <p className="text-sm text-muted-foreground">{t("branding.smsTemplates.form.infoDescription")}</p>
            </CardHeader>
            <CardContent className="space-y-4">
              <FormInputField
                label={t("branding.templateForm.name")}
                placeholder={t("branding.smsTemplates.form.namePlaceholder")}
                description={t("branding.templateForm.nameDescription")}
                disabled
                error={errors.name?.message}
                required
                {...register("name")}
              />
              <FormInputField
                label={t("branding.smsTemplates.form.descriptionLabel")}
                placeholder={t("branding.smsTemplates.form.descriptionPlaceholder")}
                disabled={isBusy}
                error={errors.description?.message}
                required
                {...register("description")}
              />
              <Controller name="status" control={control} render={({ field }) => (
                <FormSelectField
                  label={t("branding.templateForm.status")}
                  placeholder={t("branding.templateForm.statusPlaceholder")}
                  options={statusOptions}
                  value={field.value}
                  onValueChange={field.onChange}
                  disabled={isBusy}
                  error={errors.status?.message}
                  required
                />
              )} />
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t("branding.smsTemplates.form.contentTitle")}</CardTitle>
              <p className="text-sm text-muted-foreground">{t("branding.smsTemplates.form.messageDescription")}</p>
            </CardHeader>
            <CardContent className="space-y-4">
              <FormTextareaField
                label={t("branding.smsTemplates.form.message")}
                placeholder={t("branding.smsTemplates.form.messagePlaceholder")}
                description={t("branding.smsTemplates.form.messageDescription")}
                rows={6}
                disabled={isBusy}
                error={errors.message?.message}
                required
                {...register("message")}
              />
            </CardContent>
          </Card>

          <TemplateParametersCard
            parametersDoc={templateData?.parametersDoc}
            description={t("branding.smsTemplates.form.parametersDescription")}
          />

          <FormErrorSummary errors={errors} />
          <div className="flex flex-wrap justify-end gap-3">
            <Button type="button" variant="outline" onClick={() => guard(() => navigate(backTo))} disabled={isBusy}>
              {t("common.actions.cancel")}
            </Button>
            <FormSubmitButton isSubmitting={isBusy} submitText={t("branding.templateForm.submit")} />
          </div>
        </form>

        <ConfirmationDialog
          open={isPromptOpen}
          onOpenChange={(open) => { if (!open) cancelLeave() }}
          onConfirm={confirmLeave}
          title={t("branding.templateForm.discard.title")}
          description={t("branding.templateForm.discard.description")}
          confirmText={t("branding.templateForm.discard.confirm")}
          cancelText={t("branding.templateForm.discard.cancel")}
          variant="destructive"
        />
      </div>
    </DetailsContainer>
  )
}
