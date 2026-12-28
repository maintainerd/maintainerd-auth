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
import { useEmailTemplate, useUpdateEmailTemplate } from "@/hooks/useEmailTemplates"
import { useToast } from "@/hooks/useToast"
import { useUnsavedChangesGuard } from "@/hooks/useUnsavedChangesGuard"
import type { EmailTemplateStatus } from "@/services/api/email-templates/types"
import { lazyT } from "@/i18n"

const emailTemplateSchema = yup.object({
  name: yup.string().trim().required(lazyT('branding.templateForm.validation.nameRequired')).min(3, lazyT('branding.templateForm.validation.nameMin', { min: 3 })),
  subject: yup.string().trim().required(lazyT('branding.emailTemplates.form.validation.subjectRequired')).min(3, lazyT('branding.emailTemplates.form.validation.subjectMin', { min: 3 })).test('subject-max', lazyT('branding.emailTemplates.form.validation.subjectMax', { max: 255 }), (v) => !v || [...v].length <= 255),
  body_html: yup.string().trim().required(lazyT('branding.emailTemplates.form.validation.bodyHtmlRequired')),
  body_plain: yup.string().trim().required(lazyT('branding.emailTemplates.form.validation.bodyPlainRequired')),
  status: yup.string().oneOf(['active', 'inactive']).required(lazyT('branding.templateForm.validation.statusRequired')),
})

type EmailTemplateFormData = yup.InferType<typeof emailTemplateSchema>

const STATUS_OPTIONS = [
  { value: "active", labelKey: "branding.templateStatus.active" },
  { value: "inactive", labelKey: "branding.templateStatus.inactive" },
] as const

// Backend snake_case field keys → form field names.
const BACKEND_FIELD_MAP: Record<string, keyof EmailTemplateFormData> = {
  name: "name",
  subject: "subject",
  body_html: "body_html",
  body_plain: "body_plain",
  status: "status",
}

export default function EmailTemplateForm() {
  const { templateId } = useParams<{ templateId: string }>()
  const { t } = useTranslation()
  const navigate = useNavigate()
  const location = useLocation()
  const { showError, parseError } = useToast()

  const navState = location.state as { from?: string; backLabel?: string } | null
  const backTo = navState?.from ?? `/branding?tab=email-templates`
  const backLabel = navState?.backLabel ?? (backTo.includes("email-templates") ? t("branding.emailTemplates.backToList") : t("common.actions.back"))

  const statusOptions: SelectOption[] = STATUS_OPTIONS.map(({ value, labelKey }) => ({ value, label: t(labelKey) }))

  const { data: templateData, isLoading: isFetchingTemplate } = useEmailTemplate(templateId || '')
  const updateMutation = useUpdateEmailTemplate()

  const {
    register,
    handleSubmit,
    control,
    reset,
    setError,
    formState: { errors, isSubmitting, isDirty },
  } = useForm<EmailTemplateFormData>({
    resolver: yupResolver(emailTemplateSchema),
    // Born from the cached record when there is one (Back to the form), so it
    // starts clean instead of waiting for the reset below (UIX-289).
    defaultValues: templateData
      ? { name: templateData.name, subject: templateData.subject, body_html: templateData.bodyHtml, body_plain: templateData.bodyPlain, status: templateData.status }
      : { name: "", subject: "", body_html: "", body_plain: "", status: "active" },
    mode: "onTouched",
    reValidateMode: "onChange",
  })

  // Reset from the cached record whenever it changes (a refetch after a save, Back
  // to a stale entry), unless the person has already edited: the form's defaults
  // then always match what is shown, so a pristine form is never dirty (UIX-289).
  const isDirtyRef = useRef(false)
  isDirtyRef.current = isDirty
  const initialized = useRef(!!templateData)
  useEffect(() => {
    if (templateData && (!initialized.current || !isDirtyRef.current)) {
      initialized.current = true
      reset({
        name: templateData.name,
        subject: templateData.subject,
        body_html: templateData.bodyHtml,
        body_plain: templateData.bodyPlain,
        status: templateData.status,
      })
    }
  }, [templateData, reset])

  const isBusy = updateMutation.isPending || isSubmitting

  // Dirty means "differs from the saved record": a form reopened by Back after a
  // save, or one retyped to what is stored, has nothing to discard (UIX-289).
  const current = useWatch({ control })
  const matchesRecord = Boolean(templateData && current.name === templateData.name && current.subject === templateData.subject && current.body_html === templateData.bodyHtml && current.body_plain === templateData.bodyPlain && current.status === templateData.status)
  const { guard, isPromptOpen, confirmLeave, cancelLeave } = useUnsavedChangesGuard(isDirty && !matchesRecord)

  const onSubmit = async (data: EmailTemplateFormData) => {
    if (!templateId) return
    try {
      await updateMutation.mutateAsync({
        id: templateId,
        data: {
          subject: data.subject,
          body_html: data.body_html,
          body_plain: data.body_plain,
          status: data.status as EmailTemplateStatus,
        },
      })
      // The update hook announces the save (UIX-285).
      navigate(backTo)
    } catch (error) {
      applyServerErrors(parseError(error), setError, BACKEND_FIELD_MAP, [
        ["subject", "subject"],
        ["body_html", "body_html"],
        ["body_plain", "body_plain"],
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
          <FormPageHeader backUrl={backTo} backLabel={backLabel} onBack={() => guard(() => navigate(backTo))} title={t("branding.emailTemplates.form.title")} description={t("branding.emailTemplates.form.loadingDescription")} />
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

  // isFetchingTemplate is already handled by the early return above, so only
  // the missing-data case remains here.
  if (!templateData) {
    return (
      <DetailsContainer>
        <div className="flex flex-col gap-6">
          <FormPageHeader backUrl={backTo} backLabel={backLabel} onBack={() => guard(() => navigate(backTo))} title={t("branding.emailTemplates.form.title")} description={t("branding.emailTemplates.form.loadingDescription")} />
          <StatusMessage variant="shell" icon={AlertCircle} title={t("branding.templateForm.notFoundTitle")} description={t("branding.emailTemplates.form.notFoundDescription")}>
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
          title={t("branding.emailTemplates.form.title")}
          description={t("branding.emailTemplates.form.description")}
        />

        <form noValidate onSubmit={handleSubmit(onSubmit)} className="space-y-6" key={templateId}>
          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t("branding.templateForm.infoTitle")}</CardTitle>
              <p className="text-sm text-muted-foreground">{t("branding.emailTemplates.form.infoDescription")}</p>
            </CardHeader>
            <CardContent className="space-y-4">
              <FormInputField
                label={t("branding.templateForm.name")}
                placeholder={t("branding.emailTemplates.form.namePlaceholder")}
                description={t("branding.templateForm.nameDescription")}
                disabled
                error={errors.name?.message}
                required
                {...register("name")}
              />

              <FormInputField
                label={t("branding.emailTemplates.form.subject")}
                placeholder={t("branding.emailTemplates.form.subjectPlaceholder")}
                description={t("branding.emailTemplates.form.subjectDescription")}
                disabled={isBusy}
                error={errors.subject?.message}
                required
                {...register("subject")}
              />

              <Controller
                name="status"
                control={control}
                render={({ field }) => (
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
                )}
              />
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t("branding.emailTemplates.form.contentTitle")}</CardTitle>
              <p className="text-sm text-muted-foreground">{t("branding.emailTemplates.form.contentDescription")}</p>
            </CardHeader>
            <CardContent className="space-y-4">
              <FormTextareaField
                label={t("branding.emailTemplates.form.bodyHtml")}
                placeholder={t("branding.emailTemplates.form.bodyHtmlPlaceholder")}
                description={t("branding.emailTemplates.form.bodyHtmlDescription")}
                rows={12}
                disabled={isBusy}
                error={errors.body_html?.message}
                required
                {...register("body_html")}
              />

              <FormTextareaField
                label={t("branding.emailTemplates.form.bodyPlain")}
                placeholder={t("branding.emailTemplates.form.bodyPlainPlaceholder")}
                description={t("branding.emailTemplates.form.bodyPlainDescription")}
                rows={8}
                disabled={isBusy}
                error={errors.body_plain?.message}
                required
                {...register("body_plain")}
              />
            </CardContent>
          </Card>

          <TemplateParametersCard
            parametersDoc={templateData?.parametersDoc}
            description={t("branding.emailTemplates.form.parametersDescription")}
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
